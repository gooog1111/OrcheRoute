//go:build linux

package serverruntime

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gooog1111/orcheroute/components/telemostbridge/wire"
	"github.com/gooog1111/orcheroute/internal/callserver"
)

type telemostSettings struct {
	Enabled bool   `json:"enabled"`
	Room    string `json:"room,omitempty"`
}

type telemostIdentity struct {
	RoomKey     string `json:"room_key"`
	Certificate string `json:"certificate"`
	PrivateKey  string `json:"private_key"`
}

type telemostStatus struct {
	Enabled        bool   `json:"enabled"`
	RoomConfigured bool   `json:"room_configured"`
	Joined         bool   `json:"joined"`
	Error          string `json:"error,omitempty"`
}

func (runtime *Runtime) readTelemost() (telemostSettings, error) {
	var result telemostSettings
	err := readJSON(filepath.Join(runtime.Config.StateDirectory, "telemost.json"), &result)
	if os.IsNotExist(err) {
		err = nil
	}
	return result, err
}

func (runtime *Runtime) getTelemost() telemostStatus {
	runtime.telemostMu.Lock()
	defer runtime.telemostMu.Unlock()
	cfg, err := runtime.readTelemost()
	status := telemostStatus{Enabled: cfg.Enabled, RoomConfigured: cfg.Room != "", Error: runtime.telemostError}
	if err != nil {
		status.Error = "telemost_settings_invalid"
	}
	if runtime.telemost != nil && cfg.Enabled && cfg.Room == runtime.telemostApplied {
		status.Joined = runtime.telemost.Joined()
	}
	return status
}

func (runtime *Runtime) saveTelemost(body map[string]any) (int, any) {
	if runtime.CallServer == nil || runtime.Config.TelemostBinary == "" {
		return http.StatusServiceUnavailable, map[string]string{"error": "telemost_unavailable"}
	}
	enabled, ok := body["enabled"].(bool)
	if !ok {
		return http.StatusBadRequest, map[string]string{"error": "telemost_invalid_enabled"}
	}
	runtime.telemostMu.Lock()
	cfg, err := runtime.readTelemost()
	if err != nil {
		runtime.telemostMu.Unlock()
		return http.StatusInternalServerError, map[string]string{"error": "telemost_settings_invalid"}
	}
	if raw, provided := body["room"]; provided {
		value, ok := raw.(string)
		if !ok {
			runtime.telemostMu.Unlock()
			return http.StatusBadRequest, map[string]string{"error": "telemost_invalid_room"}
		}
		if strings.TrimSpace(value) != "" {
			cfg.Room, err = wire.RoomURL(value)
			if err != nil {
				runtime.telemostMu.Unlock()
				return http.StatusBadRequest, map[string]string{"error": "telemost_invalid_room"}
			}
		}
	}
	if enabled && cfg.Room == "" {
		runtime.telemostMu.Unlock()
		return http.StatusBadRequest, map[string]string{"error": "telemost_room_required"}
	}
	cfg.Enabled = enabled
	err = atomicJSON(filepath.Join(runtime.Config.StateDirectory, "telemost.json"), cfg)
	if err == nil && (!enabled || cfg.Room != runtime.telemostApplied) {
		runtime.stopTelemostLocked()
		runtime.telemostError = ""
	}
	runtime.telemostMu.Unlock()
	if err != nil {
		return http.StatusInternalServerError, map[string]string{"error": "telemost_settings_save_failed"}
	}
	return http.StatusAccepted, runtime.getTelemost()
}

func (runtime *Runtime) loadTelemostIdentity() (telemostIdentity, error) {
	var identity telemostIdentity
	path := filepath.Join(runtime.Config.StateDirectory, "telemost-identity.json")
	err := readJSON(path, &identity)
	if !os.IsNotExist(err) {
		return identity, err
	}
	cert, key, err := callserver.NewTelemostCertificate()
	if err != nil {
		return identity, err
	}
	var secret [32]byte
	rand.Read(secret[:])
	identity = telemostIdentity{RoomKey: hex.EncodeToString(secret[:]), Certificate: cert, PrivateKey: key}
	return identity, atomicJSON(path, identity)
}

func (runtime *Runtime) ReconcileTelemost(ctx context.Context) {
	if runtime.CallServer == nil || runtime.Config.TelemostBinary == "" {
		return
	}
	router := &telemostRouter{runtime: runtime}
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	defer runtime.stopTelemost()
	for ctx.Err() == nil {
		runtime.reconcileTelemostOnce(ctx, router)
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func (runtime *Runtime) reconcileTelemostOnce(ctx context.Context, router *telemostRouter) {
	runtime.telemostMu.Lock()
	defer runtime.telemostMu.Unlock()
	if ctx.Err() != nil {
		return
	}
	settings, err := runtime.readTelemost()
	if err != nil || !settings.Enabled {
		runtime.stopTelemostLocked()
		return
	}
	if runtime.telemost != nil && runtime.telemostApplied == settings.Room {
		select {
		case <-runtime.telemost.Done():
			runtime.stopTelemostLocked()
		default:
			return
		}
	}
	runtime.stopTelemostLocked()
	if info, err := os.Stat(runtime.Config.TelemostBinary); err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o111 == 0 {
		runtime.telemostError = "telemost_dependency_missing"
		return
	}
	identity, err := runtime.loadTelemostIdentity()
	if err != nil {
		runtime.telemostError = "telemost_identity_invalid"
		return
	}
	cert, err := tls.X509KeyPair([]byte(identity.Certificate), []byte(identity.PrivateKey))
	if err != nil {
		runtime.telemostError = "telemost_identity_invalid"
		return
	}
	runtime.telemostGeoOnce.Do(func() { initTelemostGeo(runtime.Config.StateDirectory) })
	service, err := callserver.StartTelemostService(ctx, callserver.TelemostServiceConfig{
		Binary: runtime.Config.TelemostBinary, Room: settings.Room, RoomKey: identity.RoomKey,
		Certificate: cert, Manager: runtime.CallServer, Lookup: net.DefaultResolver.LookupNetIP, Route: router.dial,
	})
	if err != nil {
		runtime.telemostError = "telemost_start_failed"
		return
	}
	runtime.telemost, runtime.telemostApplied, runtime.telemostError = service, settings.Room, ""
}

func (runtime *Runtime) stopTelemost() {
	runtime.telemostMu.Lock()
	defer runtime.telemostMu.Unlock()
	runtime.stopTelemostLocked()
}

func (runtime *Runtime) stopTelemostLocked() {
	if runtime.telemost != nil {
		_ = runtime.telemost.Close()
		runtime.telemost = nil
	}
	runtime.telemostApplied = ""
}
