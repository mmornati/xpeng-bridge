package bridge

import (
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
	"github.com/mmornati/xpeng-bridge/internal/i18n"
	broker "github.com/mochi-mqtt/server/v2"
	"github.com/mochi-mqtt/server/v2/hooks/auth"
	"github.com/mochi-mqtt/server/v2/listeners"
)

const drive = `{"msg_content":{"code":200,"interval":{"drive":{"latitude":48.85,"longitude":2.35,"coordValid":1,"speed":"44.33"}},"instant":{}},"msg_type":1,"service_type":19}`
const full = `{"msg_content":{"code":200,"interval":{"drive":{"latitude":1,"longitude":1,"coordValid":0}},"instant":{"charge":{"battery_soc":71},"odometer":{"total_mileage":12345.6},"hvac":{"hvac_inner_temp_float":87.5}}},"msg_type":1,"service_type":19}`

// The tests speak French: its states are the ones a dashboard already waits for.
var french = language("fr")

func language(code string) i18n.Texts {
	t, err := i18n.Load(code)
	if err != nil {
		panic(err)
	}
	return t
}

func text(r readings, path string) string { return r[path].explain(french).Text }

func TestFrames(t *testing.T) {
	b := &Bridge{ID: "abc", Texts: french}
	b.OnFrame([]byte(drive))
	b.OnFrame([]byte(full))
	s := b.state
	if s["soc"] != 71 || s["speed"] != 44.33 {
		t.Fatalf("partial frames not merged: %v", s)
	}
	if s["latitude"] != 48.85 {
		t.Fatal("an invalid fix moved the car")
	}
	if _, ok := s["cabin_temp"]; ok {
		t.Fatal("placeholder temperature published")
	}
	b.OnFrame([]byte(`{"msg_content":{"code":500,"instant":{"charge":{"battery_soc":1}}},"msg_type":1,"service_type":19}`))
	if s["soc"] != 71 {
		t.Fatal("error frame accepted")
	}
}

func TestReadings(t *testing.T) {
	b := &Bridge{ID: "abc", Texts: french}
	if b.OnCloudState([]byte(`{}`)) == nil || b.OnCloudState([]byte(`null`)) == nil {
		t.Fatal("an empty answer passed for a state")
	}
	if err := b.OnCloudState([]byte(`{"charge":{"battery_soc":50},"door":{"driver_door_lock_st":1},"hvac":{"hvac_inner_temp_float":87.5,"hvac_on":-1},"new":{"thing":[1]},"window":{"front_left_window_position":3}}`)); err != nil {
		t.Fatal(err)
	}
	b.OnFrame([]byte(full))
	got := map[string]Reading{}
	all := b.Readings()
	for _, r := range all {
		got[r.Path] = r
	}
	for path, want := range map[string]string{"charge.battery_soc": "71 %", "door.driver_door_lock_st": "verrouillée",
		"hvac.hvac_inner_temp_float": "pas de mesure", "hvac.hvac_on": "pas de mesure", "new.thing.0": ""} {
		if r, ok := got[path]; !ok || r.Text != want {
			t.Errorf("%s: %+v, want %q", path, r, want)
		}
	}
	if r, ok := got["window.front_left_window_position"]; ok {
		t.Errorf("the cloud's window value was kept: %+v", r)
	}
	if got["charge.battery_soc"].Source != "car" || got["door.driver_door_lock_st"].Source != "cloud" {
		t.Error("wrong source")
	}
	if all[len(all)-1].Name != "" {
		t.Error("unknown fields must come last")
	}
}

func TestCloudDoesNotDegradeTheStream(t *testing.T) {
	b := &Bridge{ID: "abc", Texts: french}
	b.OnFrame([]byte(`{"msg_content":{"code":200,"instant":{"window":{"front_left_window_position":100},"hvac":{"hvac_on":0},
		"door":{"driver_door_lock_st":1},"chargeStatistics":{"usageElectricity":5.550000190734863}}},"msg_type":1,"service_type":19}`))
	if err := b.OnCloudState([]byte(`{"window":{"front_left_window_position":3},"hvac":{"hvac_on":-1},"door":{"driver_door_lock_st":0}}`)); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{"window.front_left_window_position": "fermée", "hvac.hvac_on": "arrêt",
		"door.driver_door_lock_st": "déverrouillée", "chargeStatistics.usageElectricity": "5.55 kWh"} {
		if got := text(b.readings, path); got != want {
			t.Errorf("%s = %q, want %q", path, got, want)
		}
	}
}

