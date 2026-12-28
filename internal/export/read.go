// Package export reads the driving data XPENG hands out on request, under the
// EU Data Act, and adds it to VictoriaMetrics.
//
// It is a ZIP of CSV files with one row per second while the car is awake, for
// up to 30 days, without any position. The rows carry the VIN, which is not read.
package export

import (
	"archive/zip"
	"bytes"
	"cmp"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
)

type quantity int

const (
	speed quantity = iota
	odometer
	soc
	current
	voltage
	hottest
	coldest
	chargePower
	accelLong
	accelLat
	steering
	pedal
	brake
	torque
	tyreFL
	tyreFR
	tyreRL
	tyreRR
	quantities
)

// A column of the export. 255, 1023, 1638.3 and the like stand for "not known
// yet" when the car wakes: what is outside the bounds is left out.
type column struct {
	name            string
	param           string
	lowest, highest float32
}

var columns = [quantities]column{
	speed:       {"esp_vehspd", "SPEED", 0, 220},
	odometer:    {"cdcu_totalodometer", "ODOMETER", 1, 1e6},
	soc:         {"ldcu_bms_soc_disp", "SOC", 0.5, 100},
	current:     {"bms_battcurr", "HV_A", -700, 700},
	voltage:     {"bms_battvolt", "HV_V", 300, 1000},
	hottest:     {"bms_batttempmax_gb", "HV_T_MAX", -30, 70},
	coldest:     {"bms_batttempmin_gb", "HV_T_MIN", -30, 70},
	chargePower: {"ldcu_chrgpwr", "CHARGE_POWER", 0.1, 400},
	accelLong:   {"esp_vehlongaccel", "ACCEL_LONG", -2, 2}, // g, braking is negative
	accelLat:    {"esp_vehlateralaccel", "ACCEL_LAT", -2, 2},
	steering:    {"eps_steeringangle", "STEERING", -900, 900},
	pedal:       {"ldcu_accpedalsig", "PEDAL", 0, 100},
	brake:       {"ldcu_brkpedalst", "BRAKE", 0, 1},
	torque:      {"ipur_acttorq", "MOTOR_TORQUE", -1500, 1500},
	tyreFL:      {"ldcu_tpmsprfl", "TYRE_FL", 100, 450}, // kPa
	tyreFR:      {"ldcu_tpmsprfr", "TYRE_FR", 100, 450},
	tyreRL:      {"ldcu_tpmsprrl", "TYRE_RL", 100, 450},
	tyreRR:      {"ldcu_tpmsprrr", "TYRE_RR", 100, 450},
}

const (
	maxZIP  = 200 << 20 // 30 days are about 20 MB, 175 MB once unpacked
	maxCSV  = 1 << 30
	maxRows = 5_000_000 // 58 days without a pause
)

// Data is what was read from the files of an export: one second of the car at
// each index. It is kept by column and in 32 bits, because 30 days are 600,000
// rows and the container may have little memory. NaN is a value that is not known.
type Data struct {
	times  []int64
	values [quantities][]float32
	index  map[int64]int32
	found  [quantities]bool // the columns seen in the files
	// Skipped counts the rows left out because their time is not in seconds.
	Skipped int
}

// ErrNotExport is returned for a file that is not one of XPENG's.
var ErrNotExport = errors.New("this is not an export from XPENG")

// Add reads one file: the ZIP, or one of the CSV files it holds.
func (d *Data) Add(name string, r io.Reader) error { return eachCSV(name, r, d.addCSV) }

