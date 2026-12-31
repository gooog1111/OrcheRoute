package linuxqualify

import (
	"slices"
	"testing"
	"time"
)

func TestWorkerCalibrationChoosesSmallestFastSetting(t *testing.T) {
	if got := calibrationCandidates(6, 16); !slices.Equal(got, []int{1, 2, 4, 6}) {
		t.Fatalf("candidates: %v", got)
	}
	samples := []CalibrationSample{
		{Workers: 1, Rate: 6, Passed: true}, {Workers: 2, Rate: 18.5, Passed: true},
		{Workers: 4, Rate: 20, Passed: true}, {Workers: 6, Rate: 40, Passed: false},
	}
	if got := recommendWorkers(samples); got != 2 {
		t.Fatalf("recommended %d, want 2", got)
	}
	if got := recommendWorkers(samples[3:]); got != 0 {
		t.Fatalf("failed measurement recommended %d", got)
	}
	if got := responseP95([]time.Duration{1, 3, 5}); got != 5 {
		t.Fatalf("small sample hides the worst latency: %v", got)
	}
	if cfg := ConfigForWorkers(2, 3); cfg.URLWorkers != 3 || cfg.TCPWorkers != 3 || cfg.SpeedWorkers != 3 {
		t.Fatalf("manual limit not applied: %+v", cfg)
	}
}
