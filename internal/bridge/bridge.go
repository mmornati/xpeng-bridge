package bridge

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"

	"github.com/mmornati/xpeng-bridge/internal/i18n"
)

// PassiveQuery asks for the state without waking the car. The cloud nearly
// always answers it alone, with a stub.
func PassiveQuery(uid, vin string, now time.Time, seq int) []byte {
	return query(uid, vin, now, seq, 4, map[string]any{})
}

// FullQuery asks the car to upload its whole state. It wakes a sleeping car, so
// only a person sends it, with "ask-full", or Follow, which first needs proof
// that the car is awake.
func FullQuery(uid, vin string, now time.Time, seq int) []byte {
	return query(uid, vin, now, seq, 2, map[string]any{"cmd_type": 2})
}

func query(uid, vin string, now time.Time, seq, msgType int, content map[string]any) []byte {
	b, _ := json.Marshal(map[string]any{
		"target_id": vin, "msg_id": fmt.Sprintf("11%s%d%03d", uid, now.UnixMilli(), seq%1000),
		"protocol_ver": "2.0", "msg_content": content, "service_type": 19, "msg_type": msgType,
	})
	return b
}

// Bridge holds the car's state and publishes it to Home Assistant.
type Bridge struct {
	HA mqtt.Client // nil: log only
	ID string
	// Texts is the language of the names and states.
	Texts i18n.Texts
	// Live and Exports say what this program does. Home Assistant only gets the
	// entities of what is on.
	Live, Exports bool
	// Save keeps the last values across restarts. It may be nil.
	Save func(Snapshot) error
	// History keeps the values over time. It may be nil.
	History *History
	// Stalled asks for a new car stream when an awake car no longer answers.
	// It needs a buffer of one. It may be nil.
	Stalled chan struct{}
	// Heartbeat keeps the stream open between two full queries, see follow.go.
	Heartbeat bool

	mu          sync.Mutex
	state       State
	readings    readings
	lastActive  time.Time
	loggedIn    bool
	car         mqtt.Client
	uid, vin    string
	asked       time.Time
	beat        time.Time // the last heartbeat
	moved       time.Time // when the cloud's odometer last went up
	driving     bool      // the car last said it was in gear
	arrived     time.Time // when it then went to P; zero once followed up
	silent      int       // full queries without an answer
	restarted   time.Time // when a new stream was last asked for
	queries     int       // full queries sent on day
	day         string
	seq         int
	since       time.Time
	exportLogin bool      // the website that gives the exports wants a login
	exported    time.Time // the last automatic import
	software    *Software // nil until known
	picture     []byte
	message     *Message        // the last one sent
	known       map[string]bool // ids already seen; nil before the first list
}

// Snapshot is what the bridge knows. It holds the car's position.
type Snapshot struct {
	State    State              `json:"state"`
	Readings map[string]Reading `json:"readings"`
}

// oldSources are the names used in snapshots saved before the languages existed.
var oldSources = map[string]string{"flux": "car", "calcul": "computed"}

// Restore puts back a saved snapshot, before any new value arrives.
func (b *Bridge) Restore(s Snapshot) {
	if s.State == nil || s.Readings == nil {
		return
	}
	b.state, b.readings = s.State, readings{}
	for path, v := range s.Readings {
		if source, ok := oldSources[v.Source]; ok {
			v.Source = source
		}
		if v.Source == "computed" && path != calcRising || // that one is an event, with its own age limit
			v.Source == "cloud" && strings.HasPrefix(path, "window.") {
			continue
		}
		b.readings.set(v.Source, path, v.Raw, v.At)
		restored := b.readings[path]
		restored.Changed = v.Changed
		b.readings[path] = restored
	}
	b.readings.derive(time.Now())
}

func wait(t mqtt.Token) error {
	if !t.WaitTimeout(10 * time.Second) {
		return errors.New("mqtt timeout")
	}
	return t.Error()
}

func (b *Bridge) publish(topic string, payload []byte) {
	if b.HA == nil || !b.HA.IsConnectionOpen() { // Announce repeats it on connection
		return
	}
	if err := wait(b.HA.Publish(topic, 1, true, payload)); err != nil {
		slog.Warn("home assistant publish failed", "topic", topic, "error", err)
	}
}

// Announce (re)creates the device in Home Assistant and repeats what is known.
func (b *Bridge) Announce() {
	b.mu.Lock()
	defer b.mu.Unlock()
	topic, cfg := Discovery(b.ID, b.Texts, b.Live, b.Exports)
	b.publish(topic, cfg)
	b.publish(BridgeTopic(b.ID), []byte("online"))
	if b.Exports {
		b.publishExport()
	}
	if !b.Live {
		return
	}
	b.publishSession()
	b.publishState()
	b.publishExtras()
	b.publishMessage()
	b.newDay(time.Now())
	b.publishQueries()
}

// SetSession tells Home Assistant whether a person has to log in again.
func (b *Bridge) SetSession(loggedIn bool, since time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.loggedIn, b.since = loggedIn, since
	b.publishSession()
}

func (b *Bridge) publishSession() {
	car, login := "online", "OFF"
	if !b.loggedIn {
		car, login = "offline", "ON"
	}
	b.publish("xpeng/"+b.ID+"/login_required", []byte(login))
	b.publish("xpeng/"+b.ID+"/availability", []byte(car))
	if !b.since.IsZero() {
		b.publish("xpeng/"+b.ID+"/session_since", []byte(b.since.Format(time.RFC3339)))
	}
}

