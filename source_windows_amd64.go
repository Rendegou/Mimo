package monitor

import (
	"errors"
	"fmt"
	"os"
)

// A creation stamp is meaningful only within one source. A source change
// starts a new baseline even if an old PID still exists.
type Source uint8

const (
	SourceNT Source = iota
	SourcePerf
	SourcePCW
)

func (id Source) String() string {
	switch id {
	case SourcePerf:
		return "perflib-v2"
	case SourcePCW:
		return "pcw-v2"
	default:
		return "nt5"
	}
}

type processSource struct {
	native     nativeSource
	perf       perfSource
	pcw        pcwSource
	kind       Source
	queryTicks uint64
}

func (p *processSource) close() {
	p.perf.close()
	p.pcw.close()
	p.kind = SourceNT
}
func (p *processSource) read(visit func(uint32, uint64, uint64, []byte)) (uint32, error) {
	start := performanceTick()
	var buf []byte
	var err error
	switch p.kind {
	case SourcePCW:
		buf, err = p.pcw.capture()
	case SourcePerf:
		buf, err = p.perf.capture()
	default:
		buf, err = p.native.capture()
	}
	p.queryTicks = performanceTick() - start
	if err != nil {
		return 0, err
	}
	switch p.kind {
	case SourcePCW:
		return walkPCW(buf, visit)
	case SourcePerf:
		return walkPerf(buf, visit)
	default:
		return walkProcesses(buf, visit)
	}
}
func sourceRows(p *processSource) (map[uint32]baseline, error) {
	rows := make(map[uint32]baseline, 512)
	var invalid bool
	_, err := p.read(func(pid uint32, start, cpu uint64, name []byte) {
		if _, ok := rows[pid]; ok || start == 0 && p.kind != SourceNT {
			invalid = true
		}
		rows[pid] = baseline{start, cpu}
	})
	if err != nil {
		return nil, err
	}
	if invalid || len(rows) == 0 {
		return nil, errors.New("invalid process identity set")
	}
	return rows, nil
}
func validateRows(before, candidate, after map[uint32]baseline) error {
	if _, ok := candidate[uint32(os.Getpid())]; !ok {
		return errors.New("missing sampler PID")
	}
	for pid, a := range before {
		b, ok := after[pid]
		if !ok || a.created != b.created {
			continue
		}
		c, ok := candidate[pid]
		if !ok {
			return errors.New("missing stable PID")
		}
		if c.cpu < a.cpu || c.cpu > b.cpu {
			return errors.New("CPU outside surrounding NT readings")
		}
	}
	return nil
}
func (p *processSource) validate() error {
	var nt processSource
	before, err := sourceRows(&nt)
	if err != nil {
		return err
	}
	sample, err := sourceRows(p)
	if err != nil {
		return err
	}
	after, err := sourceRows(&nt)
	if err != nil {
		return err
	}
	return validateRows(before, sample, after)
}

// selectBest probes only at startup. NT remains the safe full-snapshot path.
func (p *processSource) selectBest() error {
	var warnings []error
	for _, k := range []Source{SourcePCW, SourcePerf} {
		if k == SourcePCW && !pcwSupported() {
			continue
		}
		p.kind = k
		var err error
		if k == SourcePCW {
			err = p.pcw.open()
		} else {
			err = p.perf.open()
		}
		if err == nil {
			err = p.validate()
		}
		if err == nil {
			break
		}
		warnings = append(warnings, fmt.Errorf("%s skipped: %w", k, err))
		p.close()
	}
	return errors.Join(warnings...)
}
