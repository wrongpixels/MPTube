package previewhost

import (
	"strings"
	"testing"
)

func TestPerColumn(t *testing.T) {
	// A 2 h 20 min video in 300 columns is 55 986 samples each at 2 kHz.
	if got := PerColumn(8398); got != 55986 {
		t.Fatalf("8398 s → %d", got)
	}
	if got := PerColumn(0); got != 1 {
		t.Fatalf("0 s → %d", got)
	}
	if got := PerColumn(1); got != 6 {
		t.Fatalf("1 s → %d", got)
	}
}

func TestWaveArgsAskForARealRate(t *testing.T) {
	args := strings.Join(WaveArgs("https://example.invalid/a"), " ")
	// 10 Hz is the shape that drew a flat line, because audio has nothing under 5 Hz.
	if !strings.Contains(args, "-ar 2000") {
		t.Fatalf("args: %s", args)
	}
	if !strings.Contains(args, "-f f32le pipe:1") {
		t.Fatalf("args: %s", args)
	}
}
