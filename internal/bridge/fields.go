package bridge

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mmornati/xpeng-bridge/internal/i18n"
)

// Meaning explains one field. Its name, and a note if it needs one, are in the
// texts under the same path. Everything comes from xpengtoolkit's measurements,
// not from XPENG documentation; "to be confirmed" marks what it does not decode.
type Meaning struct {
	Unit         string
	Values       map[string]string               // raw value to its key in the texts
	above, below float64                         // when set, a value outside means "no reading"
	format       func(i18n.Texts, string) string // for values that need more than a unit
}

var (
	yesNo  = map[string]string{"0": "no", "1": "yes"}
	onOff  = map[string]string{"0": "off", "1": "on"}
	ajar   = map[string]string{"0": "door_closed", "1": "door_open"}
	levels = map[string]string{"0": "off", "1": "level_1", "2": "level_2", "3": "level_3"}
)

// Values we work out ourselves, because no single field gives them.
const (
	calcPlugged = "calc.plugged"
	calcCharge  = "calc.charge_state"
	calcRising  = "calc.soc_rising"
)

// catalogue is keyed by path without the "instant." prefix, because a REST
// snapshot has none.
var catalogue = map[string]Meaning{
	"charge.battery_soc":                             {Unit: "%"},
	"charge.max_range_charge":                        {Unit: "%"},
	"charge.charging_state":                          {Values: map[string]string{"0": "unplugged", "1": "plugged", "2": "charging", "3": "charge_done", "4": "charge_error", "8": "charge_idle", "15": "charge_no_code"}},
	"charge.time_to_complete_charge_min":             {Unit: "min"},
	"charge.slow_charge_port_status":                 {},
	"charge.fast_charge_port_status":                 {},
	"digital_vehicle.charge.charge_connector_status": {},
	"charge.electric_current_limit":                  {format: amps},
	"charge.fast_charge_add_mileage":                 {Unit: "km"},
	"charge.reserve_charge_start_time":               {},
	"charge.reserve_charge_end_time":                 {format: clock},
	"charge.battery_keep_warm_status":                {Values: onOff},
	"interval.charge.power":                          {Unit: "kW"},
	"interval.charge.voltage":                        {Unit: "V"},
	"interval.charge.electricity":                    {Unit: "A"},
	"chargeStatistics.completeTime":                  {format: func(_ i18n.Texts, raw string) string { return date(carClock(raw)) }},
	"charge.charge_capacity":                         {Unit: "kWh"},
	"charge.charge_gun_status":                       {Values: map[string]string{"0": "cable_none", "4": "cable_in"}},
	"digital_vehicle.drive.p_shift_st":               {format: func(_ i18n.Texts, raw string) string { return date(raw) }},
	"tpms.tpms_pressure_fr_std":                      {Unit: "kPa"},
	"tpms.tpms_pressure_re_std":                      {Unit: "kPa"},
	"chargeStatistics.usageElectricity":              {Unit: "kWh"},
	"chargeStatistics.addedRange":                    {Unit: "km"},
	"chargeStatistics.chargeTime":                    {format: duration},

	"odometer.avalible_driving_distance": {Unit: "km"},
	"odometer.total_mileage":             {Unit: "km"},
	"odometer.range_type":                {Values: map[string]string{"1": "NEDC", "2": "WLTP", "3": "CLTC", "4": "range_dynamic"}},

	"interval.drive.speed":      {Unit: "km/h"},
	"interval.drive.latitude":   {Unit: "°"},
	"interval.drive.longitude":  {Unit: "°"},
	"interval.drive.angle":      {Unit: "°"},
	"interval.drive.coordValid": {Values: yesNo},
	"drive.shift_state":         {Values: map[string]string{"0": "N", "1": "D", "2": "R", "3": "P", "4": "P"}},
	"ext.vehicleMode":           {Values: map[string]string{"0": "car_parked", "1": "car_standby", "2": "car_driving"}},
	"power.car_power_state":     {},

	"door.driver_door_lock_st":           {Values: map[string]string{"0": "unlocked", "1": "locked"}},
	"door.driver_door_ajar_st":           {Values: ajar},
	"door.passenger_door_ajar_st":        {Values: ajar},
	"door.rear_left_door_ajar_st":        {Values: ajar},
	"door.rear_right_door_ajar_st":       {Values: ajar},
	"door.bonnet_ajar_st":                {Values: map[string]string{"0": "lid_closed", "1": "lid_open"}},
	"door.trunk_ajar_st_new":             {Values: map[string]string{"0": "lid_closed", "1": "lid_closed", "3": "lid_open", "4": "lid_open", "5": "lid_open", "7": "lid_open", "8": "lid_open"}},
	"trunkPower.powerSwitch":             {Values: onOff},
	"trunkPower.timeToPowerOffInMin":     {Unit: "min"},
	"tpms.tpms_pressure_fl":              {Unit: "kPa", above: 0, below: 450},
	"tpms.tpms_pressure_fr":              {Unit: "kPa", above: 0, below: 450},
	"tpms.tpms_pressure_rl":              {Unit: "kPa", above: 0, below: 450},
	"tpms.tpms_pressure_rr":              {Unit: "kPa", above: 0, below: 450},
	"hvac.hvac_on":                       {Values: onOff},
	"hvac.hvac_auto":                     {Values: yesNo},
	"hvac.hvac_inner_temp_float":         {Unit: "°C", above: -60, below: 87.5},
	"hvac.hvac_temp_float":               {Unit: "°C"},
	"hvac.hvac_wind_speed":               {},
	"hvac.hvac_defrost":                  {Values: onOff},
	"hvac.hvac_mirror_heat_mode":         {Values: onOff},
	"seat.driver_seat_heat":              {Values: levels},
	"seat.passenger_seat_heat":           {Values: levels},
	"seat.left_rear_seat_heat":           {Values: levels},
	"seat.right_rear_seat_heat":          {Values: levels},
	"seat.driver_seat_ventilation":       {Values: levels},
	"seat.passenger_seat_ventilation":    {Values: levels},
	"seat.left_rear_seat_ventilation":    {Values: levels},
	"seat.right_rear_seat_ventilation":   {Values: levels},
	"power.power_mode":                   {Values: yesNo},
	"power.car_igon_state":               {Values: map[string]string{"0": "ignition_off", "2": "ignition_on"}},
	"tail.tail_status":                   {Values: map[string]string{"0": "lid_closed", "1": "lid_open"}},
	"charge.repeat_type":                 {Values: map[string]string{"0": "schedule_off", "2": "schedule_on"}},
	"charge.charge_connector_status":     {},
	calcPlugged:                          {Values: map[string]string{"0": "no", "1": "yes", "?": "unknown"}},
	calcRising:                           {Values: yesNo},
	calcCharge:                           {format: func(t i18n.Texts, raw string) string { return t.Value(raw) }},
	"hvac.hvac_silent_mode":              {Values: onOff},
	"hvac.hvac_clean_mode":               {Values: onOff},
	"steerWheel.steering_wheel_heat":     {Values: levels},
	"ext.soldier_camera_status":          {Values: onOff},
	"ext.sentinel_mode_sensitivity":      {},
	"ext.sentinel_mode_video_enable":     {},
	"hvac.hvac_quick_warm_mode":          {Values: onOff},
	"hvac.hvac_quick_cool_mode":          {Values: onOff},
	"door.temp_lock_st":                  {Values: yesNo},
	"window.front_left_window_position":  {format: window},
	"window.front_right_window_position": {format: window},
	"window.rear_left_window_position":   {format: window},
	"window.rear_right_window_position":  {format: window},
}

