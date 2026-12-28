package bridge

import (
	"slices"
	"strings"
	"testing"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
)

type fakeCar struct {
	mqtt.Client
	sent chan []byte
}

func (c fakeCar) IsConnectionOpen() bool { return true }

func (c fakeCar) Publish(_ string, _ byte, _ bool, p any) mqtt.Token {
	c.sent <- p.([]byte)
	return &mqtt.DummyToken{}
}

func TestFollow(t *testing.T) {
	start := time.Now()
	flux := func(b *Bridge, at time.Time, gear, charging float64, speed string) {
		b.readings.add("car", map[string]any{
			"instant":  map[string]any{"drive": map[string]any{"shift_state": gear}, "charge": map[string]any{"charging_state": charging}},
			"interval": map[string]any{"drive": map[string]any{"speed": speed}}}, at)
	}
	cloud := func(b *Bridge, at time.Time, soc float64) {
		b.readings.add("cloud", map[string]any{"instant": map[string]any{"charge": map[string]any{"battery_soc": soc}}}, at)
	}
	min := func(n int) time.Time { return start.Add(time.Duration(n) * time.Minute) }
	for _, c := range []struct {
		name string
		do   func(b *Bridge)
		at   int
		want time.Duration
	}{
		{"nothing known", func(b *Bridge) {}, 0, 0},
		{"parked", func(b *Bridge) { flux(b, start, 4, 15, "0.000000") }, 1, 0},
		{"driving", func(b *Bridge) { flux(b, start, 1, 15, "50.0") }, 1, driveEvery},
		{"drove long ago, nothing since", func(b *Bridge) { flux(b, start, 1, 15, "50.0") }, 11, 0},
		{"arrived", func(b *Bridge) { flux(b, start, 1, 15, "50.0"); flux(b, min(1), 4, 15, "0") }, 1, 0},
		{"charging", func(b *Bridge) { flux(b, start, 4, 2, "0") }, 5, chargeEvery},
		{"charge over", func(b *Bridge) { flux(b, start, 4, 2, "0"); flux(b, min(5), 4, 3, "0") }, 6, 0},
		{"the cloud saw it move", func(b *Bridge) { flux(b, start, 4, 15, "0"); b.moved = min(30) }, 31, driveEvery},
		{"moved, then seen parked", func(b *Bridge) { b.moved = min(30); flux(b, min(31), 4, 15, "0") }, 32, 0},
		{"the cloud saw a charge", func(b *Bridge) { flux(b, start, 4, 15, "0"); cloud(b, min(5), 50); cloud(b, min(10), 51) }, 11, chargeEvery},
		{"rise, then seen not charging", func(b *Bridge) { cloud(b, min(5), 50); cloud(b, min(10), 51); flux(b, min(11), 4, 15, "0") }, 12, 0},
		{"level goes down when parked", func(b *Bridge) { cloud(b, min(5), 50); cloud(b, min(10), 49) }, 11, 0},
	} {
		b := &Bridge{state: State{}, readings: readings{}}
		c.do(b)
		if got := b.follow(min(c.at)); got != c.want {
			t.Errorf("%s: every %s, want %s", c.name, got, c.want)
		}
	}
}

