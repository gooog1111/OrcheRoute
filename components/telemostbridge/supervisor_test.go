package telemostbridge

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"
)

func TestRoomStaysOpenWithoutClientsAndRejoinsOnEnd(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		ends := make(chan struct{})
		attempts := make(chan struct{}, 2)
		retries := make(chan time.Duration, 2)
		done := make(chan struct{})
		go func() {
			defer close(done)
			maintainRoom(ctx, func(ctx context.Context) {
				attempts <- struct{}{}
				select {
				case <-ends:
				case <-ctx.Done():
				}
			}, func(delay time.Duration) { retries <- delay })
		}()
		<-attempts
		time.Sleep(time.Hour) // no client events during this interval
		if len(attempts) != 0 || len(retries) != 0 {
			t.Fatal("an idle room was restarted")
		}
		ends <- struct{}{}
		if got := <-retries; got != firstRejoin {
			t.Fatalf("first retry: %v", got)
		}
		<-attempts
		cancel()
		<-done
		if len(retries) != 0 {
			t.Fatal("manual stop triggered a retry")
		}
	})
}

func TestRoomRejoinBackoffCapsAndResets(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		var delays []time.Duration
		var attempts int
		want := []time.Duration{2, 4, 8, 16, 32, 60, 60, 2}
		maintainRoom(ctx, func(context.Context) {
			attempts++
			if attempts == len(want) {
				time.Sleep(stableRun)
			}
		}, func(delay time.Duration) {
			delays = append(delays, delay/time.Second)
			if len(delays) == len(want) {
				cancel()
			}
		})
		if attempts != len(want) || !slices.Equal(delays, want) {
			t.Fatalf("attempts=%d, delays in seconds=%v", attempts, delays)
		}
	})
}

func TestPersistentRoomRejectsInvalidConfigBeforeRetry(t *testing.T) {
	if err := ServeRoom(t.Context(), testProfile(), "0.0.0.0:1080", func(time.Duration) {
		t.Fatal("invalid local configuration must not be retried")
	}); !errors.Is(err, ErrLocalAddress) {
		t.Fatalf("unexpected result: %v", err)
	}
}
