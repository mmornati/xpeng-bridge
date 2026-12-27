package bridge

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Meaning explains one field. Everything comes from xpengtoolkit's
// measurements, not from XPENG documentation. "à confirmer" marks what
// xpengtoolkit does not decode.
type Meaning struct {
	Name, Unit, Note string
	Values           map[string]string
	above, below     float64             // when set, a value outside means "no reading"
	format           func(string) string // for values that need more than a unit
}

var (
	yesNo  = map[string]string{"0": "non", "1": "oui"}
	onOff  = map[string]string{"0": "arrêt", "1": "marche"}
	ajar   = map[string]string{"0": "fermée", "1": "ouverte"}
	levels = map[string]string{"0": "arrêt", "1": "niveau 1", "2": "niveau 2", "3": "niveau 3"}
)

// Values we work out ourselves, because no single field gives them.
const (
	calcPlugged = "calc.plugged"
	calcCharge  = "calc.charge_state"
	calcRising  = "calc.soc_rising"
)

const windowNote = "100 = fermée ; lue seulement dans le flux, le cloud donne d'autres valeurs"

// catalogue is keyed by path without the "instant." prefix, because a REST
// snapshot has none.
var catalogue = map[string]Meaning{
	"charge.battery_soc":                             {Name: "Batterie", Unit: "%"},
	"charge.max_range_charge":                        {Name: "Limite de charge", Unit: "%"},
	"charge.charging_state":                          {Name: "Code d'état de charge", Values: map[string]string{"0": "débranchée", "1": "branchée", "2": "en charge", "3": "terminée", "4": "erreur", "8": "au repos", "15": "sans sens propre"}, Note: "voir « État de charge », calculé avec le câble et la programmation"},
	"charge.time_to_complete_charge_min":             {Name: "Temps de charge restant", Unit: "min"},
	"charge.slow_charge_port_status":                 {Name: "Prise de charge AC", Note: "2 vu en permanence trappe fermée ; le sens change selon la G6, ne pas s'y fier"},
	"charge.fast_charge_port_status":                 {Name: "Prise de charge DC", Note: "vu à 0 puis 2 pendant une charge AC : ne pas s'y fier"},
	"digital_vehicle.charge.charge_connector_status": {Name: "Connecteur de charge", Note: "0 vu voiture garée ; à confirmer branchée"},
	"charge.electric_current_limit":                  {Name: "Limite de courant AC", format: amps},
	"charge.fast_charge_add_mileage":                 {Name: "Autonomie ajoutée en charge rapide", Unit: "km"},
	"charge.reserve_charge_start_time":               {Name: "Début de charge programmée", Note: "valable seulement si la programmation est active"},
	"charge.reserve_charge_end_time":                 {Name: "Fin de charge programmée", format: clock},
	"charge.battery_keep_warm_status":                {Name: "Préchauffage batterie", Values: onOff},
	"interval.charge.power":                          {Name: "Puissance de charge", Unit: "kW"},
	"interval.charge.voltage":                        {Name: "Tension de charge", Unit: "V"},
	"interval.charge.electricity":                    {Name: "Courant de charge", Unit: "A"},
	"chargeStatistics.completeTime":                  {Name: "Fin de la dernière charge", format: func(raw string) string { return date(carClock(raw)) }},
	"charge.charge_capacity":                         {Name: "Énergie de la charge en cours", Unit: "kWh", Note: "à confirmer"},
	"charge.charge_gun_status":                       {Name: "Câble de charge", Values: map[string]string{"0": "aucun", "4": "branché"}, Note: "seulement fiable voiture éveillée"},
	"digital_vehicle.drive.p_shift_st":               {Name: "En P depuis", format: date},
	"tpms.tpms_pressure_fr_std":                      {Name: "Pression recommandée avant", Unit: "kPa", Note: "à confirmer"},
	"tpms.tpms_pressure_re_std":                      {Name: "Pression recommandée arrière", Unit: "kPa", Note: "à confirmer"},
	"chargeStatistics.usageElectricity":              {Name: "Énergie de la dernière charge", Unit: "kWh"},
	"chargeStatistics.addedRange":                    {Name: "Autonomie de la dernière charge", Unit: "km"},
	"chargeStatistics.chargeTime":                    {Name: "Durée de la dernière charge", format: duration},

	"odometer.avalible_driving_distance": {Name: "Autonomie", Unit: "km"},
	"odometer.total_mileage":             {Name: "Kilométrage", Unit: "km"},
	"odometer.range_type":                {Name: "Norme d'autonomie", Values: map[string]string{"1": "NEDC", "2": "WLTP", "3": "CLTC", "4": "dynamique"}},

	"interval.drive.speed":      {Name: "Vitesse", Unit: "km/h"},
	"interval.drive.latitude":   {Name: "Latitude", Unit: "°"},
	"interval.drive.longitude":  {Name: "Longitude", Unit: "°"},
	"interval.drive.angle":      {Name: "Cap", Unit: "°"},
	"interval.drive.coordValid": {Name: "Position actuelle", Values: yesNo, Note: "si non, la dernière position valide est gardée"},
	"drive.shift_state":         {Name: "Rapport", Values: map[string]string{"0": "N", "1": "D", "2": "R", "3": "P", "4": "P"}, Note: "3 est aussi vu en roulant très lentement"},
	"ext.vehicleMode":           {Name: "Mode de la voiture", Values: map[string]string{"0": "garée", "1": "en veille", "2": "en conduite"}, Note: "envoyé seulement avec un état complet ; en route, se fier au rapport"},
	"power.car_power_state":     {Name: "Alimentation", Note: "sens des valeurs inconnu"},

	"door.driver_door_lock_st":           {Name: "Verrouillage", Values: map[string]string{"0": "déverrouillée", "1": "verrouillée"}},
	"door.driver_door_ajar_st":           {Name: "Porte conducteur", Values: ajar},
	"door.passenger_door_ajar_st":        {Name: "Porte passager", Values: ajar},
	"door.rear_left_door_ajar_st":        {Name: "Porte arrière gauche", Values: ajar},
	"door.rear_right_door_ajar_st":       {Name: "Porte arrière droite", Values: ajar},
	"door.bonnet_ajar_st":                {Name: "Capot", Values: map[string]string{"0": "fermé", "1": "ouvert"}},
	"door.trunk_ajar_st_new":             {Name: "Coffre", Values: map[string]string{"0": "fermé", "1": "fermé", "3": "ouvert", "4": "ouvert", "5": "ouvert", "7": "ouvert", "8": "ouvert"}},
	"trunkPower.powerSwitch":             {Name: "Prise du coffre", Values: onOff},
	"trunkPower.timeToPowerOffInMin":     {Name: "Arrêt de la prise dans", Unit: "min"},
	"tpms.tpms_pressure_fl":              {Name: "Pneu avant gauche", Unit: "kPa", above: 0, below: 450},
	"tpms.tpms_pressure_fr":              {Name: "Pneu avant droit", Unit: "kPa", above: 0, below: 450},
	"tpms.tpms_pressure_rl":              {Name: "Pneu arrière gauche", Unit: "kPa", above: 0, below: 450},
	"tpms.tpms_pressure_rr":              {Name: "Pneu arrière droit", Unit: "kPa", above: 0, below: 450},
	"hvac.hvac_on":                       {Name: "Climatisation", Values: onOff},
	"hvac.hvac_auto":                     {Name: "Climatisation automatique", Values: yesNo},
	"hvac.hvac_inner_temp_float":         {Name: "Température intérieure", Unit: "°C", above: -60, below: 87.5},
	"hvac.hvac_temp_float":               {Name: "Température demandée", Unit: "°C"},
	"hvac.hvac_wind_speed":               {Name: "Vitesse de ventilation"},
	"hvac.hvac_defrost":                  {Name: "Dégivrage", Values: onOff},
	"hvac.hvac_mirror_heat_mode":         {Name: "Rétroviseurs chauffants", Values: onOff},
	"seat.driver_seat_heat":              {Name: "Siège conducteur chauffant", Values: levels},
	"seat.passenger_seat_heat":           {Name: "Siège passager chauffant", Values: levels},
	"seat.left_rear_seat_heat":           {Name: "Siège arrière gauche chauffant", Values: levels},
	"seat.right_rear_seat_heat":          {Name: "Siège arrière droit chauffant", Values: levels},
	"seat.driver_seat_ventilation":       {Name: "Siège conducteur ventilé", Values: levels},
	"seat.passenger_seat_ventilation":    {Name: "Siège passager ventilé", Values: levels},
	"seat.left_rear_seat_ventilation":    {Name: "Siège arrière gauche ventilé", Values: levels},
	"seat.right_rear_seat_ventilation":   {Name: "Siège arrière droit ventilé", Values: levels},
	"power.power_mode":                   {Name: "Voiture allumée", Values: yesNo},
	"power.car_igon_state":               {Name: "Contact", Values: map[string]string{"0": "coupé", "2": "mis"}, Note: "0 vu sur une voiture garée ; à confirmer"},
	"tail.tail_status":                   {Name: "Hayon", Values: map[string]string{"0": "fermé", "1": "ouvert"}},
	"charge.repeat_type":                 {Name: "Programmation de charge", Values: map[string]string{"0": "désactivée", "2": "active"}, Note: "toute autre valeur que 0 = active"},
	"charge.charge_connector_status":     {Name: "Connecteur de charge (voiture)", Note: "1 à 6 = branché ; 0 et 7 ne prouvent rien"},
	calcPlugged:                          {Name: "Câble branché", Values: map[string]string{"0": "non", "1": "oui", "?": "impossible à savoir"}, Note: "calculé"},
	calcRising:                           {Name: "Batterie en hausse à l'arrêt", Values: yesNo, Note: "calculé avec le cloud"},
	calcCharge:                           {Name: "État de charge", Note: "calculé"},
	"hvac.hvac_silent_mode":              {Name: "Climatisation silencieuse", Values: onOff},
	"hvac.hvac_clean_mode":               {Name: "Nettoyage de la climatisation", Values: onOff},
	"steerWheel.steering_wheel_heat":     {Name: "Volant chauffant", Values: levels},
	"ext.soldier_camera_status":          {Name: "Mode sentinelle", Values: onOff},
	"ext.sentinel_mode_sensitivity":      {Name: "Sensibilité sentinelle", Note: "0 à 3"},
	"ext.sentinel_mode_video_enable":     {Name: "Vidéo sentinelle", Note: "à confirmer"},
	"hvac.hvac_quick_warm_mode":          {Name: "Chauffage rapide", Values: onOff},
	"hvac.hvac_quick_cool_mode":          {Name: "Refroidissement rapide", Values: onOff},
	"door.temp_lock_st":                  {Name: "Verrouillage temporaire", Values: yesNo},
	"window.front_left_window_position":  {Name: "Vitre avant gauche", format: window, Note: windowNote},
	"window.front_right_window_position": {Name: "Vitre avant droite", format: window, Note: windowNote},
	"window.rear_left_window_position":   {Name: "Vitre arrière gauche", format: window, Note: windowNote},
	"window.rear_right_window_position":  {Name: "Vitre arrière droite", format: window, Note: windowNote},
}

