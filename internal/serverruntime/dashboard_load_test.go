package serverruntime

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"time"
)

func dashboardFixture(tb testing.TB, count int) (http.Handler, *atomic.Int64) {
	tb.Helper()
	proxies := make([]map[string]any, 0, count)
	for i := 0; i < count; i++ {
		proxies = append(proxies, map[string]any{"name": fmt.Sprintf("node-%d Node %d", i, i), "alive": true})
	}
	payload, err := json.Marshal(map[string]any{"providers": map[string]any{"primary": map[string]any{"proxies": proxies}}})
	if err != nil {
		tb.Fatal(err)
	}
	calls := new(atomic.Int64)
	mihomo := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/providers/proxies":
			calls.Add(1)
			_, _ = w.Write(payload)
		case "/proxies/ACTIVE":
			_, _ = w.Write([]byte(`{"now":"node-0 Node 0"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	tb.Cleanup(mihomo.Close)
	directory := tb.TempDir()
	cfg := DefaultConfig()
	cfg.RequireAPIAuth = false
	cfg.StateDirectory, cfg.ProductionState, cfg.ConfigDirectory = directory, directory, directory
	cfg.RuntimeEnv, cfg.MihomoAPI = filepath.Join(directory, "runtime.env"), mihomo.URL
	if err := os.WriteFile(cfg.RuntimeEnv, []byte("controller_secret=fixture\n"), 0600); err != nil {
		tb.Fatal(err)
	}
	runtime, err := New(cfg)
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() { _ = runtime.Close() })
	return runtime.APIHandler(), calls
}

func TestLiveDashboardReadsProvidersOnceAndReturnsOnlySelectedNodes(t *testing.T) {
	handler, calls := dashboardFixture(t, 500)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/v1/dashboard/live", nil))
	var result struct {
		Pools []struct {
			Total, Alive int
			Selected     bool
		}
		Selected []PublicNode `json:"selected_nodes"`
	}
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &result) != nil {
		t.Fatalf("dashboard code=%d body=%s", response.Code, response.Body)
	}
	if calls.Load() != 1 || len(result.Pools) != 3 || result.Pools[0].Total != 500 ||
		result.Pools[0].Alive != 500 || !result.Pools[0].Selected ||
		len(result.Selected) != 1 || result.Selected[0].ID != "node-0" {
		t.Fatalf("unexpected snapshot: calls=%d result=%+v", calls.Load(), result)
	}
}

func TestWorkerCalibrationAndSubscriptionWorkCannotOverlap(t *testing.T) {
	runtime := &Runtime{workerCalibration: workerCalibrationStatus{Status: "running"}}
	if code, _ := runtime.startWorkerCalibration(); code != http.StatusConflict {
		t.Fatal("duplicate calibration was accepted")
	}
	if code, _ := runtime.startUpdate(nil, "fetch"); code != http.StatusConflict {
		t.Fatal("subscription refresh was accepted during worker calibration")
	}
}

// Each operation models one dashboard refresh, using a local Mihomo response
// fixture. The legacy baseline omits the other full-dashboard settings calls.
func BenchmarkDashboardLoad(b *testing.B) {
	for _, count := range []int{100, 500, 2000} {
		for _, mode := range []string{"legacy", "live"} {
			for _, parallelism := range []int{1, 4, 10} {
				b.Run(fmt.Sprintf("nodes=%d/%s/parallelism=%d", count, mode, parallelism), func(b *testing.B) {
					handler, _ := dashboardFixture(b, count)
					paths := []string{"/v1/dashboard/live", "/v1/operations"}
					if mode == "legacy" {
						paths = []string{"/v1/status", "/v1/pools", "/v1/nodes", "/v1/operations"}
					}
					latencies := make([]time.Duration, b.N)
					var sequence, payloadBytes atomic.Int64
					b.SetParallelism(parallelism)
					b.ResetTimer()
					b.RunParallel(func(pb *testing.PB) {
						for pb.Next() {
							start := time.Now()
							var size int64
							for _, path := range paths {
								response := httptest.NewRecorder()
								handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
								if response.Code != http.StatusOK {
									b.Errorf("%s returned %d", path, response.Code)
								}
								size += int64(response.Body.Len())
							}
							latencies[sequence.Add(1)-1] = time.Since(start)
							payloadBytes.Add(size)
						}
					})
					b.StopTimer()
					slices.Sort(latencies)
					b.ReportMetric(float64(latencies[(len(latencies)-1)*95/100])/float64(time.Millisecond), "p95-ms")
					b.ReportMetric(float64(payloadBytes.Load())/float64(b.N), "response-B/op")
					b.ReportMetric(float64(b.N)/b.Elapsed().Seconds(), "refresh/s")
				})
			}
		}
	}
}
