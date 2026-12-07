package monitor

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// Process V2, wildcard counter and wildcard instance. There is one counter
// header, one ID vector and a vector of values per instance. Do not assume
// that a counter ID is its position in the vector.
const (
	perfCPU     = 0
	perfThreads = 11
	perfStart   = 13
	perfPID     = 14
)

// walkPerf borrows the instance name from buf. Discard all visits on error.
// The start counter is an opaque identity within this source, not FILETIME.
func walkPerf(buf []byte, visit func(pid uint32, created, cpu uint64, name []byte)) (uint32, error) {
	const (
		dataHeader                   = 48
		counterHeader                = 16
		multipleInstancesAndCounters = 6
	)
	le := binary.LittleEndian
	if len(buf) < dataHeader+counterHeader+8 || int(le.Uint32(buf)) != len(buf) || le.Uint32(buf[4:]) != 1 {
		return 0, errors.New("invalid Process V2 data header")
	}
	b := buf[dataHeader:]
	if status := le.Uint32(b); status != 0 {
		return 0, fmt.Errorf("Process V2 counter status %#x", status)
	}
	if le.Uint32(b[4:]) != multipleInstancesAndCounters || int(le.Uint32(b[8:])) != len(b) {
		return 0, errors.New("unexpected Process V2 counter block")
	}
	b = b[counterHeader:]
	size, count := int(le.Uint32(b)), int(le.Uint32(b[4:]))
	if size > len(b)-8 || (size != 8+4*count && size != (8+4*count+7)&^7) {
		return 0, errors.New("invalid Process V2 counter directory")
	}
	ids := b[8 : 8+4*count]
	const required = 1<<perfCPU | 1<<perfThreads | 1<<perfStart | 1<<perfPID
	var seen uint32
	for i := 0; i < len(ids); i += 4 {
		bit := uint32(1) << le.Uint32(ids[i:])
		if seen&bit&required != 0 {
			return 0, errors.New("duplicate Process V2 counter")
		}
		seen |= bit
	}
	if seen&required != required {
		return 0, errors.New("missing Process V2 counter")
	}
	b = b[size:]
	instances := int(le.Uint32(b[4:]))
	if int(le.Uint32(b)) != len(b) || instances == 0 {
		return 0, errors.New("invalid Process V2 instance block")
	}
	b = b[8:]
	var threads uint32
	for range instances {
		if len(b) < 8 {
			return 0, errors.New("truncated Process V2 instance")
		}
		header := int(le.Uint32(b))
		if header < 8 || header%8 != 0 || header > len(b) {
			return 0, errors.New("invalid Process V2 instance length")
		}
		instance := le.Uint32(b[4:])
		name := b[8:header:header]
		b = b[header:]
		var pid, n uint32
		var start, cpu uint64
		for j := 0; j < len(ids); j += 4 {
			if len(b) < 8 {
				return 0, errors.New("truncated Process V2 counter")
			}
			width, size := int(le.Uint32(b)), int(le.Uint32(b[4:]))
			if size > len(b) || size%8 != 0 || width > size-8 {
				return 0, errors.New("invalid Process V2 counter length")
			}
			id := le.Uint32(ids[j:])
			switch id {
			case perfCPU, perfStart:
				if width != 8 {
					return 0, errors.New("invalid Process V2 time width")
				}
				value := le.Uint64(b[8:])
				if id == perfCPU {
					cpu = value
				} else {
					start = value
				}
			case perfPID, perfThreads:
				if width != 4 {
					return 0, errors.New("invalid Process V2 integer width")
				}
				value := le.Uint32(b[8:])
				if id == perfPID {
					pid = value
				} else {
					n = value
				}
			}
			b = b[size:]
		}
		if pid == 0 || pid == ^uint32(0) { // Idle and aggregate rows.
			continue
		}
		if instance != pid || start == 0 || n > ^uint32(0)-threads {
			return 0, errors.New("inconsistent Process V2 instance")
		}
		threads += n
		visit(pid, start, cpu, perfBaseName(name, pid))
	}
	if len(b) != 0 {
		return 0, errors.New("extra Process V2 instance data")
	}
	return threads, nil
}

// The Process V2 provider emits a UTF-16 basename followed by ":<PID>".
// Ignore bytes after the first NUL, including uninitialized alignment padding.
func perfBaseName(name []byte, pid uint32) []byte {
	le := binary.LittleEndian
	for end := 0; end+2 <= len(name); end += 2 {
		if le.Uint16(name[end:]) != 0 {
			continue
		}
		for pid != 0 {
			end -= 2
			if end < 0 || le.Uint16(name[end:]) != '0'+uint16(pid%10) {
				return nil
			}
			pid /= 10
		}
		end -= 2
		if end <= 0 || le.Uint16(name[end:]) != ':' {
			return nil
		}
		return name[:end:end]
	}
	return nil
}
