package main

import (
	"bytes"
	"testing"
)

func TestStablePIDIntersection(t *testing.T) {
	before := []snapshot{
		{start: 100, end: 102, pids: pidSet{2: true, 3: true, 4: true}},
		{start: 200, end: 202, pids: pidSet{1: true}},
	}
	after := snapshot{start: 203, end: 204, pids: pidSet{2: true, 4: true, 5: true}}
	var b bytes.Buffer
	if err := report(&b, "7 201 2,3,5,6", before, after); err != nil {
		t.Fatal(err)
	}
	// Only 2 and 4 were alive on both sides. Sample missed 4, and 6 was seen by neither.
	if got := b.String(); got != "7,201,ok,99,2,3,3,4,2,1,1,3,1\n" {
		t.Fatalf("audit: %s", got)
	}
}

func TestCoverageRejectsInvalidInput(t *testing.T) {
	for _, s := range []string{"bad", "1 xyz 42", "2 10 1,", "3 0 42", "4 32 1,4294967296"} {
		var b bytes.Buffer
		if err := report(&b, s, nil, snapshot{}); err == nil {
			t.Errorf("accepted %q", s)
		}
	}
}
