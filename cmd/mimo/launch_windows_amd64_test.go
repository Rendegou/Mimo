package main

import (
	"fmt"
	"os"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func TestLaunchReusesResidentInstance(t *testing.T) {
	name := fmt.Sprintf("Local\\Mimo.Test.%d", os.Getpid())
	first, err := claimEvent(name, true)
	if err != nil || first == nil || !first.background {
		t.Fatal(first, err)
	}
	defer first.close()
	for _, silent := range []bool{true, false} {
		second, err := claimEvent(name, silent)
		if err != nil || second != nil {
			t.Fatal(second, err)
		}
		if silent {
			if state, err := windows.WaitForSingleObject(first.event, 0); err != nil || state != uint32(windows.WAIT_TIMEOUT) {
				t.Fatal(state, err)
			}
		}
	}
	// A manual launch before the UI is ready must not lose its activation.
	opened := make(chan bool, 1)
	stop := first.listen(func() { opened <- true })
	defer stop()
	select {
	case <-opened:
	case <-time.After(2 * time.Second):
		t.Fatal("activation lost")
	}
}