func TestOneQueryWhenLockedAfterADrive(t *testing.T) {
	start := time.Now()
	const s, m = time.Second, time.Minute
	type event struct {
		after      time.Duration
		gear, lock float64 // -1: not in this frame
	}
	for _, c := range []struct {
		name   string
		events []event
		want   []time.Duration
	}{
		{"locked after unloading", []event{{0, 1, 1}, {5 * s, 4, 0}, {30 * s, 4, 0}, {8 * m, -1, 1}, {10 * m, -1, 1}}, []time.Duration{8 * m}},
		{"locked at once", []event{{0, 1, 0}, {5 * s, 4, 0}, {10 * s, -1, 1}}, []time.Duration{30 * s}},
		{"never locked", []event{{0, 1, 1}, {5 * s, 4, 0}}, nil},
		{"left again", []event{{0, 1, 0}, {5 * s, 4, 0}, {1 * m, 1, 1}}, nil},
		{"locked the next day", []event{{0, 1, 0}, {5 * s, 4, 0}, {20 * time.Hour, -1, 1}}, nil},
		{"unlocked and locked, no drive", []event{{0, 4, 1}, {5 * s, 4, 0}, {1 * m, -1, 1}}, nil},
		{"locked twice", []event{{0, 1, 0}, {5 * s, 4, 0}, {5 * m, -1, 1}, {9 * m, -1, 0}, {12 * m, -1, 1}}, []time.Duration{5 * m}},
	} {
		sent := make(chan []byte, 10000)
		b := &Bridge{state: State{}, readings: readings{}, car: fakeCar{sent: sent}, uid: "1", vin: "V"}
		b.asked = start
		var got []time.Duration
		for after, next := time.Duration(0), 0; after < 21*time.Hour; after += 5 * s {
			now := start.Add(after)
			for ; next < len(c.events) && c.events[next].after <= after; next++ {
				e, instant, source := c.events[next], map[string]any{}, "cloud"
				if e.gear >= 0 {
					instant["drive"], source = map[string]any{"shift_state": e.gear}, "car"
				}
				instant["door"] = map[string]any{"driver_door_lock_st": e.lock}
				b.readings.add(source, map[string]any{"instant": instant}, now)
				b.noteGear(now)
			}
			driving := b.follow(now) > 0
			n := len(sent)
			b.followOnce(now)
			if len(sent) > n && !driving {
				got = append(got, after)
			}
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: asked at %v, want %v", c.name, got, c.want)
		}
	}
}

func TestLockedAfterTooLong(t *testing.T) {
	start := time.Now()
	b := &Bridge{readings: readings{}, arrived: start}
	b.readings.set("cloud", lockPath, "0", start)
	b.readings.set("cloud", lockPath, "1", start.Add(time.Minute))
	if b.lastLook(start.Add(5 * time.Minute)) {
		t.Fatal("a car locked 4 minutes ago may be asleep")
	}
}

func TestCloudOdometerIsEvidence(t *testing.T) {
	b := &Bridge{}
	for _, km := range []string{"100", "100"} {
		if err := b.OnCloudState([]byte(`{"odometer":{"total_mileage":` + km + `}}`)); err != nil {
			t.Fatal(err)
		}
	}
	if b.follow(time.Now()) != 0 {
		t.Fatal("a car that did not move is followed")
	}
	if err := b.OnCloudState([]byte(`{"odometer":{"total_mileage":101}}`)); err != nil {
		t.Fatal(err)
	}
	if b.follow(time.Now()) != driveEvery {
		t.Fatal("a car that moved is not followed")
	}
}

func TestFollowSlowsDownWithoutAnswer(t *testing.T) {
	sent := make(chan []byte, 100)
	b := &Bridge{state: State{}, readings: readings{}, car: fakeCar{sent: sent}, uid: "1", vin: "V"}
	now := time.Now()
	b.moved = now
	for i := range 60 {
		b.followOnce(now.Add(time.Duration(i) * 10 * time.Second))
	}
	if len(sent) != maxSilent {
		t.Fatalf("%d queries to a silent car", len(sent))
	}
}

func TestFollowStopsAtTheDailyLimit(t *testing.T) {
	sent := make(chan []byte, 10)
	b := &Bridge{state: State{}, readings: readings{}, car: fakeCar{sent: sent}, uid: "1", vin: "V"}
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.Local)
	b.newDay(now)
	b.queries, b.moved = maxPerDay, now
	b.followOnce(now)
	if len(sent) != 0 {
		t.Fatal("a query was sent above the daily limit")
	}
	b.moved = now.Add(24 * time.Hour)
	b.followOnce(b.moved)
	if len(sent) != 1 || b.queries != 1 {
		t.Fatalf("the count did not restart the next day: %d sent, count %d", len(sent), b.queries)
	}
}

