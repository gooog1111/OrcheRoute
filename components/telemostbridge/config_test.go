package telemostbridge

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestRoomURL(t *testing.T) {
	for _, value := range []string{"01234567890123", "https://telemost.yandex.ru/j/01234567890123?utm_source=invite", "https://telemost.360.yandex.ru/j/01234567890123"} {
		if got, err := RoomURL(value); err != nil || got != canonicalRoom+"01234567890123" {
			t.Fatalf("valid room rejected: %v", err)
		}
	}
	for _, value := range []string{"", "http://telemost.yandex.ru/j/01234567890123", "https://telemost.yandex.ru.example/j/01234567890123", "https://x@telemost.yandex.ru/j/01234567890123", "https://telemost.yandex.ru:4443/j/01234567890123", "https://telemost.yandex.ru/j/%301234567890123", "https://telemost.yandex.ru/j/01234567890123/foo", "https://call.myteam.mail.ru/01234567890123"} {
		if _, err := RoomURL(value); !errors.Is(err, ErrRoom) {
			t.Fatalf("unexpected result for invalid room: %v", err)
		}
	}
}

func testProfile() Profile {
	return Profile{Room: "01234567890123", KeyHex: strings.Repeat("ba", 32), ClientID: strings.Repeat("01", 16)}
}

func TestEndpointsFailClosedBeforeNetworkActivity(t *testing.T) {
	p := testProfile()
	for _, address := range []string{"", "0.0.0.0:1080", "example.test:1080", "127.0.0.1:0", "192.0.2.1:1080"} {
		if err := RunServer(context.Background(), p, address); !errors.Is(err, ErrLocalAddress) {
			t.Fatalf("server accepted unsafe egress: %v", err)
		}
	}
	if err := RunClient(context.Background(), p, "0.0.0.0:1080", nil); !errors.Is(err, ErrLocalAddress) {
		t.Fatalf("client accepted unsafe listener: %v", err)
	}
	p.KeyHex = strings.Repeat("0", 64)
	if err := RunServer(context.Background(), p, "127.0.0.1:1080"); !errors.Is(err, ErrKey) {
		t.Fatalf("server accepted empty key: %v", err)
	}
}

func TestAuthorizationRejectsAnUnregisteredClient(t *testing.T) {
	id := testProfile().ClientID
	f := authorize(id)
	if session, err := f(strings.Repeat("02", 16), map[string]any{"device_id": id}); session != "" || !errors.Is(err, errPeerDenied) {
		t.Fatal("an unrelated ID was authenticated via untrusted claims")
	}
	first, err := f(id, nil)
	second, again := f(id, nil)
	if err != nil || again != nil || len(first) != 32 || first == second {
		t.Fatal("registered client did not receive unique sessions")
	}
}
