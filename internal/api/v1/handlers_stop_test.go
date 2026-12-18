package v1

import (
	"context"
	"testing"
	"time"

	"github.com/rs/zerolog"

	"github.com/Aniraku/Aniraku-Backend/internal/config"
)

// TestStopJoinsOwnedWorkers: Stop must cancel the cache janitor and return
// once it exits. Without the join the process would exit while a goroutine is
// still touching caches, and a second Stop would block or panic.
func TestStopJoinsOwnedWorkers(t *testing.T) {
	h := NewHandlers(&config.Config{}, zerolog.Nop())

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	if err := h.Stop(ctx); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if err := h.Stop(ctx); err != nil {
		t.Fatalf("second Stop must be a no-op, got %v", err)
	}
}
