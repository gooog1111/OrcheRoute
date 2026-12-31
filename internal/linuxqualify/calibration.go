package linuxqualify

import (
	"slices"
	"time"
)

type CalibrationSample struct {
	Workers int     `json:"workers"`
	Rate    float64 `json:"probes_per_second"`
	P95MS   float64 `json:"response_p95_ms"`
	Passed  bool    `json:"passed"`
}

func calibrationCandidates(cpus, limit int) []int {
	maximum := min(max(1, cpus), max(1, limit))
	result := []int{1}
	for workers := 2; workers < maximum; workers *= 2 {
		result = append(result, workers)
	}
	if maximum > 1 {
		result = append(result, maximum)
	}
	return result
}

// Keep the lowest setting within 10% of the fastest stable result.
func recommendWorkers(samples []CalibrationSample) int {
	var best float64
	for _, sample := range samples {
		if sample.Passed {
			best = max(best, sample.Rate)
		}
	}
	if best <= 0 {
		return 0
	}
	for _, sample := range samples {
		if sample.Passed && sample.Rate >= .9*best {
			return sample.Workers
		}
	}
	return 0
}

func responseP95(samples []time.Duration) time.Duration {
	if len(samples) == 0 {
		return time.Second
	}
	slices.Sort(samples)
	return samples[(95*len(samples)+99)/100-1]
}
