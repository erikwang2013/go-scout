package scout

import (
	"testing"
	"time"
)

// The inline fallback must not hold q.mu while fn runs: a job that pushes
// another job would deadlock, and slow jobs would block dispatch and Stop.
func TestQueueInlineFallbackAllowsNestedPush(t *testing.T) {
	cases := []struct {
		name string
		q    *Queue
	}{
		{"enabled without workers", NewQueue(true)},
		{"disabled", NewQueue(false)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			done := make(chan error, 1)
			go func() {
				done <- c.q.PushNamed("outer", func() error {
					return c.q.PushNamed("inner", func() error { return nil })
				})
			}()
			select {
			case err := <-done:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("nested PushNamed deadlocked in inline fallback")
			}
		})
	}
}

func TestQueueStartStop(t *testing.T) {
	q := NewQueue(true)
	q.Start(2)
	ran := make(chan struct{}, 1)
	if err := q.Push(func() error { ran <- struct{}{}; return nil }); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ran:
	case <-time.After(2 * time.Second):
		t.Fatal("worker did not run queued job")
	}
	q.Stop()
	q.Stop() // idempotent
	if err := q.Push(func() error { return nil }); err != nil {
		t.Errorf("push after Stop must fall back inline: %v", err)
	}
}
