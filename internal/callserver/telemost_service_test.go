package callserver

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gooog1111/orcheroute/components/telemostbridge/wire"
)

func TestTelemostServiceKeepsOneRoomAndPublishesOnlyWhenJoined(t *testing.T) {
	m, _ := configuredManager(t)
	fixture := httptest.NewTLSServer(http.NotFoundHandler())
	defer fixture.Close()
	var starts atomic.Int32
	steps := make(chan func(string), 1)
	service, err := startTelemostService(t.Context(), TelemostServiceConfig{
		Room: "01234567890123", RoomKey: strings.Repeat("ba", 32), Certificate: fixture.TLS.Certificates[0], Manager: m,
		Dial: func(context.Context, string, string) (net.Conn, error) {
			return nil, errors.New("test dial must not be used")
		},
	}, func(ctx context.Context, _ string, raw []byte, report func(string)) error {
		starts.Add(1)
		var cfg map[string]string
		if json.Unmarshal(raw, &cfg) != nil || !strings.HasPrefix(cfg["address"], "127.0.0.1:") {
			return errors.New("no loopback front")
		}
		steps <- report
		<-ctx.Done()
		return ctx.Err()
	})
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	var report func(string)
	select {
	case report = <-steps:
	case <-time.After(2 * time.Second):
		t.Fatal("carrier was not started for the empty room")
	}
	report("room_joined")
	client, err := m.CreateClient(CreateClientInput{Name: "new"})
	if err != nil {
		t.Fatal(err)
	}
	links := func() string { body, _, _ := m.SubscriptionProfile(client.SubscriptionToken); return body }
	waitFor := func(pred func() bool) {
		t.Helper()
		until := time.Now().Add(3 * time.Second)
		for !pred() && time.Now().Before(until) {
			time.Sleep(10 * time.Millisecond)
		}
		if !pred() {
			t.Fatal("expected subscription state was not reached")
		}
	}
	waitFor(func() bool { return strings.Contains(links(), wire.Prefix) })
	initial := links()
	report("room_rejoining")
	waitFor(func() bool { return !strings.Contains(links(), wire.Prefix) })
	report("room_joined")
	waitFor(func() bool { return links() == initial })
	if err := m.DeleteClient(client.ID); err != nil {
		t.Fatal(err)
	}
	if !service.Joined() || starts.Load() != 1 {
		t.Fatal("subscriber changes restarted or stopped the room process")
	}
	if err := service.Close(); err != nil || service.Joined() {
		t.Fatal("explicit shutdown did not stop the room")
	}
}
