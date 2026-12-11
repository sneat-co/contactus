package delays4contactus

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/strongo/delaying"
)

type mockDelayer struct {
	enqueueWorkCalled bool
	params            any
}

func (m *mockDelayer) ID() string {
	return "mock"
}

func (m *mockDelayer) Implementation() any {
	return nil
}

func (m *mockDelayer) EnqueueWork(ctx context.Context, params delaying.Params, args ...any) error {
	m.enqueueWorkCalled = true
	m.params = args
	return nil
}

func (m *mockDelayer) EnqueueWorkMulti(ctx context.Context, params delaying.Params, args ...[]any) error {
	return nil
}

func TestDelays(t *testing.T) {
	mock := &mockDelayer{}
	registered := map[string]any{}

	InitDelays4contactus(func(key string, i any) delaying.Delayer {
		registered[key] = i
		return mock
	})

	for _, key := range []string{"delayedUpdateContactusSpaceDboWithContact", "delayedContactusMemberRemoval"} {
		if registered[key] == nil {
			t.Fatalf("expected %s to be registered, got %v", key, registered)
		}
	}

	ctx := context.Background()
	err := DelayUpdateContactusSpaceDboWithContact(ctx, time.Minute, "user1", "contact1")
	if err != nil {
		t.Fatal(err)
	}
	if !mock.enqueueWorkCalled {
		t.Fatal("expected EnqueueWork to be called")
	}

	// Test delayedUpdateContactusSpaceDboWithContact directly
	err = delayedUpdateContactusSpaceDboWithContact(ctx, "user1", "contact1")
	if err == nil || !strings.Contains(err.Error(), "not implemented") {
		t.Fatalf("expected not implemented error, got %v", err)
	}
}
