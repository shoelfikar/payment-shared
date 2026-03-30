// Package events sends and receives Kafka events. A sender writes an event to
// its outbox table in the transaction that causes it. A receiver notes the
// event in its inbox table in the transaction that applies it. Kafka may
// deliver an event several times, but it is applied once.
package events

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kerr"
	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel"
)

const (
	ProviderEvents = "provider.events.v1" // the key is reference_id
	PaymentEvents  = "payment.events.v1"  // the key is payment_id

	deadLetter  = ".dlq"
	idHeader    = "event_id"
	traceHeader = "traceparent"
)

var tracer = otel.Tracer("github.com/shoelfikar/payment-shared/kit/events")

var topics = []string{ProviderEvents, PaymentEvents}

// Event has an ID that stays the same when it is sent again. Events with the
// same key are applied in the order in which they were written.
type Event struct {
	ID, Topic, Key string
	Value          []byte
}

func connect(opts ...kgo.Opt) (*kgo.Client, error) {
	brokers := os.Getenv("KAFKA_BROKERS")
	if brokers == "" {
		return nil, errors.New("KAFKA_BROKERS is empty")
	}
	return kgo.NewClient(append(opts, kgo.SeedBrokers(strings.Split(brokers, ",")...))...)
}

// createTopics tries until Kafka answers, so a service can start without it.
func createTopics(ctx context.Context, k *kgo.Client) {
	var names []string
	for _, t := range topics {
		names = append(names, t, t+deadLetter)
	}
	for ctx.Err() == nil {
		res, err := kadm.NewClient(k).CreateTopics(ctx, 3, -1, nil, names...)
		for _, r := range res {
			if r.Err != nil && !errors.Is(r.Err, kerr.TopicAlreadyExists) {
				err = r.Err
			}
		}
		if err == nil {
			return
		}
		slog.WarnContext(ctx, "cannot create topics", "error", err)
		sleep(ctx, time.Second)
	}
}

func sleep(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}
