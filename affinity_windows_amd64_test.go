package monitor

import (
	"encoding/binary"
	"runtime"
	"testing"
	"unsafe"
)

func TestPerformanceMask(t *testing.T) {
	record := func(index, class, flags byte) []byte {
		buf := make([]byte, 32)
		binary.LittleEndian.PutUint32(buf, uint32(len(buf)))
		buf[14], buf[18], buf[19] = index, class, flags
		return buf
	}
	var sets []byte
	for _, entry := range [][]byte{
		record(1, 1, 0), record(4, 2, 0), record(6, 2, 2),
		record(7, 0, 0), record(63, 2, 6),
	} {
		sets = append(sets, entry...)
	}
	multi := append([]byte(nil), sets...)
	multi[12] = 1
	for _, tc := range []struct {
		name          string
		data          []byte
		allowed, want uintptr
		bad           bool
	}{
		{"heterogeneous", sets, ^uintptr(0), 1<<4 | 1<<63, false},
		{"restricted", sets, 1<<4 | 1<<7, 1 << 4, false},
		{"no eligible cores", sets, 1<<1 | 1<<6, 0, false},
		{"homogeneous", record(1, 1, 0), ^uintptr(0), 0, false},
		{"multiple groups", multi, ^uintptr(0), 0, false},
		{"truncated", sets[:len(sets)-1], ^uintptr(0), 0, true},
		{"bad index", record(64, 1, 0), ^uintptr(0), 0, true},
		{"zero size", make([]byte, 8), ^uintptr(0), 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mask, err := performanceMask(tc.data, tc.allowed)
			if mask != tc.want || (err != nil) != tc.bad {
				t.Fatalf("mask=%#x, err=%v, want %#x, bad=%v", mask, err, tc.want, tc.bad)
			}
		})
	}
}

func TestPerformanceAffinityRestored(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	current := func() groupAffinity {
		var group groupAffinity
		ok, _, err := getThreadAffinity.Call(affinityThread, uintptr(unsafe.Pointer(&group)))
		if ok == 0 {
			t.Fatal(err)
		}
		return group
	}
	before := current()
	mask, restore, err := preferPerformanceCores()
	during := current()
	restore()
	after := current()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("before=%#x selected=%#x during=%#x after=%#x", before.mask, mask, during.mask, after.mask)
	if before.mask != after.mask || before.group != after.group {
		t.Fatalf("thread affinity not restored: before=%v after=%v", before, after)
	}
	if during.mask&^before.mask != 0 || mask != 0 && during.mask != mask {
		t.Fatalf("unexpected selected affinity: before=%v during=%v", before, during)
	}
}
