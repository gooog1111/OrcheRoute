//go:build linux

package linuxqualify

import (
	"context"
	"os"
	"testing"
	"time"
)

func TestCalibrationUsesLocalMihomo(t *testing.T) {
	binary := os.Getenv("ORCHEROUTE_TEST_MIHOMO")
	if binary == "" {
		t.Skip("set ORCHEROUTE_TEST_MIHOMO to an existing Mihomo binary")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	var samples []CalibrationSample
	recommended, err := Calibrate(ctx, binary, 2, func(context.Context) error { return nil }, func(sample CalibrationSample) {
		samples = append(samples, sample)
		t.Logf("%+v", sample)
	})
	if err != nil || len(samples) != 2 || recommended < 1 || recommended > 2 {
		t.Fatalf("unexpected calibration: recommendation=%d samples=%+v error=%v", recommended, samples, err)
	}
}