// Reading is the last value received for one field.
type Reading struct {
	Path    string    `json:"path"`
	Name    string    `json:"name,omitempty"` // empty: meaning unknown
	Raw     string    `json:"raw"`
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
	return time.UnixMilli(ms).Local().Format("02/01/2006 15:04")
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

func duration(raw string) string {
	ms, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return raw
	}
	min := int(math.Round(ms / 60000))
	return fmt.Sprintf("%d h %02d", min/60, min%60)
}

// amps decodes the position of the app's slider, 1 to 27 for 6 to 32 A.
func amps(raw string) string {
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 || n > 27 {
		return "pas de mesure"
	}
	return strconv.Itoa(n+5) + " A"
}

// clock hides 31:63, which the car sends for "until the charge limit".
func clock(raw string) string {
	if raw == "31:63" {
		return "à la limite de charge"
	}
	return raw
}

func window(raw string) string {
	f, err := strconv.ParseFloat(raw, 64)
	switch {
	case err != nil || f < 0 || f > 100:
		return "pas de mesure"
	case f == 100:
		return "fermée"
	}
	return "ouverte (" + raw + ")"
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
		return ok && v.Source == "flux" && now.Sub(v.At) < awakeFor && len(v.Raw) == 1 && strings.Contains(values, v.Raw)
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
		state = "en charge"
	case code.Raw == "2" || now.Sub(code.At) >= risingFor:
		state = map[string]string{"1": "branchée", "0": "débranchée", "?": "impossible à savoir"}[plugged]
	case code.Raw == "0" && plugged == "1": // seen at 100 %, cable still in
		state = "branchée"
	case code.Raw != "15":
	case r.planned():
		state = "programmée"
	case plugged == "1":
		state = "branchée"
	case plugged == "0":
		state = "débranchée"
	default:
		state = "impossible à savoir"
	}
	r.set("calcul", calcPlugged, plugged, now)
	r.set("calcul", calcCharge, state, now)
}