func eachCSV(name string, r io.Reader, read func(io.Reader) error) error {
	if !strings.HasSuffix(strings.ToLower(name), ".zip") {
		return read(r)
	}
	b, err := io.ReadAll(io.LimitReader(r, maxZIP+1))
	if err != nil {
		return err
	}
	if len(b) > maxZIP {
		return errors.New("the ZIP is too large")
	}
	archive, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return fmt.Errorf("%w: %w", ErrNotExport, err)
	}
	for _, f := range archive.File {
		if !strings.HasSuffix(strings.ToLower(f.Name), ".csv") || strings.HasPrefix(f.Name, "__MACOSX/") {
			continue
		}
		if f.Flags&1 != 0 {
			return errors.New("the ZIP has a password: unpack it and choose its CSV files")
		}
		c, err := f.Open()
		if err != nil {
			return err
		}
		err = read(c)
		c.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func (d *Data) addCSV(r io.Reader) error {
	limited := &io.LimitedReader{R: r, N: maxCSV}
	rows := csv.NewReader(limited)
	rows.ReuseRecord = true
	head, err := rows.Read()
	if err != nil {
		return fmt.Errorf("%w: %w", ErrNotExport, err)
	}
	clock := -1
	var named []int
	var wanted []struct {
		field int
		q     quantity
	}
	for i, name := range head {
		name = strings.TrimPrefix(name, "\ufeff")
		if name == "timer" {
			clock = i
		}
		if q := slices.IndexFunc(columns[:], func(c column) bool { return c.name == name }); q >= 0 {
			wanted = append(wanted, struct {
				field int
				q     quantity
			}{i, quantity(q)})
			named = append(named, q)
		}
	}
	if clock < 0 {
		return nil // a file of something else than the car's readings
	}
	for _, q := range named {
		d.found[q] = true
	}
	if d.index == nil {
		d.index = map[int64]int32{}
	}
	badTimes, badShape := 0, ""
	for row := 0; ; row++ {
		record, err := rows.Read()
		if err == io.EOF {
			if limited.N <= 0 {
				return errors.New("a CSV file is too large")
			}
			if tooManyBadTimes(badTimes, row) {
				return fmt.Errorf("%w: %d of the %d times in a file are not in seconds, they look like %q", ErrNotExport, badTimes, row, badShape)
			}
			d.Skipped += badTimes
			return nil
		}
		if err != nil {
			return fmt.Errorf("%w: %w", ErrNotExport, err)
		}
		at, ok := seconds(record[clock])
		if !ok {
			if badTimes == 0 {
				badShape = shape(record[clock])
			}
			badTimes++
			continue
		}
		i, ok := d.index[at]
		if !ok {
			if len(d.times) >= maxRows {
				return errors.New("the export has too many rows")
			}
			i = int32(len(d.times))
			d.index[at] = i
			d.times = append(d.times, at)
			for q := range d.values {
				d.values[q] = append(d.values[q], float32(math.NaN()))
			}
		}
		for _, w := range wanted {
			if record[w.field] == "" {
				continue
			}
			v, err := strconv.ParseFloat(record[w.field], 32)
			if err != nil {
				return fmt.Errorf("%w: %s is not a number", ErrNotExport, columns[w.q].name)
			}
			if c := columns[w.q]; float32(v) >= c.lowest && float32(v) <= c.highest {
				d.values[w.q][i] = float32(v)
			}
		}
	}
}

// tooManyBadTimes says when a file is not to be trusted: more than one time in a
// hundred is not in seconds. Fewer are left out, one by one.
func tooManyBadTimes(bad, rows int) bool { return bad*100 > rows }

func seconds(s string) (at int64, ok bool) {
	at, err := strconv.ParseInt(s, 10, 64)
	return at, err == nil && at >= 1e9 && at <= 1e10
}

// Unusable lists the columns that are there without one usable value.
func (d *Data) Unusable() (names []string) {
	for q, found := range d.found {
		// Without a charge, its power is always zero
		if found && quantity(q) != chargePower && !slices.ContainsFunc(d.values[q], known) {
			names = append(names, columns[q].name)
		}
	}
	return names
}

// Missing lists the columns that no file had. Another model of car may name them
// differently.
func (d *Data) Missing() (names []string) {
	for q, found := range d.found {
		if !found {
			names = append(names, columns[q].name)
		}
	}
	return names
}

// sort puts the rows in order of time. Nothing can be added afterwards.
func (d *Data) sort() {
	d.index = nil
	if slices.IsSorted(d.times) {
		return
	}
	order := make([]int32, len(d.times))
	for i := range order {
		order[i] = int32(i)
	}
	slices.SortFunc(order, func(a, b int32) int { return cmp.Compare(d.times[a], d.times[b]) })
	d.times = inOrder(d.times, order)
	for q := range d.values {
		d.values[q] = inOrder(d.values[q], order)
	}
}

func inOrder[T any](list []T, order []int32) []T {
	sorted := make([]T, len(list))
	for i, from := range order {
		sorted[i] = list[from]
	}
	return sorted
}
