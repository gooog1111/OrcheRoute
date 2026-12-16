package profile

import (
	"testing"
	"time"
)

func TestWorkspaceProfileRoundTripAndProviderIsolation(t *testing.T) {
	p, err := New(NewInput{Name: "Guest", InvitationURL: "https://calls.myteam.mail.ru/join/Guest_1", PeerAddress: "vpn.example.test:4443"})
	if err != nil || p.Provider != WorkspaceProvider {
		t.Fatal(p.Provider, err)
	}
	encoded, err := Encode(p, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := Decode(encoded, time.Now())
	if err != nil || decoded.Provider != WorkspaceProvider || decoded.InvitationURL != p.InvitationURL {
		t.Fatal(decoded.Public(), err)
	}
	p.InvitationURLs = []string{"https://vk.com/call/join/other"}
	if err := p.Normalize(); err == nil {
		t.Fatal("mixed providers accepted")
	}
	p.InvitationURLs = nil
	p.InvitationURL = "https://vk.com/call/join/old-profile"
	if err := p.Normalize(); err != nil || p.Provider != Provider {
		t.Fatal("provider did not follow replacement link", err)
	}
}
