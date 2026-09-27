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
	var registeredKey string
	var registeredFunc any

	InitDelays4contactus(func(key string, i any) delaying.Delayer {
		registeredKey = key
		registeredFunc = i
		return mock
	})

	if registeredKey != "delayedUpdateContactusSpaceDboWithContact" {
		t.Fatalf("unexpected registeredKey: %s", registeredKey)
	}
	if registeredFunc == nil {
		t.Fatal("expected registeredFunc to not be nil")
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
