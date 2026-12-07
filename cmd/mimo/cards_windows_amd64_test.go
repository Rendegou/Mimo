package main

import (
	"testing"
	monitor "threadsmonitor"
	"threadsmonitor/backend"
)

func TestDeckReadingsAndGaps(t *testing.T) {
	if cards := makeCards(nil); len(cards) != 6 || cards[0].primary != "—" {
		t.Fatal("missing startup placeholders")
	}
	read, write, zero := 2048.0, 1024.0, 0.0
	frames := []backend.ResourceFrame{
		{Resources: &monitor.ResourceSample{ReadBPS: &read, WriteBPS: &write}},
		{},
		{Sample: backend.Sample{Host: backend.Percent{Value: 21.5, Valid: true}},
			Resources: &monitor.ResourceSample{ReadBPS: &zero, WriteBPS: &write, GPUPercent: &zero}},
	}
	cards := makeCards(frames)
	if cards[0].primary != "21.5%" || cards[3].primary != "0.0%" || cards[2].primary != "—" {
		t.Fatal("invalid or missing readings")
	}
	if cards[4].details[1][1] != "2.0 KiB/s" || cards[4].values[1] != -1 || cards[4].values[2] != 1024 {
		t.Fatal("disk peak or sampling gap lost")
	}
}
