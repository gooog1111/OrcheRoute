//go:build linux

package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gooog1111/orcheroute/internal/serverstate"
	"github.com/gooog1111/orcheroute/internal/subscriptions"
)

func TestFetchOnlyDoesNotPrepareQualification(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "qualification.json")
	if err := os.WriteFile(path, []byte("deliberately invalid policy"), 0600); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	db, err := serverstate.Open(filepath.Join(dir, "state.db"))
	if err != nil {
		t.Fatal(err)
	}
	const link = "trojan://fixture@server.example:443#Fixture"
	_, err = db.Create(ctx, subscriptions.Subscription{ID: "fixture", Name: "Fixture", GroupName: subscriptions.Primary, Parser: subscriptions.Inline, Secret: link, Enabled: true})
	_ = db.Close()
	if err != nil {
		t.Fatal(err)
	}
	if err := run(ctx, options{StateDirectory: dir, OutputStateDirectory: dir, ActiveProfile: path, PolicyPath: path, Mihomo: path, FetchOnly: true, Force: true}); err != nil {
		t.Fatal(err)
	}
	links, err := (subscriptions.FileCache{Directory: filepath.Join(dir, "subscription-cache")}).Read(ctx, "fixture")
	if err != nil || len(links) != 1 || links[0] != link {
		t.Fatalf("cached links = %v, error = %v", links, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "providers")); !os.IsNotExist(err) {
		t.Fatalf("no providers should be rebuilt: %v", err)
	}
}