// Reading is the last value received for one field.
type Reading struct {
	Path string `json:"path"`
	Raw  string `json:"raw"`
	// Name, Text and Note are only filled for display, see explain.
	Name    string    `json:"name,omitempty"` // empty: meaning unknown
	Text    string    `json:"text,omitempty"`
	Note    string    `json:"note,omitempty"`
	Source  string    `json:"source"`
	At      time.Time `json:"at"`      // when we received it, not when the car measured it
	Changed time.Time `json:"changed"` // when the value last differed
}

type readings map[string]Reading

func date(raw string) string {
	ms, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || ms <= 0 {
		return raw
	}
	return time.UnixMilli(ms).Local().Format("2006-01-02 15:04")
}

// carClock corrects chargeStatistics.completeTime: the car sends its own wall
// clock as if it were in China. A charge that ends at 11:04 in Paris comes as
// 04:04. It expects the bridge and the car in the same time zone.
func carClock(raw string) string {
	ms, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || ms <= 0 {
		return raw
	}
	w := time.UnixMilli(ms).In(time.FixedZone("", 8*3600))
	return strconv.FormatInt(time.Date(w.Year(), w.Month(), w.Day(), w.Hour(), w.Minute(), w.Second(), w.Nanosecond(), time.Local).UnixMilli(), 10)
}