// SetExport tells whether the automatic exports need a person, and when the last
// one was added.
func (b *Bridge) SetExport(loginRequired bool, last time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.exportLogin, b.exported = loginRequired, last
	b.publishExport()
}

func (b *Bridge) publishExport() {
	login := "OFF"
	if b.exportLogin {
		login = "ON"
	}
	b.publish("xpeng/"+b.ID+"/export_login_required", []byte(login))
	if !b.exported.IsZero() {
		b.publish("xpeng/"+b.ID+"/last_export", []byte(b.exported.Format(time.RFC3339)))
	}
}

func (b *Bridge) publishState() {
	if len(b.state) > 0 {
		out, _ := json.Marshal(b.values(time.Now()))
		b.publish("xpeng/"+b.ID+"/state", out)
	}
}

// newDay restarts the count of full queries at midnight.
func (b *Bridge) newDay(now time.Time) bool {
	day := now.Local().Format(time.DateOnly)
	if day == b.day {
		return false
	}
	b.day, b.queries = day, 0
	return true
}

func (b *Bridge) publishQueries() {
	b.publish("xpeng/"+b.ID+"/queries", []byte(strconv.Itoa(b.queries)))
	if b.queries > 0 {
		b.publish("xpeng/"+b.ID+"/last_query", []byte(b.asked.Format(time.RFC3339)))
	}
}

// OnFrame applies a message pushed by the car.
func (b *Bridge) OnFrame(p []byte) {
	c, ok := frameContent(p)
	n := 0
	flatten("", c, func(string, string) { n++ })
	slog.Info("car message", "bytes", len(p), "state", ok, "fields", n)
	if ok {
		b.apply("car", c)
	}
}

// OnCloudState applies a REST snapshot, which has the shape of a frame's
// "instant" section.
func (b *Bridge) OnCloudState(p []byte) error {
	var m map[string]any
	if err := json.Unmarshal(p, &m); err != nil {
		return err
	}
	if len(m) == 0 {
		return errors.New("the cloud returned no state")
	}
	b.apply("cloud", map[string]any{"instant": m})
	return nil
}

func (b *Bridge) apply(source string, content map[string]any) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.state == nil {
		b.state, b.readings = State{}, readings{}
	}
	delete(content, "code")
	now := time.Now()
	if instant, ok := content["instant"].(map[string]any); ok && source == "cloud" {
		b.readings.dropOld(instant, now)
	}
	b.readings.add(source, content, now)
	b.noteGear(now)
	if b.History != nil {
		b.History.add(b.readings.lines(now))
	}
	if b.Save != nil {
		defer func() {
			if err := b.Save(Snapshot{b.state, b.readings}); err != nil {
				slog.Warn("values not saved", "error", err)
			}
		}()
	}
	if source == "car" && content["instant"] != nil {
		if m, ok := content["instant"].(map[string]any); ok && len(m) > 0 {
			b.silent = 0
		}
	}
	odometer, known := b.state["odometer"]
	if !b.state.merge(content) {
		return
	}
	if source == "cloud" && known && b.state["odometer"] > odometer {
		b.moved = now
	}
	// The cloud never carries speed or power, so with it they would be old ones.
	moving := source == "car" && (b.state["speed"] > 0 || b.readings.charging(time.Now()))
	if moving || known && b.state["odometer"] > odometer {
		b.lastActive = time.Now()
	}
	b.publishState()
}

// Active reports recent evidence that the car is driving or charging.
func (b *Bridge) Active() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return time.Since(b.lastActive) < 5*time.Minute
}

// SetCar gives the bridge the open stream, or nil when it closes.
func (b *Bridge) SetCar(car mqtt.Client, uid, vin string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.car, b.uid, b.vin = car, uid, vin
}

// Ask sends one passive query.
func (b *Bridge) Ask(now time.Time) error { return b.ask(now, "passive", PassiveQuery) }

// keepOpen sends one heartbeat, which is a passive query. It leaves asked alone,
// so that it never delays a full query.
func (b *Bridge) keepOpen(now time.Time) error { return b.ask(now, "heartbeat", PassiveQuery) }

// AskFull sends one query that can wake the car.
func (b *Bridge) AskFull(now time.Time) error { return b.ask(now, "full", FullQuery) }

func (b *Bridge) ask(now time.Time, kind string, build func(uid, vin string, now time.Time, seq int) []byte) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.car == nil || !b.car.IsConnectionOpen() {
		return errors.New("the car stream is not open")
	}
	last := &b.asked
	if kind == "heartbeat" {
		last = &b.beat
	}
	if now.Sub(b.asked) < askGap || now.Sub(*last) < askGap {
		return errors.New("already asked less than 30 seconds ago")
	}
	*last = now
	b.seq++
	if kind == "full" {
		b.newDay(now)
		b.queries++
		b.publishQueries()
	}
	slog.Info("query sent", "kind", kind)
	return wait(b.car.Publish("Xmart/Send/User/"+b.uid, 1, false, build(b.uid, b.vin, now, b.seq)))
}

// Poll sends passive queries until stop is closed.
func (b *Bridge) Poll(parked, active time.Duration, stop <-chan struct{}) {
	for last := (time.Time{}); ; {
		every := parked
		if b.Active() {
			every = active
		}
		if time.Since(last) >= every {
			if err := b.Ask(time.Now()); err != nil {
				slog.Warn("passive query", "error", err)
			} else {
				last = time.Now()
			}
		}
		select {
		case <-stop:
			return
		case <-time.After(5 * time.Second):
		}
	}
}
