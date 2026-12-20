package kafka

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
)

func TestRetry(t *testing.T) {
	t.Parallel()
	g := &ConsumerGroup{group: "test", backoff: []time.Duration{time.Millisecond}}
	t.Run("временный сбой повторяется до успеха", func(t *testing.T) {
		t.Parallel()
		calls := 0
		ok := g.retry(context.Background(), "commit", func() error {
			calls++
			if calls < 3 {
				return errors.New("broker unavailable")
			}
			return nil
		})
		if !ok || calls != 3 {
			t.Fatalf("ok=%v calls=%d, ожидается успех с третьей попытки", ok, calls)
		}
	})
	t.Run("закрытый клиент прекращает повторы", func(t *testing.T) {
		t.Parallel()
		calls := 0
		ok := g.retry(context.Background(), "commit", func() error { calls++; return kgo.ErrClientClosed })
		if ok || calls != 1 {
			t.Fatalf("ok=%v calls=%d, ожидается одна попытка", ok, calls)
		}
	})
	t.Run("отмена контекста прекращает повторы", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithCancel(context.Background())
		calls := 0
		ok := g.retry(ctx, "process", func() error { calls++; cancel(); return errors.New("db down") })
		if ok || calls != 1 {
			t.Fatalf("ok=%v calls=%d, ожидается остановка после отмены", ok, calls)
		}
	})
}
