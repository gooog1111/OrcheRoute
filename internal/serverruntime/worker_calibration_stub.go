//go:build !linux

package serverruntime

import (
	"context"
	"errors"

	"github.com/gooog1111/orcheroute/internal/linuxqualify"
)

func (r *Runtime) calibrateWorkers(context.Context, func(linuxqualify.CalibrationSample)) (int, error) {
	return 0, errors.New("worker_calibration_unavailable")
}
