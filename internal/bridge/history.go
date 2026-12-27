package bridge

import (
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// historyParams are the readings kept over time, with their name in the database.
var historyParams = map[string]string{
	"charge.battery_soc":                 "SOC",
	"odometer.total_mileage":             "ODOMETER",
	"interval.drive.speed":               "SPEED",
	"odometer.avalible_driving_distance": "RANGE",
	"interval.drive.latitude":            "LATITUDE",
	"interval.drive.longitude":           "LONGITUDE",
	"interval.charge.power":              "CHARGE_POWER",
	"charge.charge_capacity":             "CHARGE_ENERGY",      // kWh, current charge
	"chargeStatistics.usageElectricity":  "LAST_CHARGE_ENERGY", // kWh
	"chargeStatistics.completeTime":      "LAST_CHARGE_END",    // Unix time in ms
	"hvac.hvac_inner_temp_float":         "CABIN_TEMP",
	"tpms.tpms_pressure_fl":              "TYRE_FL",
	"tpms.tpms_pressure_fr":              "TYRE_FR",
	"tpms.tpms_pressure_rl":              "TYRE_RL",
	"tpms.tpms_pressure_rr":              "TYRE_RR",
}

// lines gives what was received at that time, in influx line protocol. Values
// held from before are left out: they were already written.
func (r readings) lines(at time.Time) (out []string) {
	for path, param := range historyParams {
		v, ok := r[path]
		if !ok || !v.At.Equal(at) || noReading(path, v.Raw) {
			continue
		}
		raw := v.Raw
		if param == "LAST_CHARGE_END" {
			raw = carClock(raw)
		}
		if f, err := strconv.ParseFloat(raw, 64); err == nil {
			out = append(out, fmt.Sprintf("xpeng_log,param=%s value=%s %d", param, strconv.FormatFloat(f, 'f', -1, 64), at.UnixMilli()))
		}
	}
	return out
}

// historyBacklog is how many lines wait while the database is down: about a
// day of driving.
const historyBacklog = 200_000

// History sends values to VictoriaMetrics with the time they were received.
type History struct {
	url   string
	lines chan string
	retry time.Duration
}

// NewHistory writes to the VictoriaMetrics server at base, for example
// http://192.168.1.10:8428.
func NewHistory(base string) *History {
	h := &History{url: strings.TrimRight(base, "/") + "/write?precision=ms", lines: make(chan string, historyBacklog), retry: 30 * time.Second}
	go h.run()
	return h
}

func (h *History) add(lines []string) {
	for _, l := range lines {
		select {
		case h.lines <- l:
		default: // full: the oldest lines matter more than blocking the bridge
			return
		}
	}
}

func (h *History) run() {
	client := &http.Client{Timeout: 10 * time.Second}
	for first := range h.lines {
		batch := []string{first}
		for len(batch) < 5000 && len(h.lines) > 0 {
			batch = append(batch, <-h.lines)
		}
		for failed := false; ; failed = true {
			err := h.send(client, strings.Join(batch, "\n"))
			if err == nil {
				if failed {
					slog.Info("history: writing again")
				}
				break
			}
			if !failed {
				slog.Warn("history not written, will retry", "error", err)
			}
			time.Sleep(h.retry)
		}
	}
}

func (h *History) send(client *http.Client, body string) error {
	resp, err := client.Post(h.url, "text/plain", strings.NewReader(body))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("the database answered %s", resp.Status)
	}
	return nil
}
