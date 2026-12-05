package backend

import (
	"cmp"
	"encoding/json"
	"io"
	"slices"

	monitor "threadsmonitor"
)

// View is a caller-owned, chronological window. Treat Samples and Top as
// read-only. Use Clone before retaining a selection across Refresh calls.
type View struct {
	Session uint64
	Samples []Sample
}

// Percent uses the whole machine as denominator. When Valid is false,
// render a gap or placeholder, even though Value has Go's zero value.
type Percent struct {
	Value float64
	Valid bool
}

type Process struct {
	PID                        uint32
	Created                    uint64 `json:",string"` // opaque token, compare within session and source
	Name                       string
	MissingName, TruncatedName bool
	CPUTimeNS                  int64
	CPU                        Percent
}

// Sample describes one interval ending at UnixMS. The host and ranking
// can recover on different ticks. An available ranking can have zero rows.
type Sample struct {
	Sequence                                               uint64
	UnixMS, ElapsedNS, IntervalNS                          int64
	Source                                                 string
	Host                                                   Percent
	RankingValid                                           bool
	Baseline, Gap, SystemUnavailable, ProcessesUnavailable bool
	Processes, Compared, New, Invalid, Threads, Skipped    uint32
	CaptureUS                                              uint32 // query and reduction wall time, not process CPU
	Top                                                    []Process
	TopTotal, Accounted, Unexplained                       Percent
}

func sample(f monitor.Frame) Sample {
	out := Sample{
		Sequence: f.Sequence, UnixMS: f.UnixMS, ElapsedNS: int64(f.Elapsed), IntervalNS: int64(f.Interval),
		Source:   f.Source.String(),
		Baseline: f.Quality&monitor.Baseline != 0, Gap: f.Quality&monitor.Gap != 0,
		SystemUnavailable:    f.Quality&monitor.SystemUnavailable != 0,
		ProcessesUnavailable: f.Quality&monitor.ProcessesUnavailable != 0,
		Processes:            f.Processes, Compared: f.Compared, New: f.New, Invalid: f.Invalid,
		Threads: f.Threads, Skipped: f.Skipped, CaptureUS: f.CaptureUS,
	}
	pct := func(n uint64) Percent {
		if out.Gap || out.SystemUnavailable || f.Total == 0 || f.Busy > f.Total {
			return Percent{}
		}
		return Percent{100 * float64(n) / float64(f.Total), true}
	}
	// A process-only rebaseline does not invalidate a good system delta.
	out.Host = pct(f.Busy)
	out.RankingValid = !out.Gap && !out.Baseline && !out.ProcessesUnavailable && f.Compared > 0
	out.Top = make([]Process, 0, f.Count)
	if !out.RankingValid {
		return out
	}
	var sum uint64
	for _, p := range f.Top[:f.Count] {
		sum += p.CPU
		out.Top = append(out.Top, Process{
			PID: p.PID, Created: p.Created, Name: p.Image(),
			MissingName:   p.NameFlags&monitor.MissingName != 0,
			TruncatedName: p.NameFlags&monitor.TruncatedName != 0,
			CPUTimeNS:     int64(p.CPU) * 100, CPU: pct(p.CPU),
		})
	}
	out.TopTotal, out.Accounted = pct(sum), pct(f.Accounted)
	if out.Host.Valid {
		out.Unexplained = Percent{out.Host.Value - out.Accounted.Value, true}
	}
	return out
}

// Snapshot reads retained history without making a new OS query.
func (s *Service) Snapshot() View {
	var v View
	s.Refresh(&v)
	return v
}

// Refresh updates a UI-owned view in place. It reads only new frames, removes
// expired ones and replaces the view automatically after a session change.
// Do not read or change v concurrently. The zero View is ready for use.
func (s *Service) Refresh(v *View) {
	if v.Session != s.session {
		*v = View{Session: s.session, Samples: make([]Sample, 0, monitor.HistorySize)}
	}
	last, _ := v.Latest()
	oldest, frames := s.sampler.ReadSince(last.Sequence)
	v.merge(oldest, frames)
}

func (v *View) merge(oldest uint64, frames []monitor.Frame) {
	n := 0
	for n < len(v.Samples) && v.Samples[n].Sequence < oldest {
		n++
	}
	v.Samples = slices.Delete(v.Samples, 0, n)
	for _, f := range frames {
		v.Samples = append(v.Samples, sample(f))
	}
}

// Clone freezes a window for replay, transfer or asynchronous export.
func (v View) Clone() View {
	v.Samples = slices.Clone(v.Samples)
	for i := range v.Samples {
		v.Samples[i].Top = slices.Clone(v.Samples[i].Top)
	}
	return v
}

func (v View) Latest() (Sample, bool) {
	if len(v.Samples) == 0 {
		return Sample{}, false
	}
	return v.Samples[len(v.Samples)-1], true
}

// Find never substitutes another interval when a selection has expired.
func (v View) Find(session, sequence uint64) (Sample, bool) {
	if session == v.Session {
		i, ok := slices.BinarySearchFunc(v.Samples, sequence, func(s Sample, seq uint64) int {
			return cmp.Compare(s.Sequence, seq)
		})
		if ok {
			return v.Samples[i], true
		}
	}
	return Sample{}, false
}

// Highest returns the latest valid occurrence of the maximum host percentage.
func (v View) Highest() (Sample, bool) {
	var best Sample
	for i := range v.Samples {
		s := &v.Samples[i]
		if s.Host.Valid && (!best.Host.Valid || s.Host.Value >= best.Host.Value) {
			best = *s
		}
	}
	return best, best.Host.Valid
}

// Peak groups equal-height samples. Summit is the last one on the plateau.
type Peak struct {
	StartUnixMS int64
	Summit      Sample
}

// Peaks finds strict local maxima with valid neighbors on both sides.
// The ordering is descending CPU, then most recent first.
func (v View) Peaks() []Peak {
	var peaks []Peak
	for i := 0; i < len(v.Samples); {
		a := v.Samples[i]
		if !a.Host.Valid {
			i++
			continue
		}
		j := i + 1
		for j < len(v.Samples) && v.Samples[j].Host == a.Host {
			j++
		}
		if i > 0 && j < len(v.Samples) {
			left, right := v.Samples[i-1].Host, v.Samples[j].Host
			if left.Valid && right.Valid && left.Value < a.Host.Value && right.Value < a.Host.Value {
				peaks = append(peaks, Peak{
					StartUnixMS: v.Samples[i-1].UnixMS,
					Summit:      v.Samples[j-1],
				})
			}
		}
		i = j
	}
	slices.SortFunc(peaks, func(a, b Peak) int {
		if order := cmp.Compare(b.Summit.Host.Value, a.Summit.Host.Value); order != 0 {
			return order
		}
		return cmp.Compare(b.Summit.Sequence, a.Summit.Sequence)
	})
	return peaks
}

// WriteJSON writes only this view, including process names and PIDs, to a
// caller-selected writer. Call only on explicit user request.
func (v View) WriteJSON(w io.Writer) error {
	return json.NewEncoder(w).Encode(struct {
		Version int
		View
	}{1, v})
}