// The cases are the ones xpengtoolkit measured on real cars.
func TestDerivedChargeState(t *testing.T) {
	for _, c := range []struct{ charge, power, plugged, state string }{
		{`{"charging_state":15,"charge_gun_status":0,"charge_connector_status":7,"repeat_type":0}`, "0", "non", "débranchée"},
		{`{"charging_state":15,"charge_gun_status":0,"charge_connector_status":7,"repeat_type":2}`, "0", "non", "programmée"},
		{`{"charging_state":1,"charge_gun_status":4,"charge_connector_status":7,"repeat_type":0}`, "0", "oui", "branchée"},
		{`{"charging_state":15,"charge_gun_status":4,"repeat_type":0}`, "5.2", "oui", "en charge"},
		{`{"charging_state":15,"charge_gun_status":0,"charge_connector_status":7}`, "3", "non", "débranchée"},
	} {
		b := &Bridge{}
		b.OnFrame([]byte(`{"msg_content":{"code":200,"instant":{"charge":` + c.charge + `},"interval":{"charge":{"power":` + c.power + `}}},"msg_type":1,"service_type":19}`))
		if got := text(b.readings, calcPlugged); got != c.plugged {
			t.Errorf("%s: plugged %q, want %q", c.charge, got, c.plugged)
		}
		if got := text(b.readings, calcCharge); got != c.state {
			t.Errorf("%s: state %q, want %q", c.charge, got, c.state)
		}
	}
	r := readings{}
	old := time.Now().Add(-time.Hour)
	r.set("car", "charge.charge_gun_status", "0", old)
	r.set("car", "charge.repeat_type", "2", old)
	if got := r.plugged(time.Now()); got != "?" {
		t.Errorf("silent car with a charge plan: %q", got)
	}
}

func TestCloudShowsACharge(t *testing.T) {
	r := readings{}
	start := time.Now()
	r.add("car", map[string]any{"instant": map[string]any{"charge": map[string]any{"charging_state": 15.0, "charge_gun_status": 0.0, "battery_soc": 78.0},
		"odometer": map[string]any{"total_mileage": 100.0}}}, start)
	cloud := func(minutes int, soc, km float64) string {
		r.add("cloud", map[string]any{"instant": map[string]any{"charge": map[string]any{"battery_soc": soc}, "odometer": map[string]any{"total_mileage": km}}},
			start.Add(time.Duration(minutes)*time.Minute))
		return text(r, calcCharge) + ", " + text(r, calcPlugged)
	}
	for _, c := range []struct {
		minutes int
		soc, km float64
		want    string
	}{
		{5, 78, 100, "débranchée, non"},
		{10, 79, 100, "en charge, oui"},
		{35, 79, 100, "en charge, oui"},
		{45, 79, 100, "impossible à savoir, impossible à savoir"}, // too old to say
		{50, 80, 100, "en charge, oui"},
		{55, 79, 104, "impossible à savoir, impossible à savoir"}, // it left
	} {
		if got := cloud(c.minutes, c.soc, c.km); got != c.want {
			t.Errorf("after %d min: %q, want %q", c.minutes, got, c.want)
		}
	}
}

func TestCarClock(t *testing.T) {
	paris, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		t.Fatal(err)
	}
	defer func(l *time.Location) { time.Local = l }(time.Local)
	time.Local = paris
	if want := time.Date(2026, 1, 15, 12, 0, 0, 0, paris).UnixMilli(); carClock("1768449600000") != strconv.FormatInt(want, 10) {
		t.Errorf("got %s, want %d", carClock("1768449600000"), want)
	}
	if carClock("0") != "0" {
		t.Error("no charge yet")
	}
	r := readings{}
	now := time.Now()
	r.add("car", map[string]any{"instant": map[string]any{"charge": map[string]any{"charge_capacity": 8.0}}}, now)
	if got := r.lines(now); len(got) != 1 || !strings.HasPrefix(got[0], "xpeng_log,param=CHARGE_ENERGY value=8 ") {
		t.Errorf("charge energy: %q", got)
	}
}

