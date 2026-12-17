package serverruntime

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/gooog1111/orcheroute/internal/selfupdate"
)

var installedVersionOnce sync.Once
var installedVersion string

func currentPackageVersion() string {
	installedVersionOnce.Do(func() {
		if runtime.GOOS != "linux" {
			return
		}
		output, err := exec.Command("dpkg-query", "-W", "-f=${Version}", "orcheroute").Output()
		if err == nil {
			installedVersion = strings.TrimSpace(string(output))
		}
	})
	return installedVersion
}

func (r *Runtime) RunAppUpdateMonitor(ctx context.Context) {
	if runtime.GOOS != "linux" {
		return
	}
	_, initial := r.getAppUpdate()
	current := initial.(map[string]any)
	timer := time.NewTimer(nextAppUpdateCheck(intValue(current["updated_at"]), time.Now()))
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			_, value := r.getAppUpdate()
			current := value.(map[string]any)
			if !current["active"].(bool) {
				_, _ = r.startAppUpdate("check")
			}
			timer.Reset(6 * time.Hour)
		}
	}
}

func nextAppUpdateCheck(updatedAt int, now time.Time) time.Duration {
	const interval = 6 * time.Hour
	if updatedAt <= 0 {
		return 20 * time.Second
	}
	remaining := interval - now.Sub(time.Unix(int64(updatedAt), 0))
	if remaining < 20*time.Second {
		return 20 * time.Second
	}
	return remaining
}

func (r *Runtime) getAppUpdate() (int, any) {
	v := map[string]any{"state": "idle", "message": "Обновления не проверялись", "active": false, "updated_at": 0, "supported": runtime.GOOS == "linux"}
	_ = readJSON(filepath.Join(r.Config.StateDirectory, "app-update.json"), &v)
	latest := stringValue(v["latest_version"])
	legacyBeta := v["beta_enabled"] == true || (latest != "" && !selfupdate.IsStableVersion(latest))
	delete(v, "beta_enabled")
	delete(v, "current_prerelease")
	if legacyBeta {
		delete(v, "latest_version")
		delete(v, "update_available")
		delete(v, "error")
		if !containsString([]string{"backup", "checking", "downloading", "installing"}, stringValue(v["state"])) {
			v["state"], v["message"], v["updated_at"] = "idle", "Обновления не проверялись", 0
		}
	}
	if version := currentPackageVersion(); version != "" {
		v["current_version"] = version
	}
	v["active"] = containsString([]string{"backup", "checking", "downloading", "installing"}, stringValue(v["state"]))
	return 200, v
}

func (r *Runtime) startAppUpdate(action string) (int, any) {
	if runtime.GOOS != "linux" {
		return 409, map[string]any{"error": "deb_update_unsupported"}
	}
	_, current := r.getAppUpdate()
	if current.(map[string]any)["active"] == true {
		return 409, map[string]any{"error": "app_update_in_progress"}
	}
	args := []string{"--action", action, "--state-dir", r.Config.StateDirectory}
	if err := atomicJSON(filepath.Join(r.Config.StateDirectory, "app-update.json"), map[string]any{"state": "checking", "message": "Запускаем проверку обновления", "active": true, "updated_at": time.Now().Unix()}); err != nil {
		return backendError(err)
	}
	cmd := exec.Command(r.Config.SelfUpdateBinary, args...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Start(); err != nil {
		return backendError(err)
	}
	go cmd.Wait()
	return 202, map[string]any{"accepted": true}
}
