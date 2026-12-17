package callserver

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/gooog1111/orcheroute/components/telemostbridge/wire"
	"github.com/gooog1111/orcheroute/internal/subscriptions"
)

func TestTelemostSubscriptionAppendsOnlyProvisionedClient(t *testing.T) {
	m, now := configuredManager(t)
	client, err := m.CreateClient(CreateClientInput{Name: "Phone", ExpiresAt: now.Add(time.Hour).Unix(), TrafficLimitBytes: 64})
	if err != nil {
		t.Fatal(err)
	}
	other, err := m.CreateClient(CreateClientInput{Name: "Other"})
	if err != nil {
		t.Fatal(err)
	}
	baseline, _, err := m.SubscriptionProfile(client.SubscriptionToken)
	if err != nil || len(subscriptions.Decode([]byte(baseline))) != 4 {
		t.Fatal("existing subscription did not contain four entries")
	}
	policy := TelemostEntitlement{ClientID: client.ID, ExpiresAt: client.Profile.ExpiresAt, TrafficLimitBytes: 64}
	profile := wire.Profile{Room: "01234567890123", ClientID: strings.Repeat("12", 16), KeyHex: strings.Repeat("34", 32)}
	if err := m.PublishTelemostEntry(policy, profile); err != nil {
		t.Fatal(err)
	}
	newBody, _, err := m.SubscriptionProfile(client.SubscriptionToken)
	if err != nil || !strings.HasPrefix(newBody, baseline+"\n") {
		t.Fatal("existing entries changed")
	}
	newLinks := subscriptions.Decode([]byte(newBody))
	if len(newLinks) != 5 {
		t.Fatal("Telemost was not a single additional entry")
	}
	entry, err := wire.Decode(newLinks[4], now)
	if err != nil || entry.ClientID != profile.ClientID || entry.ExpiresAt != policy.ExpiresAt {
		t.Fatal("Telemost entry was not scoped to the provisioned client")
	}
	if strings.Contains(mustJSON(t, m.PublicConfig()), profile.KeyHex) {
		t.Fatal("key in public config")
	}
	if got, _, err := m.SubscriptionProfile(other.SubscriptionToken); err != nil || strings.Contains(got, wire.Prefix) {
		t.Fatal("another subscription received this client's Telemost entry")
	}
	if err := m.PublishTelemostEntry(TelemostEntitlement{ClientID: other.ID}, profile); err == nil {
		t.Fatal("duplicate carrier credential was allowed")
	}
	if err := m.RecordTraffic(context.Background(), client.ID, 64, 0, now.Unix()); err != nil {
		t.Fatal(err)
	}
	if got, _, err := m.SubscriptionProfile(client.SubscriptionToken); err == nil || got != "" {
		t.Fatal("quota-exhausted client received a subscription")
	}
}

func TestTelemostSubscriptionWithdrawsOnPolicyChange(t *testing.T) {
	m, _ := configuredManager(t)
	client, err := m.CreateClient(CreateClientInput{Name: "Phone"})
	if err != nil {
		t.Fatal(err)
	}
	policy := TelemostEntitlement{ClientID: client.ID}
	profile := wire.Profile{Room: "01234567890123", ClientID: strings.Repeat("aa", 16), KeyHex: strings.Repeat("bb", 32)}
	if err := m.PublishTelemostEntry(policy, profile); err != nil {
		t.Fatal(err)
	}
	for _, lan := range []bool{true, false} {
		if _, err := m.UpdateClient(client.ID, UpdateClientInput{Name: client.Name, Enabled: true, SetLAN: true, AllowLAN: &lan}); err != nil {
			t.Fatal(err)
		}
		if got, _, err := m.SubscriptionProfile(client.SubscriptionToken); err != nil || strings.Contains(got, wire.Prefix) {
			t.Fatal("stale Telemost credentials were reissued without reprovisioning")
		}
	}
	if err := m.PublishTelemostEntry(policy, profile); err != nil {
		t.Fatal(err)
	}
	m.WithdrawTelemostEntry(client.ID)
	if got, _, err := m.SubscriptionProfile(client.SubscriptionToken); err != nil || strings.Contains(got, wire.Prefix) {
		t.Fatal("withdrawn Telemost credentials remained published")
	}
}
