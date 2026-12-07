package main

import (
	"flag"
	"fmt"
	"golang.org/x/sys/windows"
	"log"
	"os"
)

var previousPID = flag.Uint("wait-for-update", 0, "internal update handoff")

// An auto-reset event doubles as a session-local single-instance lock. A
// second launch can signal even while the first is still starting up.
type desktopLaunch struct {
	event      windows.Handle
	background bool
}

func claimLaunch(background bool, port uint) (*desktopLaunch, error) {
	if *previousPID != 0 {
		if err := waitForUpdate(uint32(*previousPID)); err != nil {
			return nil, err
		}
	}
	// An explicit preview port is a separate development session.
	name := fmt.Sprintf("Local\\Mimo.Dashboard.%d", port)
	return claimEvent(name, background)
}

func claimEvent(name string, background bool) (*desktopLaunch, error) {
	h, err := windows.CreateEvent(nil, 0, 0, wide(name))
	if err == windows.ERROR_ALREADY_EXISTS {
		defer windows.CloseHandle(h)
		if background {
			return nil, nil
		}
		return nil, windows.SetEvent(h)
	}
	if err != nil {
		return nil, err
	}
	return &desktopLaunch{event: h, background: background}, nil
}

func (l *desktopLaunch) close() { windows.CloseHandle(l.event) }

func (l *desktopLaunch) listen(open func()) func() {
	done, exited := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(exited)
		for {
			if _, err := windows.WaitForSingleObject(l.event, windows.INFINITE); err != nil {
				log.Print(err)
				return
			}
			select {
			case <-done:
				return
			default:
				open()
			}
		}
	}()
	return func() { close(done); windows.SetEvent(l.event); <-exited }
}

func migrateStartup() {
	if exe, err := os.Executable(); err == nil {
		if _, err := startup(exe, nil); err != nil {
			log.Print(err)
		}
	}
}