// keep reports whether to ignore a value from the cloud, which knows less than
// the car and scales the windows differently.
func (r readings) keep(source, path, raw string) bool {
	if source != "cloud" {
		return false
	}
	old, ok := r[path]
	return strings.HasPrefix(path, "window.") ||
		ok && old.Source == "flux" && noReading(path, raw) && !noReading(path, old.Raw)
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
			r.set("calcul", calcRising, "1", now)
		case r[calcRising].Raw == "1" && (newSOC < soc || newKm != km || !r.rising(now)):
			r.set("calcul", calcRising, "0", now)
		}
	}
	// The car itself says that the cable is out or the charge over: so is the rise.
	if source == "flux" && r.rising(now) {
		gun, hasGun := number(root, "instant.charge.charge_gun_status")
		code, hasCode := number(root, "instant.charge.charging_state")
		if hasGun && gun == 0 || hasCode && code != 2 {
			r.set("calcul", calcRising, "0", now)
		}
	}
	r.derive(now)
}

func (r readings) set(source, path, raw string, now time.Time) {
	m := catalogue[path]
	v := Reading{Path: path, Name: m.Name, Raw: raw, Note: m.Note, Source: source, At: now, Changed: now}
	if old, ok := r[path]; ok && old.Raw == raw {
		v.Changed = old.Changed
	}
	switch {
	case m.Name == "":
	case noReading(path, raw):
		v.Text = "pas de mesure"
	case m.Values != nil:
		if v.Text = m.Values[raw]; v.Text == "" {
			v.Text = "valeur inconnue"
		}
	case m.format != nil:
		v.Text = m.format(raw)
	case m.Unit != "":
		v.Text = raw + " " + m.Unit
		if f, err := strconv.ParseFloat(raw, 64); err == nil && m.Unit != "°" {
			v.Text = strconv.FormatFloat(math.Round(f*100)/100, 'f', -1, 64) + " " + m.Unit
		}
	default:
		v.Text = raw
	}
	r[path] = v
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
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool {
		if (out[i].Name == "") != (out[j].Name == "") {
			return out[i].Name != ""
		}
		return out[i].Path < out[j].Path
	})
	return out
}
