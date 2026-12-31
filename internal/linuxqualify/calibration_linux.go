package linuxqualify

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/gooog1111/orcheroute/internal/core/qualification"
)

// Calibrate runs disposable Mihomo processes and a loopback response fixture.
// Neither live VPN configuration nor external network access is required.
func Calibrate(ctx context.Context, binary string, cpus int, probe func(context.Context) error, report func(CalibrationSample)) (int, error) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer listener.Close()
	payload := strings.Repeat("orcheroute-local-worker-test\n", 4096)
	fixture := &http.Server{ReadHeaderTimeout: time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(payload))
	})}
	defer fixture.Close()
	go func() { _ = fixture.Serve(listener) }()
	target := "http://" + listener.Addr().String()
	localBackend := func(workers int) *Backend {
		config := ConfigForWorkers(cpus, workers)
		config.MihomoBinary = binary
		config.LocalOnly = true
		config.URLTests = []URLTarget{{URL: target, StatusCode: http.StatusOK}}
		return &Backend{Config: config}
	}
	// Do not charge the first worker count for cold binary/filesystem caches.
	warmup, cancelWarmup := context.WithTimeout(ctx, 3*time.Second)
	_, _ = localBackend(1).URL(warmup, []map[string]any{{"name": "local-calibration", "type": "direct"}})
	cancelWarmup()

	baselineCtx, cancelBaseline := context.WithTimeout(ctx, 250*time.Millisecond)
	baseline := responseP95(sampleResponses(baselineCtx, probe))
	cancelBaseline()
	allowedP95 := max(25*time.Millisecond, baseline*3)
	var samples []CalibrationSample
	for _, workers := range calibrationCandidates(cpus, qualification.MaxWorkerLimit) {
		if ctx.Err() != nil {
			break
		}
		backend := localBackend(workers)
		candidates := make([]map[string]any, max(10, workers*2))
		for i := range candidates {
			candidates[i] = map[string]any{"name": "local-calibration", "type": "direct"}
		}
		round, cancelRound := context.WithTimeout(ctx, 9*time.Second)
		probeDone := make(chan []time.Duration, 1)
		go func() { probeDone <- sampleResponses(round, probe) }()
		start := time.Now()
		results, err := backend.URL(round, candidates)
		elapsed := time.Since(start)
		cancelRound()
		p95 := responseP95(<-probeDone)
		completed := 0
		for _, result := range results {
			if result.Alive {
				completed++
			}
		}
		sample := CalibrationSample{Workers: workers, Rate: float64(completed) / elapsed.Seconds(),
			P95MS: float64(p95) / float64(time.Millisecond),
			// A single transient worker startup failure should not hide a
			// useful recommendation; count only successful probes in the rate.
			Passed: err == nil && completed*10 >= len(candidates)*9 && p95 <= allowedP95}
		samples = append(samples, sample)
		report(sample)
		// Once probes start failing or the control plane slows, do not add load.
		if !sample.Passed {
			break
		}
	}
	if workers := recommendWorkers(samples); workers != 0 {
		return workers, nil
	}
	return 0, errors.New("no_responsive_worker_setting")
}

func sampleResponses(ctx context.Context, probe func(context.Context) error) []time.Duration {
	ticks := time.NewTicker(20 * time.Millisecond)
	defer ticks.Stop()
	result := make([]time.Duration, 0, 64)
	for {
		select {
		case <-ctx.Done():
			return result
		case scheduled := <-ticks.C:
			if probe(ctx) == nil {
				result = append(result, time.Since(scheduled))
			} else if ctx.Err() == nil {
				result = append(result, time.Second)
			}
		}
	}
}
