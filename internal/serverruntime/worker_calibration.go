package serverruntime

import (
	"context"
	"net/http"
	"path/filepath"
	"time"

	"github.com/gooog1111/orcheroute/internal/linuxqualify"
)

type workerCalibrationStatus struct {
	Status      string                           `json:"status"`
	Recommended int                              `json:"recommended"`
	Samples     []linuxqualify.CalibrationSample `json:"samples"`
}

func (runtime *Runtime) readWorkerCalibration() workerCalibrationStatus {
	runtime.workerCalibrationMu.RLock()
	defer runtime.workerCalibrationMu.RUnlock()
	status := runtime.workerCalibration
	status.Samples = append([]linuxqualify.CalibrationSample{}, status.Samples...)
	if status.Status == "" {
		status.Status = "idle"
	}
	return status
}

func (runtime *Runtime) workerCalibrationRunning() bool {
	runtime.workerCalibrationMu.RLock()
	defer runtime.workerCalibrationMu.RUnlock()
	return runtime.workerCalibration.Status == "running"
}

func (runtime *Runtime) startWorkerCalibration() (int, any) {
	runtime.subscriptionStartMu.Lock()
	defer runtime.subscriptionStartMu.Unlock()
	if runtime.workerCalibrationRunning() {
		return http.StatusConflict, map[string]string{"error": "worker_calibration_running"}
	}
	var op map[string]any
	if readJSON(filepath.Join(runtime.Config.StateDirectory, "update-operation.json"), &op) == nil &&
		containsString([]string{"running", "cancelling"}, stringValue(op["status"])) &&
		(time.Now().Unix()-int64Value(op["updated_at"]) < 10 || runtime.subscriptionUpdateProcessActive()) {
		return http.StatusConflict, map[string]string{"error": "subscription_update_in_progress"}
	}
	runtime.workerCalibrationMu.Lock()
	runtime.workerCalibration = workerCalibrationStatus{Status: "running", Samples: []linuxqualify.CalibrationSample{}}
	runtime.workerCalibrationMu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		recommendation, err := runtime.calibrateWorkers(ctx, func(sample linuxqualify.CalibrationSample) {
			runtime.workerCalibrationMu.Lock()
			runtime.workerCalibration.Samples = append(runtime.workerCalibration.Samples, sample)
			runtime.workerCalibrationMu.Unlock()
		})
		runtime.workerCalibrationMu.Lock()
		defer runtime.workerCalibrationMu.Unlock()
		if err != nil {
			runtime.workerCalibration.Status = "error"
			return
		}
		runtime.workerCalibration.Status, runtime.workerCalibration.Recommended = "success", recommendation
	}()
	return http.StatusAccepted, workerCalibrationStatus{Status: "running", Samples: []linuxqualify.CalibrationSample{}}
}
