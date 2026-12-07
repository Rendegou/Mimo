// Command mimo-cli runs the headless sampler. Only explicit measurement
// runs write aggregate diagnostics. Process names stay in the in-memory ring.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"runtime"
	"time"

	monitor "github.com/Rendegou/Mimo"
)

func main() {
	// One sampler and a cancellation path. Leave explicit runtime settings
	// intact and never change the scheduler of library callers.
	if os.Getenv("GOMAXPROCS") == "" && runtime.GOMAXPROCS(0) > 2 {
		runtime.GOMAXPROCS(2)
	}
	duration := flag.Duration("duration", 0, "collection duration (e.g. 30m), zero until Ctrl+C")
	measure := flag.String("measure", "", "new directory for aggregate measurements")
	verify := flag.String("verify", "", "path to verifycoverage.exe for independent PID checks during measurement")
	show := flag.Bool("show", false, "print the busiest retained interval and its top processes on exit")
	flag.Parse()
	if err := run(*duration, *measure, *verify, *show); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(duration time.Duration, dir, verify string, show bool) (result error) {
	if duration < 0 || dir == "" && verify != "" {
		return errors.New("use a nonnegative duration and supply -measure when using -verify")
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	var s monitor.Sampler
	var meter *measurement
	if dir != "" {
		var err error
		meter, err = startMeasurement(dir, verify)
		if err != nil {
			return err
		}
		defer func() { result = errors.Join(result, meter.close()) }()
	}
	var lastErr error
	var completed bool
	err := s.Run(ctx, func(f monitor.Frame, problem error) {
		if problem != nil {
			fmt.Fprintf(os.Stderr, "sample %d: %v\n", f.Sequence, problem)
		}
		if meter != nil {
			if lastErr = meter.record(&s, f); lastErr != nil {
				cancel()
				return
			}
		}
		if duration > 0 && f.Elapsed >= duration {
			completed = true
			cancel()
		}
	})
	if !errors.Is(err, context.Canceled) {
		return err
	}
	if lastErr != nil {
		return lastErr
	}
	if duration > 0 && !completed {
		return fmt.Errorf("interrupted before %s", duration)
	}
	if show {
		showPeak(s.Snapshot(0))
	}
	return nil
}

func showPeak(frames []monitor.Frame) {
	var peak monitor.Frame
	for _, f := range frames {
		if f.Quality != 0 || f.Total == 0 {
			continue
		}
		if peak.Total == 0 || float64(f.Busy)/float64(f.Total) >= float64(peak.Busy)/float64(peak.Total) {
			peak = f
		}
	}
	if peak.Total == 0 {
		fmt.Println("No complete intervals")
		return
	}
	fmt.Printf("%s CPU %.2f%%, %d/%d comparable processes\n", time.UnixMilli(peak.UnixMS).Format(time.RFC3339Nano), 100*float64(peak.Busy)/float64(peak.Total), peak.Compared, peak.Processes)
	for _, p := range peak.Top[:peak.Count] {
		fmt.Printf("%8d %6.2f%% %q\n", p.PID, 100*float64(p.CPU)/float64(peak.Total), p.Image())
	}
}
