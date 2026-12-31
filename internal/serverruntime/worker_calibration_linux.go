//go:build linux

package serverruntime

import (
	"context"
	"runtime"

	"github.com/gooog1111/orcheroute/internal/linuxqualify"
)

func (r *Runtime) calibrateWorkers(ctx context.Context, report func(linuxqualify.CalibrationSample)) (int, error) {
	cpus := min(runtime.NumCPU(), runtime.GOMAXPROCS(0))
	return linuxqualify.Calibrate(ctx, r.Config.MihomoBinary, cpus, func(ctx context.Context) error {
		_, err := r.Store.Control(ctx)
		return err
	}, report)
}