func duration(_ i18n.Texts, raw string) string {
	ms, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return raw
	}
	min := int(math.Round(ms / 60000))
	return fmt.Sprintf("%d h %02d", min/60, min%60)
}

// amps decodes the position of the app's slider, 1 to 27 for 6 to 32 A.
func amps(t i18n.Texts, raw string) string {
	n, ok := slider(raw)
	if !ok {
		return t.Value("no_reading")
	}
	return strconv.FormatFloat(n, 'f', -1, 64) + " A"
}

func slider(raw string) (float64, bool) {
	n, err := strconv.Atoi(raw)
	return float64(n + 5), err == nil && n >= 1 && n <= 27
}

// clock hides 31:63, which the car sends for "until the charge limit".
func clock(t i18n.Texts, raw string) string {
	if raw == "31:63" {
		return t.Value("until_limit")
	}
	return raw
}

func window(t i18n.Texts, raw string) string {
	f, err := strconv.ParseFloat(raw, 64)
	switch {
	case err != nil || f < 0 || f > 100:
		return t.Value("no_reading")
	case f == 100:
		return t.Value("door_closed")
	}
	return t.Value("door_open") + " (" + raw + ")"
}

// implausible reports the values the car sends while a sensor has not answered
// yet: 0 or about 700 kPa for a tyre, 87.5 °C for the cabin.
func implausible(path, raw string) bool {
	m := catalogue[path]
	f, err := strconv.ParseFloat(raw, 64)
	return m.below != 0 && err == nil && (f <= m.above || f >= m.below)
}

func noReading(path, raw string) bool {
	return raw == "" || raw == "null" || raw == "-1" || implausible(path, raw)
}

func isPosition(path string) bool {
	return path == "interval.drive.latitude" || path == "interval.drive.longitude"
}

// The car does not always announce a charge: sometimes nothing
// comes while the cloud's battery level went up. risingFor is how long such a rise
// counts: one percent takes about 25 minutes on a household socket.
const (
	risingFor = 30 * time.Minute
	cableFor  = 20 * time.Minute // then "no cable" is doubtful after a rise or with a charge plan
	cableMax  = 24 * time.Hour   // then it says nothing about now
	awakeFor  = 3 * time.Minute  // the car sends a full state every 30 s on the road
)

// onTheRoad reports a car that has just said it has no cable or is not in P.
// Its battery goes up too: slowing down charges it.
func (r readings) onTheRoad(now time.Time) bool {
	said := func(path, values string) bool {
		v, ok := r[path]
		return ok && v.Source == "car" && now.Sub(v.At) < awakeFor && len(v.Raw) == 1 && strings.Contains(values, v.Raw)
	}
	return said("charge.charge_gun_status", "0") || said("drive.shift_state", "012")
}

func (r readings) rising(now time.Time) bool {
	v := r[calcRising]
	return v.Raw == "1" && now.Sub(v.At) < risingFor
}

func (r readings) float(path string) (float64, bool) {
	f, err := strconv.ParseFloat(r[path].Raw, 64)
	return f, err == nil && !noReading(path, r[path].Raw)
}

