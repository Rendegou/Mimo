package monitor

import (
	"encoding/binary"
	"math"
	"os"
	"testing"
	"unsafe"
)

func TestNativeCaptureMatchesCurrentProcess(t *testing.T) {
	created, before, err := selfTimes()
	if err != nil {
		t.Fatal(err)
	}
	// Start with a deliberately short buffer to exercise the NT retry path.
	s := nativeSource{buf: make([]byte, processHeaderSize)}
	snapshot, err := s.capture()
	if err != nil {
		t.Fatal(err)
	}
	_, after, err := selfTimes()
	if err != nil {
		t.Fatal(err)
	}
	found := 0
	threads, err := walkProcesses(snapshot, func(pid uint32, birth, cpu uint64, name []byte) {
		if pid == 0 {
			t.Error("Idle leaked into the process candidates")
		}
		if pid != uint32(os.Getpid()) {
			return
		}
		found++
		if birth != created || cpu < before || cpu > after {
			t.Errorf("unexpected identity or CPU time: start=%d want=%d cpu=%d bounds=[%d,%d]", birth, created, cpu, before, after)
		}
		if len(name) == 0 || len(name)%2 != 0 {
			t.Errorf("invalid own image name length %d", len(name))
		}
	})
	if err != nil || found != 1 || threads == 0 {
		t.Fatalf("found self %d times, threads=%d, err=%v", found, threads, err)
	}
	idle, kernel, user, err := systemTimes()
	if err != nil || kernel < idle || kernel+user == 0 {
		t.Fatalf("system times idle=%d kernel=%d user=%d err=%v", idle, kernel, user, err)
	}
}

func ntTestRecord() []byte {
	b := make([]byte, processHeaderSize+threadInfoSize+8)
	binary.LittleEndian.PutUint32(b[4:], 1)
	binary.LittleEndian.PutUint64(b[32:], 15)
	binary.LittleEndian.PutUint64(b[40:], 16)
	binary.LittleEndian.PutUint64(b[48:], 17)
	binary.LittleEndian.PutUint64(b[80:], 42)
	binary.LittleEndian.PutUint16(b[56:], 2)
	binary.LittleEndian.PutUint16(b[58:], 4)
	name := b[processHeaderSize+threadInfoSize:]
	name[0] = 'X'
	binary.LittleEndian.PutUint64(b[64:], uint64(uintptr(unsafe.Pointer(&name[0]))))
	return b
}

func TestNativeWalkProcessesLastRecordAndIdle(t *testing.T) {
	const idleSize = processHeaderSize + 2*threadInfoSize
	b := make([]byte, idleSize+processHeaderSize+threadInfoSize+8)
	binary.LittleEndian.PutUint32(b, idleSize)
	binary.LittleEndian.PutUint32(b[4:], 2)
	copy(b[idleSize:], ntTestRecord())
	binary.LittleEndian.PutUint64(b[idleSize+64:], uint64(uintptr(unsafe.Pointer(&b[len(b)-8]))))
	calls := 0
	threads, err := walkProcesses(b, func(pid uint32, created, cpu uint64, name []byte) {
		calls++
		if pid != 42 || created != 15 || cpu != 33 || len(name) != 2 || name[0] != 'X' || cap(name) != len(name) {
			t.Errorf("unexpected process pid=%d created=%d cpu=%d name=%v", pid, created, cpu, name)
		}
	})
	if err != nil || threads != 3 || calls != 1 {
		t.Fatalf("threads=%d calls=%d err=%v", threads, calls, err)
	}
}

func TestNativeWalkRejectsInvalidStructures(t *testing.T) {
	for _, tc := range []struct {
		name  string
		alter func([]byte) []byte
	}{
		{"empty", func(b []byte) []byte { return b[:0] }},
		{"short", func(b []byte) []byte { return b[:processHeaderSize-1] }},
		{"short thread array", func(b []byte) []byte { return b[:processHeaderSize+1] }},
		{"thread overflow", func(b []byte) []byte { binary.LittleEndian.PutUint32(b[4:], math.MaxUint32); return b }},
		{"no terminal record", func(b []byte) []byte { binary.LittleEndian.PutUint32(b, uint32(len(b))); return b }},
		{"outside record", func(b []byte) []byte { binary.LittleEndian.PutUint32(b, math.MaxUint32); return b }},
		{"misaligned", func(b []byte) []byte { binary.LittleEndian.PutUint32(b, 337); return append(b, b...) }},
		{"overlapping header", func(b []byte) []byte { binary.LittleEndian.PutUint32(b, 8); return b }},
		{"negative time", func(b []byte) []byte { binary.LittleEndian.PutUint64(b[40:], math.MaxUint64); return b }},
		{"invalid PID", func(b []byte) []byte { binary.LittleEndian.PutUint64(b[80:], math.MaxUint64); return b }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := walkProcesses(tc.alter(ntTestRecord()), func(uint32, uint64, uint64, []byte) {
				t.Fatal("malformed first record was published")
			})
			if err == nil {
				t.Fatal("invalid snapshot accepted")
			}
		})
	}
}

func TestNativeWalkBadNameRetainsTimes(t *testing.T) {
	for _, alter := range []func([]byte){
		func(b []byte) { binary.LittleEndian.PutUint64(b[64:], math.MaxUint64) },
		func(b []byte) { binary.LittleEndian.PutUint64(b[64:], 0) },
		func(b []byte) { binary.LittleEndian.PutUint64(b[64:], uint64(uintptr(unsafe.Pointer(&b[0])))) },
		func(b []byte) { binary.LittleEndian.PutUint64(b[64:], uint64(uintptr(unsafe.Pointer(&b[len(b)-1])))) },
		func(b []byte) { binary.LittleEndian.PutUint16(b[56:], 1) },
		func(b []byte) { binary.LittleEndian.PutUint16(b[56:], 6) },
	} {
		b := ntTestRecord()
		alter(b)
		count := 0
		_, err := walkProcesses(b, func(pid uint32, created, cpu uint64, name []byte) {
			count++
			if pid != 42 || created != 15 || cpu != 33 || name != nil {
				t.Fatalf("bad name should be omitted, got %d %d %d %v", pid, created, cpu, name)
			}
		})
		if err != nil || count != 1 {
			t.Fatalf("visits=%d err=%v", count, err)
		}
	}
}
