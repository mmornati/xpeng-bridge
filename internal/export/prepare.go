package export

import (
	"math"
	"slices"
	"sort"
)

const (
	minute = 60
	asleep = 10 * minute // a longer silence ends a stretch
)

// A stretch is a time the car was awake: the indexes from:to.
type stretch struct{ from, to int }

type point struct {
	at    int64
	value float32
}

type series struct {
	metric, param string
	points        []point
}

func known(v float32) bool { return v == v }

func (d *Data) stretches() (list []stretch) {
	last := int64(math.MinInt64 / 2)
	for i, at := range d.times {
		if !known(d.values[odometer][i]) {
			continue
		}
		if at-last > asleep {
			list = append(list, stretch{from: i})
		}
		list[len(list)-1].to = i + 1
		last = at
	}
	return list
}

func round(v float64, digits int) float32 {
	p := math.Pow10(digits)
	return float32(math.Round(v*p) / p)
}

// refineSOC works out the state of charge between two whole percents. XPENG
// rounds it to one percent, about 0.9 kWh: too coarse for a short drive.
//
// When 54 becomes 53 the battery is at 53.5; until 53 becomes 52, at 52.5, it
// goes down like the charge that leaves it. Never beyond half a percent of what
// is shown. Before the first change and after the last, the usual rate holds.
func (d *Data) refineSOC(awake []stretch) {
	type mark struct {
		i     int
		level float64
	}
	type part struct {
		rows  []int     // those with a state of charge
		drawn []float64 // ampere-seconds that left the battery so far
		marks []mark    // the changes
	}
	var parts []part
	var rates []float64 // ampere-seconds per percent
	for _, s := range awake {
		var p part
		total := 0.0
		for i := s.from; i < s.to; i++ {
			if !known(d.values[soc][i]) {
				continue
			}
			if n := len(p.rows); n > 0 {
				before := p.rows[n-1]
				if gap := d.times[i] - d.times[before]; gap <= 30 {
					amps := d.values[current][i]
					if !known(amps) {
						amps = d.values[current][before]
					}
					if known(amps) {
						total += float64(amps) * float64(gap)
					}
				}
				a, b := float64(d.values[soc][before]), float64(d.values[soc][i])
				if math.Abs(a-b) == 1 {
					p.marks = append(p.marks, mark{n, (a + b) / 2})
				}
			}
			p.rows = append(p.rows, i)
			p.drawn = append(p.drawn, total)
		}
		for k := 1; k < len(p.marks); k++ {
			a, b := p.marks[k-1], p.marks[k]
			if used := p.drawn[b.i] - p.drawn[a.i]; math.Abs(a.level-b.level) == 1 && used*(a.level-b.level) > 0 {
				rates = append(rates, used/(a.level-b.level))
			}
		}
		parts = append(parts, p)
	}
	if len(rates) == 0 {
		return
	}
	slices.Sort(rates)
	rate := rates[len(rates)/2]
	level := math.NaN() // where the last stretch ended: the battery holds its charge parked
	for _, p := range parts {
		next := 0
		for i, r := range p.rows {
			for next < len(p.marks) && p.marks[next].i <= i {
				next++
			}
			shown, drawn := float64(d.values[soc][r]), p.drawn[i]
			var v float64
			switch {
			case next > 0 && next < len(p.marks) && p.marks[next-1].level == p.marks[next].level:
				// It went up, then down again, or the reverse: what the rate gets wrong is spread
				a, b := p.marks[next-1], p.marks[next]
				off := (p.drawn[b.i] - p.drawn[a.i]) / rate
				v = a.level - (drawn-p.drawn[a.i])/rate + off*float64(i-a.i)/float64(b.i-a.i)
			case next > 0 && next < len(p.marks) && p.drawn[p.marks[next].i] != p.drawn[p.marks[next-1].i]:
				a, b := p.marks[next-1], p.marks[next]
				share := (drawn - p.drawn[a.i]) / (p.drawn[b.i] - p.drawn[a.i])
				v = a.level + min(1, max(0, share))*(b.level-a.level)
			case next > 0:
				a := p.marks[next-1]
				v = a.level - (drawn-p.drawn[a.i])/rate
			case len(p.marks) > 0:
				b := p.marks[0]
				v = b.level - (drawn-p.drawn[b.i])/rate
			case math.IsNaN(level):
				v = shown - drawn/rate
			default:
				v = level - drawn/rate
			}
			fine := round(min(100, shown+0.5, max(shown-0.5, v)), 2)
			d.values[soc][r] = fine
			if i == len(p.rows)-1 {
				level = float64(fine)
			}
		}
	}
}

// changes gives the points worth writing: each change, and one a minute when
// nothing does.
func (d *Data) changes(q quantity, awake []stretch, skip map[int64]bool) (list []point) {
	for _, s := range awake {
		for i := s.from; i < s.to; i++ {
			at, v := d.times[i], d.values[q][i]
			if !known(v) || skip[endOfMinute(at)] {
				continue
			}
			if n := len(list); n == 0 || v != list[n-1].value || at-list[n-1].at >= minute {
				list = append(list, point{at, v})
			}
		}
	}
	return list
}

func endOfMinute(at int64) int64 { return (at + minute - 1) / minute * minute }

// logged is what the database already has, as the ends of the minutes with
// something in them.
type logged struct {
	dongle         []int64 // sorted
	driving, tyres map[int64]bool
}

const (
	carMetric   = "wican_log_value"
	cloudMetric = "xpeng_log_value"
)

// prepare hands over the series to write, one at a time, and gives how many
// stretches are new and known.
//
// The readings of a stretch go where a WiCAN dongle in the car writes them, under
// its names: it has the same quantities at the same pace, and both make one
// history. A stretch in which the dongle or an earlier export has something is
// left out. The way the car is driven only exists in the export, so it is taken
// for every drive; a minute that has it already is skipped, and the same for the
// tyres.
func (d *Data) prepare(l logged, write func(series) error) (added, kept int, err error) {
	d.sort()
	awake := d.stretches()
	d.refineSOC(awake)
	var taken []stretch
	for _, s := range awake {
		start, end := d.times[s.from]-5*minute, d.times[s.to-1]+5*minute
		i := sort.Search(len(l.dongle), func(i int) bool { return l.dongle[i] >= start })
		if i == len(l.dongle) || l.dongle[i] > end {
			taken = append(taken, s)
		}
	}
	for q := range quantities {
		s := series{metric: carMetric, param: columns[q].param}
		switch {
		case q >= tyreFL:
			s.metric, s.points = cloudMetric, d.changes(q, awake, l.tyres)
		case q >= accelLong:
			s.metric = cloudMetric
			for i, at := range d.times {
				if v := d.values[q][i]; known(v) && d.values[speed][i] > 0 && !l.driving[endOfMinute(at)] {
					s.points = append(s.points, point{at, round(float64(v), 3)})
				}
			}
		default:
			if q == chargePower {
				s.metric = cloudMetric
			}
			s.points = d.changes(q, taken, nil)
		}
		if q != speed { // which says when the car moves
			d.values[q] = nil
		}
		if len(s.points) == 0 {
			continue
		}
		if err := write(s); err != nil {
			return 0, 0, err
		}
	}
	return len(taken), len(awake) - len(taken), nil
}
