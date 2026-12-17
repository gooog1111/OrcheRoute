package serverruntime

import (
	"path/filepath"
	"testing"
	"time"
)

func TestNextAppUpdateCheckSurvivesServiceRestart(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	if got := nextAppUpdateCheck(int(now.Add(-time.Hour).Unix()), now); got != 5*time.Hour {
		t.Fatalf("got %s, want 5h", got)
	}
	if got := nextAppUpdateCheck(0, now); got != 20*time.Second {
		t.Fatalf("initial delay %s", got)
	}
}

func TestLegacyAppUpdateBetaStateIsDiscarded(t *testing.T) {
	runtime := &Runtime{Config: Config{StateDirectory: t.TempDir()}}
	path := filepath.Join(runtime.Config.StateDirectory, "app-update.json")
	if err := atomicJSON(path, map[string]any{"beta_enabled": true, "state": "available", "latest_version": "0.8.12-beta.2", "update_available": true, "updated_at": 1_800_000_000}); err != nil {
		t.Fatal(err)
	}
	_, state := runtime.getAppUpdate()
	value := state.(map[string]any)
	if value["beta_enabled"] != nil || value["latest_version"] != nil || value["update_available"] != nil || value["state"] != "idle" || intValue(value["updated_at"]) != 0 {
		t.Fatalf("legacy release is still offered or delays stable checking: %#v", value)
	}
}

func TestStableAppUpdateStateSurvivesPolling(t *testing.T) {
	runtime := &Runtime{Config: Config{StateDirectory: t.TempDir()}}
	path := filepath.Join(runtime.Config.StateDirectory, "app-update.json")
	if err := atomicJSON(path, map[string]any{"state": "available", "latest_version": "0.8.13", "update_available": true, "updated_at": 1_800_000_000}); err != nil {
		t.Fatal(err)
	}
	_, state := runtime.getAppUpdate()
	value := state.(map[string]any)
	if value["latest_version"] != "0.8.13" || value["state"] != "available" {
		t.Fatalf("stable update was lost: %#v", value)
	}
}
