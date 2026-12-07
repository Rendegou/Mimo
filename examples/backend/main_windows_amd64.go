// Command backend exercises the desktop application's data flow without a UI.
package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/Rendegou/Mimo/backend"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	svc, err := backend.Start(ctx)
	if err != nil {
		return err
	}
	defer svc.Close() // application lifetime

	changes, stop := svc.Watch()
	defer stop() // visible-window lifetime
	live := svc.Snapshot()
	status := svc.Status()
	fmt.Printf("session=%d source=%s initial=%d\n", live.Session, status.Source, len(live.Samples))
	if status.StartupWarning != "" {
		fmt.Fprintln(os.Stderr, status.StartupWarning)
	}

	// The example loop owns live. A desktop app would marshal the refresh
	// and redraw together onto the main thread.
	for len(live.Samples) < 3 {
		if _, ok := <-changes; !ok {
			return fmt.Errorf("collection ended early: %+v", svc.Status())
		}
		svc.Refresh(&live)
		current, ok := live.Latest()
		if !ok || !current.Host.Valid {
			fmt.Println("CPU unavailable")
			continue
		}
		fmt.Printf("#%d host=%.2f%% comparable=%d/%d ranking=%t rows=%d\n",
			current.Sequence, current.Host.Value, current.Compared, current.Processes, current.RankingValid, len(current.Top))
	}

	frozen := live.Clone()
	stop() // closing the panel does not stop sampling
	highest, ok := frozen.Highest()
	if !ok {
		return fmt.Errorf("no valid system interval")
	}
	selected, ok := frozen.Find(frozen.Session, highest.Sequence)
	if !ok {
		return fmt.Errorf("selection lost")
	}
	fmt.Printf("selected=%s peak=%.2f%% localPeaks=%d runningAfterHide=%t\n",
		time.UnixMilli(selected.UnixMS).Local().Format("15:04:05"), selected.Host.Value, len(frozen.Peaks()), svc.Status().Running)
	return nil
}
