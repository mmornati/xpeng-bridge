package bridge

import (
	"log/slog"
	"strconv"
	"time"
)

// On a European G6 one full query is followed by about 35 seconds of frames,
// then silence, even while it charges.
const (
	driveEvery  = 30 * time.Second
	chargeEvery = 5 * time.Minute
	askGap      = 30 * time.Second // between any two queries
	evidenceFor = 10 * time.Minute // two cloud reads
	arrivedMax  = time.Hour        // a lock later than that is not the end of the drive
	lockedMax   = 3 * time.Minute  // after that the car may be asleep
	stalled     = 2                // unanswered queries before a new stream
	maxSilent   = 3                // unanswered queries before slowing down
	maxPerDay   = 1200             // 10 hours of driving: a net against false evidence

	// XPENG's cloud seems to forward what the car sends for about a minute after
	// each message from the app. The app itself sends a passive query every 20
	// seconds; 30 is enough according to xpengtoolkit's users.
	beatEvery = 30 * time.Second
)

// follow says how often a full query is justified now, 0 meaning never. It
// needs proof that the car is already awake, so that no query wakes a parked
// car: a frame showing a drive or a charge, or a cloud snapshot in which the
// odometer or the battery level went up. A later frame showing the car parked
// and not charging cancels that proof.
func (b *Bridge) follow(now time.Time) time.Duration {
	r := b.readings
	seen := func(path string) (Reading, bool) {
		v, ok := r[path]
		return v, ok && v.Source == "car"
	}
	gear, ok := seen("drive.shift_state")
	if ok && now.Sub(gear.At) < evidenceFor {
		if speed, _ := strconv.ParseFloat(r["interval.drive.speed"].Raw, 64); gear.Raw == "0" || gear.Raw == "1" || gear.Raw == "2" ||
			speed > 0 && r["interval.drive.speed"].At.After(gear.At.Add(-time.Minute)) {
			return driveEvery
		}
	}
	if now.Sub(b.moved) < evidenceFor && b.moved.After(gear.At) {
		return driveEvery
	}
	code, ok := seen("charge.charging_state")
	if ok && code.Raw == "2" && now.Sub(code.At) < 3*chargeEvery {
		return chargeEvery
	}
	if up := r[calcRising]; r.rising(now) && up.Changed.After(code.At) {
		return chargeEvery
	}
	return 0
}

// noteGear remembers when a drive ends, from what the car has just said.
func (b *Bridge) noteGear(now time.Time) {
	gear, ok := b.readings["drive.shift_state"]
	if !ok || gear.Source != "car" || !gear.At.Equal(now) {
		return
	}
	switch gear.Raw {
	case "0", "1", "2":
		b.driving, b.arrived = true, time.Time{}
	case "4":
		if b.driving {
			b.driving, b.arrived = false, now
		}
	}
}

// lastLook reports, once per drive, that the parked car is worth one more
// query: its last frames show the doors and windows as people were getting
// out. It waits for the lock, which the cloud gives too: the doors are closed
// by then, and someone was at the car lockedMax ago at most.
func (b *Bridge) lastLook(now time.Time) bool {
	lock := b.readings[lockPath]
	switch {
	case b.arrived.IsZero():
		return false
	case now.Sub(b.arrived) > arrivedMax:
		b.arrived = time.Time{}
		return false
	case lock.Raw != "1" || !lock.Changed.After(b.arrived):
		return false
	case now.Sub(b.asked) < askGap: // often: the last query of the drive
		return false
	}
	b.arrived = time.Time{}
	return now.Sub(lock.Changed) < lockedMax
}

// Follow sends full queries while the car is driving or charging, and one
// when it is locked after a drive, until stop is closed.
func (b *Bridge) Follow(stop <-chan struct{}) {
	for {
		b.followOnce(time.Now())
		select {
		case <-stop:
			return
		case <-time.After(5 * time.Second):
		}
	}
}

func (b *Bridge) followOnce(now time.Time) {
	b.mu.Lock()
	every := b.follow(now)
	if every == 0 {
		b.silent = 0
	}
	if every > 0 && b.silent >= maxSilent {
		every = evidenceFor
	}
	// XPENG sometimes keeps the connection open and delivers nothing. A new one
	// costs the car nothing. One query then tells whether it helped.
	restart := every > 0 && b.silent >= stalled && now.Sub(b.asked) >= askGap && now.Sub(b.restarted) >= evidenceFor
	if restart {
		b.restarted = now
	}
	if every > 0 && b.silent > 0 && b.asked.Before(b.restarted) {
		every = askGap
	}
	if b.newDay(now) {
		b.publishQueries()
	}
	due := every > 0 && now.Sub(b.asked) >= every
	if every == 0 {
		due = b.lastLook(now)
	}
	due = due && b.queries < maxPerDay
	// With the same proof as a full query, and not to a car that stopped answering.
	beat := b.Heartbeat && every > 0 && b.silent < maxSilent &&
		now.Sub(b.asked) >= beatEvery && now.Sub(b.beat) >= beatEvery
	b.mu.Unlock()
	if restart {
		select {
		case b.Stalled <- struct{}{}:
		default:
		}
		return
	}
	if !due {
		if beat {
			if err := b.keepOpen(now); err != nil {
				slog.Warn("heartbeat", "error", err)
			}
		}
		return
	}
	if err := b.AskFull(now); err != nil {
		slog.Warn("full query", "error", err)
		return
	}
	b.mu.Lock()
	b.silent++ // apply resets it when the car answers
	b.mu.Unlock()
}