// Unplugged during a charge, two minutes after the cloud's level went up.
func TestCarSaysTheCableIsOut(t *testing.T) {
	r := readings{}
	start := time.Now()
	add := func(source string, minutes int, charge map[string]any) {
		r.add(source, map[string]any{"instant": map[string]any{"charge": charge}}, start.Add(time.Duration(minutes)*time.Minute))
	}
	add("car", 0, map[string]any{"charging_state": 2.0, "charge_gun_status": 4.0, "battery_soc": 88.0})
	add("cloud", 5, map[string]any{"battery_soc": 89.0})
	if got := text(r, calcCharge); got != "en charge" {
		t.Fatalf("before: %q", got)
	}
	add("car", 7, map[string]any{"charging_state": 15.0, "charge_gun_status": 0.0})
	if got := text(r, calcCharge) + ", " + text(r, calcPlugged); got != "débranchée, non" {
		t.Fatalf("unplugged: %q", got)
	}
	add("car", 10, map[string]any{"charging_state": 2.0, "charge_gun_status": 4.0})
	add("cloud", 120, map[string]any{"battery_soc": 100.0})
	add("car", 122, map[string]any{"charging_state": 0.0, "charge_gun_status": 4.0})
	if got := text(r, calcCharge) + ", " + text(r, calcPlugged); got != "branchée, oui" {
		t.Fatalf("full: %q", got)
	}
}

func TestSlowingDownIsNotACharge(t *testing.T) {
	r := readings{}
	start := time.Now()
	add := func(source string, after time.Duration, soc float64) string {
		charge := map[string]any{"battery_soc": soc}
		instant := map[string]any{"charge": charge, "odometer": map[string]any{"total_mileage": 100.0}}
		if source == "car" {
			charge["charging_state"], charge["charge_gun_status"] = 15.0, 0.0
			instant["drive"] = map[string]any{"shift_state": 1.0}
		}
		r.add(source, map[string]any{"instant": instant}, start.Add(after))
		return text(r, calcCharge) + ", " + text(r, calcPlugged)
	}
	add("cloud", 0, 50)
	add("car", time.Minute, 50)
	if got := add("cloud", 90*time.Second, 51); got != "débranchée, non" {
		t.Errorf("on the road: %q", got)
	}
	// Parked and silent: the last word of the car still holds.
	if got := add("cloud", 2*time.Hour, 51); got != "débranchée, non" {
		t.Errorf("parked: %q", got)
	}
	if got := add("cloud", 2*time.Hour+10*time.Minute, 52); got != "en charge, oui" {
		t.Errorf("a charge nobody announced: %q", got)
	}
}

func TestPlaceholdersKeepTheLastReading(t *testing.T) {
	b := &Bridge{}
	send := func(tyre, temp, lat, valid string) {
		b.OnFrame([]byte(`{"msg_content":{"code":200,"instant":{"tpms":{"tpms_pressure_fl":` + tyre + `},"hvac":{"hvac_inner_temp_float":` + temp +
			`}},"interval":{"drive":{"latitude":` + lat + `,"coordValid":` + valid + `}}},"msg_type":1,"service_type":19}`))
	}
	send("0", "87.5", "0", "0")
	if got := text(b.readings, "tpms.tpms_pressure_fl"); got != "pas de mesure" {
		t.Errorf("first placeholder: %q", got)
	}
	send("217", "6", "1.5", "1")
	send("700", "87.5", "2.5", "0")
	for path, want := range map[string]string{"tpms.tpms_pressure_fl": "217", "hvac.hvac_inner_temp_float": "6", "interval.drive.latitude": "1.5"} {
		if got := b.readings[path].Raw; got != want {
			t.Errorf("%s = %q, want %q", path, got, want)
		}
	}
}

func TestRestoreExplainsOldValuesAgain(t *testing.T) {
	at := time.Now().Add(-10 * time.Minute)
	b := &Bridge{}
	b.Restore(Snapshot{State{}, map[string]Reading{
		"charge.charging_state":    {Raw: "15", Text: "valeur inconnue", Source: "flux", At: at, Changed: at},
		"charge.charge_gun_status": {Raw: "0", Source: "flux", At: at, Changed: at},
	}})
	if got := text(b.readings, calcCharge); got != "débranchée" || !b.readings["charge.charging_state"].At.Equal(at) || b.readings["charge.charging_state"].Source != "car" {
		t.Fatalf("restored: %q %+v", got, b.readings)
	}
}

