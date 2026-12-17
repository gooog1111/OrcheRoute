package callserver

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	"github.com/gooog1111/orcheroute/components/telemostbridge/wire"
)

// TelemostEntitlement is the access policy the runtime must apply before
// publishing a profile. No subscription credential is needed to read it.
type TelemostEntitlement struct {
	ClientID          string
	ExpiresAt         int64
	TrafficLimitBytes uint64
	AllowLAN          bool
}

type provisionedTelemost struct {
	policy         TelemostEntitlement
	entry          wire.Entry
	issuedForToken string
	lease          *telemostLease
}

func (manager *Manager) telemostEntitlementLocked(client Client) TelemostEntitlement {
	lan := manager.data.AllowLAN
	if client.AllowLAN != nil {
		lan = *client.AllowLAN
	}
	return TelemostEntitlement{ClientID: client.ID, ExpiresAt: client.Profile.ExpiresAt,
		TrafficLimitBytes: client.Profile.TrafficLimitBytes, AllowLAN: lan}
}

// PublishTelemostEntry is for a running backend to call only after it has
// installed the supplied entitlement. Nothing is persisted: a stopped
// backend must withdraw the entry, and an unavailable backend cannot publish
// a stale entry after a restart. Profiles are only exposed by the existing
// authorized export and subscription endpoints.
func (manager *Manager) PublishTelemostEntry(policy TelemostEntitlement, profile wire.Profile) error {
	return manager.publishTelemostEntry(policy, profile, "")
}

// PublishTelemostGateway gives the subscriber a transport-independent secret
// for the authenticated egress gateway. A running backend must enforce the
// entitlement before enabling this profile.
func (manager *Manager) PublishTelemostGateway(policy TelemostEntitlement, profile wire.Profile, certPin string) error {
	if certPin == "" {
		return wire.ErrEntry
	}
	return manager.publishTelemostEntry(policy, profile, certPin)
}

func (manager *Manager) publishTelemostEntry(policy TelemostEntitlement, profile wire.Profile, certPin string) error {
	manager.mu.Lock()
	defer manager.mu.Unlock()
	for _, client := range manager.data.Clients {
		if client.ID != policy.ClientID {
			continue
		}
		if !client.AvailableAt(manager.now()) || manager.telemostEntitlementLocked(client) != policy {
			return fmt.Errorf("call_server_telemost_entitlement_changed")
		}
		canonical, err := profile.Validate()
		if err != nil {
			return err
		}
		for id, other := range manager.telemost {
			if id != client.ID && other.entry.Room == canonical.Room && other.entry.ClientID == canonical.ClientID {
				return fmt.Errorf("call_server_telemost_identity_in_use")
			}
		}
		entry := wire.Entry{Profile: canonical, Name: "Телемост", ExpiresAt: policy.ExpiresAt}
		if certPin != "" {
			psk, err := client.Profile.PSKBytes()
			if err != nil {
				return err
			}
			mac := hmac.New(sha256.New, psk)
			_, _ = mac.Write([]byte("orcheroute-telemost-egress-v1\x00" + client.SubscriptionToken))
			gateway, err := (wire.Gateway{CertPin: certPin, AuthKey: hex.EncodeToString(mac.Sum(nil))}).Validate()
			if err != nil {
				return err
			}
			entry.Gateway = &gateway
		}
		if manager.telemost == nil {
			manager.telemost = make(map[string]provisionedTelemost)
		}
		if current, ok := manager.telemost[client.ID]; ok && current.policy == policy && current.issuedForToken == client.SubscriptionToken &&
			current.entry.Profile == entry.Profile && sameTelemostGateway(current.entry.Gateway, entry.Gateway) {
			return nil
		}
		manager.withdrawTelemostLocked(client.ID)
		manager.telemost[client.ID] = provisionedTelemost{
			policy: policy, issuedForToken: client.SubscriptionToken,
			entry: entry,
			lease: &telemostLease{id: client.ID},
		}
		return nil
	}
	return fmt.Errorf("call_server_client_not_found")
}

func sameTelemostGateway(a, b *wire.Gateway) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func (manager *Manager) WithdrawTelemostEntry(id string) {
	manager.mu.Lock()
	defer manager.mu.Unlock()
	manager.withdrawTelemostLocked(id)
}

func (manager *Manager) withdrawTelemostLocked(id string) {
	if entry, ok := manager.telemost[id]; ok {
		for conn := range entry.lease.connections {
			_ = conn.Conn.Close()
		}
	}
	delete(manager.telemost, id)
}

func (manager *Manager) pruneTelemostLocked() {
	if len(manager.telemost) == 0 {
		return
	}
	now := manager.now()
	for _, client := range manager.data.Clients {
		ent, ok := manager.telemost[client.ID]
		if ok && (!client.AvailableAt(now) || ent.policy != manager.telemostEntitlementLocked(client) || ent.issuedForToken != client.SubscriptionToken) {
			manager.withdrawTelemostLocked(client.ID)
		}
	}
}

func (manager *Manager) appendTelemostLocked(existing []string, client Client) []string {
	ent, ok := manager.telemost[client.ID]
	if !ok || ent.policy != manager.telemostEntitlementLocked(client) || ent.issuedForToken != client.SubscriptionToken ||
		!telemostHasBudget(client, manager.telemostMeter[client.ID]) {
		return existing
	}
	if line, err := wire.Encode(ent.entry, manager.now()); err == nil {
		return append(existing, line)
	}
	return existing
}