func TestARestartKeepsTheProofOfACharge(t *testing.T) {
	now := time.Now()
	old := &Bridge{state: State{}, readings: readings{}}
	for i, soc := range []float64{50, 51} {
		old.readings.add("cloud", map[string]any{"instant": map[string]any{"charge": map[string]any{"battery_soc": soc}}},
			now.Add(time.Duration(i-10)*time.Minute))
	}
	b := &Bridge{}
	b.Restore(Snapshot{old.state, old.readings})
	if err := b.OnCloudState([]byte(`{"charge":{"battery_soc":51}}`)); err != nil {
		t.Fatal(err)
	}
	if got := b.follow(now); got != chargeEvery {
		t.Fatalf("every %s after a restart", got)
	}
	if got := b.follow(now.Add(risingFor)); got != 0 {
		t.Fatalf("every %s half an hour later", got)
	}
}

func TestAStalledStreamIsReplaced(t *testing.T) {
	sent := make(chan []byte, 100)
	b := &Bridge{state: State{}, readings: readings{}, car: fakeCar{sent: sent}, uid: "1", vin: "V", Stalled: make(chan struct{}, 1)}
	start := time.Now()
	step := func(seconds, wantSent int, wantRestart bool) {
		t.Helper()
		b.followOnce(start.Add(time.Duration(seconds) * time.Second))
		if len(sent) != wantSent || len(b.Stalled) == 1 != wantRestart {
			t.Fatalf("after %d s: %d queries, restart %v", seconds, len(sent), len(b.Stalled) == 1)
		}
	}
	step(0, 0, false) // parked: never a restart, never a query
	b.moved = start
	step(1, 1, false)
	step(31, 2, false)
	step(40, 2, false) // the second query may still be answered
	step(61, 2, true)
	<-b.Stalled
	step(66, 3, false) // does the new stream deliver?
	step(120, 3, false)
	b.OnFrame([]byte(`{"service_type":19,"msg_type":1,"msg_content":{"code":200,"instant":{"drive":{"shift_state":1}}}}`))
	step(125, 4, false) // it does: back to the normal pace

	b.silent, b.moved = stalled, start.Add(12*time.Minute)
	step(12*60, 4, true) // a later stall is seen too
}

func TestHeartbeat(t *testing.T) {
	for _, c := range []struct {
		name           string
		on             bool
		gear, charging float64
		full, beats    int // in 15 minutes
	}{
		{"charging", true, 4, 2, 3, 27},
		{"charging, switched off", false, 4, 2, 3, 0},
		{"driving: the full queries are enough", true, 1, 15, 30, 0},
		{"parked", true, 4, 15, 0, 0},
	} {
		sent := make(chan []byte, 1000)
		b := &Bridge{Heartbeat: c.on, state: State{}, readings: readings{}, car: fakeCar{sent: sent}, uid: "1", vin: "V"}
		start, full, beats := time.Now(), 0, 0
		for after := time.Duration(0); after < 15*time.Minute; after += 5 * time.Second {
			now := start.Add(after)
			b.readings.add("car", map[string]any{"instant": map[string]any{
				"drive": map[string]any{"shift_state": c.gear}, "charge": map[string]any{"charging_state": c.charging}}}, now)
			b.silent = 0
			b.followOnce(now)
			for len(sent) > 0 {
				if q := string(<-sent); strings.Contains(q, `"msg_type":4`) {
					beats++
				} else {
					full++
				}
			}
		}
		if full != c.full || beats != c.beats {
			t.Errorf("%s: %d full queries and %d heartbeats, want %d and %d", c.name, full, beats, c.full, c.beats)
		}
	}
}

func TestNoHeartbeatToASilentCar(t *testing.T) {
	sent := make(chan []byte, 100)
	b := &Bridge{Heartbeat: true, silent: maxSilent, readings: readings{}, car: fakeCar{sent: sent}, uid: "1", vin: "V"}
	now := time.Now()
	b.readings.set("car", "charge.charging_state", "2", now)
	b.asked, b.restarted = now, now
	for i := range 60 {
		b.followOnce(now.Add(time.Duration(i) * 5 * time.Second))
	}
	if len(sent) != 0 {
		t.Fatalf("%d heartbeats to a silent car", len(sent))
	}
}