// plugged reports "1", "0" or "?".
func (r readings) plugged(now time.Time) string {
	if r.rising(now) {
		return "1"
	}
	gun, connector := r["charge.charge_gun_status"], r["charge.charge_connector_status"].Raw
	if code := r["charge.charging_state"]; now.Sub(code.At) < risingFor && (code.Raw == "1" || code.Raw == "2" || code.Raw == "3") {
		return "1"
	}
	switch {
	case gun.Raw == "" || noReading(gun.Path, gun.Raw):
		return "?"
	case gun.Raw != "0" || len(connector) == 1 && connector >= "1" && connector <= "6":
		return "1"
	case now.Sub(gun.At) > cableMax, now.Sub(gun.At) > cableFor && (r.planned() || r[calcRising].Changed.After(gun.At)):
		return "?"
	}
	return "0"
}

func (r readings) planned() bool {
	v := r["charge.repeat_type"].Raw
	return v != "" && v != "null" && v != "0"
}

// charging needs a cable: a parked car can report power without one.
func (r readings) charging(now time.Time) bool {
	fresh := func(path string) bool { return now.Sub(r[path].At) < risingFor }
	power, ok := r.float("interval.charge.power")
	return r.rising(now) || r["charge.charging_state"].Raw == "2" && fresh("charge.charging_state") ||
		ok && power > 0 && fresh("interval.charge.power") && r.plugged(now) != "0"
}

// derive works out the values that need several fields.
func (r readings) derive(now time.Time) {
	code, ok := r["charge.charging_state"]
	if !ok {
		return
	}
	plugged := r.plugged(now)
	state := catalogue[code.Path].Values[code.Raw]
	switch {
	case r.charging(now):
		state = "charging"
	case code.Raw == "2" || now.Sub(code.At) >= risingFor:
		state = map[string]string{"1": "plugged", "0": "unplugged", "?": "unknown"}[plugged]
	case code.Raw == "0" && plugged == "1": // seen at 100 %, cable still in
		state = "plugged"
	case code.Raw != "15":
	case r.planned():
		state = "scheduled"
	case plugged == "1":
		state = "plugged"
	case plugged == "0":
		state = "unplugged"
	default:
		state = "unknown"
	}
	r.set("computed", calcPlugged, plugged, now)
	r.set("computed", calcCharge, state, now)
}

// keep reports whether to ignore a value from the cloud, which knows less than
// the car and scales the windows differently.
func (r readings) keep(source, path, raw string) bool {
	if source != "cloud" {
		return false
	}
	old, ok := r[path]
	return strings.HasPrefix(path, "window.") ||
		ok && old.Source == "car" && noReading(path, raw) && !noReading(path, old.Raw)
}

const (
	carFirst  = 2 * time.Minute    // the cloud's battery level and range can be older than that
	oldBy     = 1.0                // km: less can be rounding
	rangeType = 7 * 24 * time.Hour // how long the car's choice of range standard counts
)

// dropOld removes from a cloud snapshot the battery level, range and odometer
// that are older than what we know, or in another range standard. XPENG
// sometimes serves an old snapshot again: its odometer is then behind.
func (r readings) dropOld(instant map[string]any, now time.Time) {
	const soc, dist, kind, km = "charge.battery_soc", "odometer.avalible_driving_distance", "odometer.range_type", "odometer.total_mileage"
	drop := func(paths ...string) {
		for _, path := range paths {
			section, field, _ := strings.Cut(path, ".")
			if m, ok := instant[section].(map[string]any); ok {
				delete(m, field)
			}
		}
	}
	fresh := func(path string, age time.Duration) bool {
		v := r[path]
		return v.Source == "car" && !noReading(path, v.Raw) && now.Sub(v.At) < age
	}
	if last, ok := r.float(km); ok {
		if got, ok := number(instant, km); ok && got > 0 && got < last {
			drop(km)
			if last-got > oldBy {
				drop(soc, dist, kind)
			}
		}
	}
	if fresh(soc, carFirst) {
		drop(soc)
	}
	if fresh(dist, carFirst) {
		drop(dist, kind)
	}
	if fresh(kind, rangeType) {
		if got, ok := number(instant, kind); ok && got > 0 && strconv.FormatFloat(got, 'f', -1, 64) != r[kind].Raw {
			drop(dist)
		}
		drop(kind) // so that it stays known as the car's
	}
}

