package outbox

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/apperr"
)

func TestRetryDelay(t *testing.T) {
	want := map[int32]time.Duration{
		0: 10 * time.Second, 1: 10 * time.Second, 2: time.Minute, 3: 6 * time.Minute,
		4: 36 * time.Minute, 5: time.Hour, MaxAttempts: time.Hour,
	}
	for attempt, delay := range want {
		if got := RetryDelay(attempt); got != delay {
			t.Errorf("RetryDelay(%d) = %s, want %s", attempt, got, delay)
		}
	}
}

// namedConsumer is a consumer for the constructor and delivery tests.
type namedConsumer struct {
	name string
	err  error
}

func (c namedConsumer) Name() string { return c.name }

func (c namedConsumer) Handle(context.Context, *Event) error {
	if c.err != nil {
		return c.err
	}
	panic("handled")
}

func TestConsumerNames(t *testing.T) {
	if _, err := NewWorker(nil, Config{}, nil, namedConsumer{name: "a"}); !errors.Is(err, apperr.ErrInvalidInput) {
		t.Fatalf("NewWorker(nil pool) = %v, want ErrInvalidInput", err)
	}
	// A pool that never connects (pgxpool opens connections on first use), so
	// the names are what NewWorker refuses.
	pool, err := pgxpool.New(context.Background(), "postgres://outbox-test@127.0.0.1:1/none?sslmode=disable")
	if err != nil {
		t.Fatalf("pgxpool.New: %v", err)
	}
	t.Cleanup(pool.Close)
	if _, err := NewWorker(pool, Config{}, nil, namedConsumer{name: "a"}, namedConsumer{name: "b"}); err != nil {
		t.Fatalf("NewWorker(distinct names) = %v, want nil", err)
	}
	for _, consumers := range [][]Consumer{{namedConsumer{}}, {namedConsumer{name: "a"}, namedConsumer{name: "a"}}, {nil}} {
		if _, err := NewWorker(pool, Config{}, nil, consumers...); !errors.Is(err, apperr.ErrInvalidInput) {
			t.Fatalf("NewWorker(%v) = %v, want ErrInvalidInput", consumers, err)
		}
	}
}

func TestDeliverReportsEachConsumer(t *testing.T) {
	w := &Worker{consumers: []Consumer{
		namedConsumer{name: "panicking"},
		namedConsumer{name: "broken", err: errors.New("index down")},
	}}
	failed, msg := w.deliver(context.Background(), &Event{})
	if len(failed) != 2 || failed[0] != "panicking" || failed[1] != "broken" || msg != "panicking: panic: handled; broken: index down" {
		t.Fatalf("deliver = %v %q", failed, msg)
	}
}
