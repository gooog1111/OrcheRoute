package wire

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"
)

func sample() Entry {
	return Entry{
		Profile: Profile{Room: "https://telemost.360.yandex.ru/j/01234567890123?utm_source=invite", KeyHex: strings.Repeat("AB", 32), ClientID: strings.Repeat("CD", 16)},
		Name:    "Телемост", ExpiresAt: 2000,
	}
}

func TestSubscriptionEntryRoundTrip(t *testing.T) {
	now := time.Unix(1000, 0)
	link, err := Encode(sample(), now)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Decode(link, now)
	want := Entry{Profile: Profile{Room: canonicalRoom + "01234567890123", KeyHex: strings.Repeat("ab", 32), ClientID: strings.Repeat("cd", 16)}, Name: "Телемост", ExpiresAt: 2000}
	if err != nil || got != want {
		t.Fatal("entry did not round-trip to its canonical form")
	}
	if _, err := Decode(link, time.Unix(2000, 0)); !errors.Is(err, ErrExpired) {
		t.Fatalf("expired entry result: %v", err)
	}
}

func TestSubscriptionEntryRejectsInvalidInput(t *testing.T) {
	now := time.Unix(1000, 0)
	for _, uri := range []string{
		"orcheroute://call/" + strings.Repeat("a", 100),
		Prefix + strings.Repeat("a", maxEntry),
		Prefix + "YQ\n",
		Prefix + base64.RawURLEncoding.EncodeToString([]byte(`{"version":2}`)),
		Prefix + base64.RawURLEncoding.EncodeToString([]byte(`{"version":1,"unknown":true}`)),
	} {
		if _, err := Decode(uri, now); !errors.Is(err, ErrEntry) {
			t.Fatalf("malformed entry result: %v", err)
		}
	}
	entry := sample()
	entry.Room = "https://telemost.yandex.ru.example/j/01234567890123"
	if _, err := Encode(entry, now); !errors.Is(err, ErrRoom) {
		t.Fatalf("unsafe invite result: %v", err)
	}
	entry = sample()
	entry.ClientID = strings.Repeat("0", 32)
	if _, err := Encode(entry, now); !errors.Is(err, ErrPeer) {
		t.Fatalf("zero identity result: %v", err)
	}
}
