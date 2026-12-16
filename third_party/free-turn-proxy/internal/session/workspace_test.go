package session

import (
	"net"
	"testing"

	"github.com/samosvalishe/free-turn-proxy/internal/config"
	"github.com/samosvalishe/free-turn-proxy/internal/logx"
)

func TestWorkspaceProviderSelectionDoesNotUseVKAuth(t *testing.T) {
	cfg, err := config.ParseClientJSON([]byte(`{"peer":"192.0.2.1:4443","provider":"workspace","vk":{"links":["https://call.myteam.mail.ru/Guest_1"]}}`), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.VK.Links) != 1 || cfg.VK.Links[0] != "https://call.myteam.mail.ru/Guest_1" {
		t.Fatal("Workspace link was mangled by VK normalizer")
	}
	p, err := buildProvider(cfg, net.Dialer{}, nil, logx.Nop(), 10)
	if err != nil {
		t.Fatal(err)
	}
	defer p.(interface{ Close() }).Close()
	if p.Name() != "vk-workspace" {
		t.Fatalf("selected %s instead of WorkSpace", p.Name())
	}
}