func TestFormats(t *testing.T) {
	r := readings{}
	for path, c := range map[string][2]string{
		"charge.electric_current_limit":    {"27", "32 A"},
		"window.rear_left_window_position": {"40", "ouverte (40)"},
		"charge.reserve_charge_end_time":   {"31:63", "à la limite de charge"},
		"chargeStatistics.chargeTime":      {"8071000", "2 h 15"},
	} {
		if r.set("car", path, c[0], time.Now()); text(r, path) != c[1] {
			t.Errorf("%s: %q, want %q", path, text(r, path), c[1])
		}
	}
}

func TestHistory(t *testing.T) {
	var mu sync.Mutex
	var got []string
	down := true
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if down { // the first try fails: nothing may be lost
			down = false
			http.Error(w, "down", 503)
			return
		}
		body, _ := io.ReadAll(r.Body)
		got = append(got, strings.Split(string(body), "\n")...)
		w.WriteHeader(204)
	}))
	defer srv.Close()
	h := &History{url: srv.URL, lines: make(chan string, 100), retry: time.Millisecond}
	go h.run()
	b := &Bridge{History: h}
	before := time.Now().UnixMilli()
	b.OnFrame([]byte(`{"msg_content":{"code":200,"instant":{"charge":{"battery_soc":71},"chargeStatistics":{"usageElectricity":5.55},"tpms":{"tpms_pressure_fl":700},"door":{"driver_door_lock_st":1}},"interval":{"drive":{"speed":"44.330000"}}},"msg_type":1,"service_type":19}`))
	b.OnFrame([]byte(`{"msg_content":{"code":200,"interval":{"drive":{"speed":"0.000000"}}},"msg_type":1,"service_type":19}`))
	deadline := time.Now().Add(5 * time.Second)
	for {
		mu.Lock()
		n := len(got)
		mu.Unlock()
		if n >= 4 || time.Now().After(deadline) {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(20 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	var plain []string
	for _, l := range got {
		i := strings.LastIndex(l, " ")
		at, err := strconv.ParseInt(l[i+1:], 10, 64)
		if err != nil || at < before || at > time.Now().UnixMilli() {
			t.Errorf("bad time: %s", l)
		}
		plain = append(plain, l[:i])
	}
	slices.Sort(plain)
	want := []string{"xpeng_log,param=LAST_CHARGE_ENERGY value=5.55", "xpeng_log,param=SOC value=71", "xpeng_log,param=SPEED value=0", "xpeng_log,param=SPEED value=44.33"}
	if !slices.Equal(plain, want) {
		t.Fatalf("written: %q", plain)
	}
}

func startBroker(t *testing.T) string {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := broker.New(&broker.Options{Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	_ = s.AddHook(new(auth.AllowHook), nil)
	if err := s.AddListener(listeners.NewNet("t", l)); err != nil {
		t.Fatal(err)
	}
	if err := s.Serve(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return "tcp://" + l.Addr().String()
}

func dial(t *testing.T, url, id string) mqtt.Client {
	c := mqtt.NewClient(mqtt.NewClientOptions().AddBroker(url).SetClientID(id))
	if err := wait(c.Connect()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Disconnect(50) })
	return c
}

func TestEndToEnd(t *testing.T) {
	carURL, haURL := startBroker(t), startBroker(t)
	cloud, ha := dial(t, carURL, "cloud"), dial(t, haURL, "ha")
	sent, got := make(chan []byte, 10), make(chan mqtt.Message, 20)
	_ = wait(cloud.Subscribe("Xmart/Send/User/#", 1, func(_ mqtt.Client, m mqtt.Message) { sent <- m.Payload() }))
	_ = wait(ha.Subscribe("#", 1, func(_ mqtt.Client, m mqtt.Message) { got <- m }))

	b := &Bridge{HA: dial(t, haURL, "bridge"), ID: "abc"}
	b.Announce()
	car := dial(t, carURL, "bridge")
	_ = wait(car.Subscribe("Xmart/Msg/User/42", 1, func(_ mqtt.Client, m mqtt.Message) { b.OnFrame(m.Payload()) }))
	stop := make(chan struct{})
	defer close(stop)
	if b.Ask(time.Now()) == nil {
		t.Fatal("asked without a stream")
	}
	b.SetCar(car, "42", "TESTVIN")
	go b.Poll(time.Hour, time.Minute, stop)

	select {
	case p := <-sent:
		var q map[string]any
		_ = json.Unmarshal(p, &q)
		if c, _ := q["msg_content"].(map[string]any); len(c) != 0 || q["msg_type"] != 4.0 || q["service_type"] != 19.0 {
			t.Fatalf("not a passive query: %s", p)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no query sent")
	}
	if b.Ask(time.Now()) == nil || b.AskFull(time.Now()) == nil {
		t.Fatal("two queries in a row were sent")
	}
	if err := b.AskFull(time.Now().Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	select {
	case p := <-sent:
		if !strings.Contains(string(p), `"cmd_type":2`) || !strings.Contains(string(p), `"msg_type":2`) {
			t.Fatalf("not a full query: %s", p)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no full query sent")
	}
	cloud.Publish("Xmart/Msg/User/42", 1, false, drive)
	for deadline := time.After(5 * time.Second); ; {
		select {
		case m := <-got:
			if strings.HasSuffix(m.Topic(), "/state") {
				if !strings.Contains(string(m.Payload()), `"latitude":48.85`) {
					t.Fatalf("state: %s", m.Payload())
				}
				return
			}
		case <-deadline:
			t.Fatal("state never reached the HA broker")
		}
	}
}

func TestActivity(t *testing.T) {
	b := &Bridge{ID: "abc", Texts: french}
	_ = b.OnCloudState([]byte(`{"odometer":{"total_mileage":100},"charge":{"battery_soc":50}}`))
	if b.Active() {
		t.Fatal("a first reading is not a trip")
	}
	_ = b.OnCloudState([]byte(`{"odometer":{"total_mileage":101}}`))
	if !b.Active() || b.state["soc"] != 50 {
		t.Fatal("the odometer moved, so the car is driving")
	}
}

func TestDiscovery(t *testing.T) {
	_, b := Discovery("abc", french, true, true)
	var d struct {
		Cmps map[string]struct {
			ID           string           `json:"unique_id"`
			Availability []map[string]any `json:"availability"`
		} `json:"cmps"`
	}
	if err := json.Unmarshal(b, &d); err != nil {
		t.Fatal(err)
	}
	// The login alert must stay visible once the car's data is stale.
	if len(d.Cmps["login_required"].Availability) != 1 || len(d.Cmps["soc"].Availability) != 2 {
		t.Fatalf("availability: %s", b)
	}
}

// broker records what is published.
type recorder struct {
	mqtt.Client
	sent []string
}

func (b *recorder) IsConnectionOpen() bool { return true }

func (b *recorder) Publish(_ string, _ byte, _ bool, p any) mqtt.Token {
	b.sent = append(b.sent, string(p.([]byte)))
	return &mqtt.DummyToken{}
}

func TestOnlyNewMessagesAreSent(t *testing.T) {
	ha := &recorder{}
	b := &Bridge{ID: "abc", HA: ha}
	list := []Message{{ID: "1", Text: "one"}, {ID: "2", Text: "two"}}
	b.AddMessages(list)
	b.AddMessages(list)
	if len(ha.sent) != 1 || !strings.Contains(ha.sent[0], `"two"`) {
		t.Fatalf("at the start: %q", ha.sent)
	}
	b.AddMessages(append(list, Message{ID: "3", Title: "three"}, Message{ID: "4", Text: "four"}))
	if len(ha.sent) != 3 || !strings.Contains(ha.sent[1], `"three"`) || !strings.Contains(ha.sent[2], `"four"`) {
		t.Fatalf("new messages: %q", ha.sent)
	}
	b = &Bridge{ID: "abc", HA: ha}
	b.AddMessages(nil)
	b.AddMessages(list[:1])
	if len(ha.sent) != 4 {
		t.Fatalf("the first message ever: %q", ha.sent)
	}
}

func TestDiscoveryOfWhatIsOn(t *testing.T) {
	list := func(live, exports bool) (named, removed int, last bool) {
		var d struct{ Cmps map[string]map[string]any }
		_, b := Discovery("abc", french, live, exports)
		if err := json.Unmarshal(b, &d); err != nil {
			t.Fatal(err)
		}
		for key, c := range d.Cmps {
			switch {
			case c["p"] == nil:
				t.Errorf("%s has no platform", key)
			case len(c) == 1:
				removed++
			default:
				named++
			}
		}
		return named, removed, d.Cmps["last_export"]["name"] != nil
	}
	all, none, _ := list(true, true)
	if none != 0 {
		t.Errorf("%d entities missing with everything on", none)
	}
	if n, r, last := list(false, true); n != 2 || r != all-2 || !last {
		t.Errorf("exports alone: %d entities, %d removed", n, r)
	}
	if n, r, last := list(true, false); n != all-2 || r != 2 || last {
		t.Errorf("car alone: %d entities, %d removed", n, r)
	}
}

func TestOldCloudValuesAreDropped(t *testing.T) {
	const old = 10 * time.Minute
	for _, c := range []struct {
		name            string
		ago             time.Duration // since the car spoke
		soc, dist, kind float64       // from the cloud; the car said 60 %, 250 km, standard 4
		km              float64       // the car said 1000
		wantSOC, wantKm string
		wantDist        string
	}{
		{"newer", old, 58, 240, 4, 1010, "58", "1010", "240"},
		{"same place, charged", old, 80, 330, 4, 1000, "80", "1000", "330"},
		{"odometer rounded down", old, 61, 254, 4, 999, "61", "1000", "254"},
		{"old snapshot", old, 90, 380, 4, 950, "60", "1000", "250"},
		{"the car has just spoken", time.Minute, 59, 246, 4, 1001, "60", "1001", "250"},
		{"another range standard", old, 58, 380, 1, 1010, "58", "1010", "250"},
		{"no standard given", old, 58, 240, -1, 1010, "58", "1010", "240"},
	} {
		b := &Bridge{}
		b.apply("car", map[string]any{"instant": map[string]any{
			"charge":   map[string]any{"battery_soc": 60.0},
			"odometer": map[string]any{"avalible_driving_distance": 250.0, "range_type": 4.0, "total_mileage": 1000.0}}})
		for path, v := range b.readings {
			v.At = v.At.Add(-c.ago)
			b.readings[path] = v
		}
		b.apply("cloud", map[string]any{"instant": map[string]any{
			"charge":   map[string]any{"battery_soc": c.soc},
			"odometer": map[string]any{"avalible_driving_distance": c.dist, "range_type": c.kind, "total_mileage": c.km}}})
		for _, w := range []struct{ key, path, want string }{
			{"soc", "charge.battery_soc", c.wantSOC},
			{"range", "odometer.avalible_driving_distance", c.wantDist},
			{"odometer", "odometer.total_mileage", c.wantKm},
		} {
			if got, state := b.readings[w.path].Raw, strconv.FormatFloat(b.state[w.key], 'f', -1, 64); got != w.want || state != w.want {
				t.Errorf("%s: %s is %s on the page and %s in Home Assistant, want %s", c.name, w.key, got, state, w.want)
			}
		}
		if v := b.readings["odometer.range_type"]; v.Raw != "4" || v.Source != "car" {
			t.Errorf("%s: range standard %s from the %s", c.name, v.Raw, v.Source)
		}
	}
}

func TestMinusOneIsNoReading(t *testing.T) {
	b := &Bridge{}
	frame := func(dist, speed, power float64) {
		b.apply("car", map[string]any{
			"instant":  map[string]any{"odometer": map[string]any{"avalible_driving_distance": dist}},
			"interval": map[string]any{"drive": map[string]any{"speed": speed}, "charge": map[string]any{"power": power}}})
	}
	frame(250, 50, 7)
	frame(-1, -1, -1)
	got := b.values(time.Now())
	_, speed := got["speed"]
	_, power := got["charge_power"]
	if got["range"] != 250.0 || speed || power {
		t.Fatalf("%v", got)
	}
}