func (r readings) add(source string, root any, now time.Time) {
	valid, said := number(root, "interval.drive.coordValid")
	soc, hadSOC := r.float("charge.battery_soc")
	km, _ := r.float("odometer.total_mileage")
	flatten("", root, func(path, raw string) {
		path = strings.TrimPrefix(path, "instant.")
		old, ok := r[path]
		switch {
		case r.keep(source, path, raw):
		case ok && implausible(path, raw) && !noReading(path, old.Raw):
		case isPosition(path) && (said && valid == 0 || strings.Trim(raw, "0.") == ""):
		default:
			r.set(source, path, raw, now)
		}
	})
	if newSOC, ok := r.float("charge.battery_soc"); ok && hadSOC && source == "cloud" {
		newKm, _ := r.float("odometer.total_mileage")
		switch {
		case newSOC > soc && newKm == km && !r.onTheRoad(now):
			r.set("computed", calcRising, "1", now)
		case r[calcRising].Raw == "1" && (newSOC < soc || newKm != km || !r.rising(now)):
			r.set("computed", calcRising, "0", now)
		}
	}
	// The car itself says that the cable is out or the charge over: so is the rise.
	if source == "car" && r.rising(now) {
		gun, hasGun := number(root, "instant.charge.charge_gun_status")
		code, hasCode := number(root, "instant.charge.charging_state")
		if hasGun && gun == 0 || hasCode && code != 2 {
			r.set("computed", calcRising, "0", now)
		}
	}
	r.derive(now)
}

func (r readings) set(source, path, raw string, now time.Time) {
	v := Reading{Path: path, Raw: raw, Source: source, At: now, Changed: now}
	if old, ok := r[path]; ok && old.Raw == raw {
		v.Changed = old.Changed
	}
	r[path] = v
}

// explain fills in the texts of a known field.
func (v Reading) explain(t i18n.Texts) Reading {
	m, ok := catalogue[v.Path]
	if !ok {
		return v
	}
	v.Name, v.Note, v.Text = t.Fields[v.Path], t.Notes[v.Path], v.Raw
	switch {
	case noReading(v.Path, v.Raw):
		v.Text = t.Value("no_reading")
	case m.Values != nil:
		key, ok := m.Values[v.Raw]
		if !ok {
			key = "unknown_value"
		}
		v.Text = t.Value(key)
	case m.format != nil:
		v.Text = m.format(t, v.Raw)
	case m.Unit != "":
		v.Text = v.Raw + " " + m.Unit
		if f, err := strconv.ParseFloat(v.Raw, 64); err == nil && m.Unit != "°" {
			v.Text = strconv.FormatFloat(math.Round(f*100)/100, 'f', -1, 64) + " " + m.Unit
		}
	}
	return v
}

func flatten(path string, v any, emit func(path, raw string)) {
	join := func(k string) string {
		if path == "" {
			return k
		}
		return path + "." + k
	}
	switch v := v.(type) {
	case map[string]any:
		for k, x := range v {
			flatten(join(k), x, emit)
		}
	case []any:
		for i, x := range v {
			flatten(join(strconv.Itoa(i)), x, emit)
		}
	case float64:
		emit(path, strconv.FormatFloat(v, 'f', -1, 64))
	case string:
		emit(path, v)
	default:
		b, _ := json.Marshal(v)
		emit(path, string(b))
	}
}

// Readings lists every field received so far, known ones first.
func (b *Bridge) Readings() []Reading {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]Reading, 0, len(b.readings))
	for _, r := range b.readings {
		out = append(out, r.explain(b.Texts))
	}
	sort.Slice(out, func(i, j int) bool {
		if (out[i].Name == "") != (out[j].Name == "") {
			return out[i].Name != ""
		}
		return out[i].Path < out[j].Path
	})
	return out
}
