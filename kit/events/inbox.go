package events

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/twmb/franz-go/pkg/kgo"
	otelcodes "go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/shoelfikar/payment-shared/kit/telemetry"
)

const (
	maxTries = 5
	// firstWait doubles after each try, so an event fails after 3 seconds.
	firstWait = 200 * time.Millisecond
	// tryTimeout keeps a call that never answers from stopping the queue.
	tryTimeout = 30 * time.Second
)

// Handler reads an event and may call other services. The function that it
// returns changes the database, and runs only if the event is new. It may be
// nil when there is nothing to change. An error with the gRPC code Unavailable
// holds the queue until the service is back, so do not use it for a provider.
type Handler func(ctx context.Context, e Event) (apply func(tx pgx.Tx) error, err error)

// Consume handles the events of a topic until ctx ends. Different keys are
// handled at the same time. An event that keeps failing goes to the topic with
// .dlq behind its name, and the next events continue.
func Consume(ctx context.Context, db *pgxpool.Pool, group, topic string, handle Handler) error {
	k, err := connect(
		kgo.ConsumerGroup(group),
		kgo.ConsumeTopics(topic),
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
		kgo.DisableAutoCommit(),
		// After a crash, the next instance waits this long for the old one.
		kgo.SessionTimeout(10*time.Second),
		// A long queue must fit in the memory of a small container.
		kgo.FetchMaxBytes(1<<20),
	)
	if err != nil {
		return err
	}
	defer k.Close()
	createTopics(ctx, k)
	c := consumer{db: db, kafka: k, handle: handle}
	for {
		fetches := k.PollRecords(ctx, 500)
		if ctx.Err() != nil {
			return nil
		}
		fetches.EachError(func(topic string, _ int32, err error) {
			slog.ErrorContext(ctx, "cannot read events", "topic", topic, "error", err)
		})
		keys := map[string][]*kgo.Record{}
		fetches.EachRecord(func(r *kgo.Record) { keys[string(r.Key)] = append(keys[string(r.Key)], r) })
		var wg sync.WaitGroup
		slots := make(chan struct{}, 16)
		for _, records := range keys {
			slots <- struct{}{}
			wg.Go(func() {
				defer func() { <-slots }()
				for _, r := range records {
					c.process(ctx, r)
				}
			})
		}
		wg.Wait()
		// Some events may be unfinished. Kafka sends them again later.
		if ctx.Err() != nil {
			return nil
		}
		if err := k.CommitRecords(ctx, fetches.Records()...); err != nil && ctx.Err() == nil {
			slog.WarnContext(ctx, "cannot commit offsets, these events will come again", "error", err)
		}
	}
}

type consumer struct {
	db     *pgxpool.Pool
	kafka  *kgo.Client
	handle Handler
}

// process returns when r is applied, is in the dead letter topic, or ctx ends.
func (c consumer) process(ctx context.Context, r *kgo.Record) {
	ctx = propagation.TraceContext{}.Extract(ctx, propagation.MapCarrier{traceHeader: header(r, traceHeader)})
	ctx, span := tracer.Start(ctx, "process "+r.Topic, trace.WithSpanKind(trace.SpanKindConsumer))
	defer span.End()
	ctx = telemetry.With(ctx, "event_id", header(r, idHeader))
	wait := firstWait
	for try := 1; ctx.Err() == nil; {
		err := c.once(ctx, r)
		if err == nil || ctx.Err() != nil {
			return
		}
		span.RecordError(err)
		log := slog.With("topic", r.Topic, "partition", r.Partition, "offset", r.Offset, "error", err)
		// While our database or another service is down every event fails, and
		// none of them is broken.
		if status.Code(err) == codes.Unavailable || c.db.Ping(ctx) != nil {
			log.WarnContext(ctx, "database or service is down, waiting")
			sleep(ctx, time.Second)
			continue
		}
		if try == maxTries {
			log.ErrorContext(ctx, "event goes to the dead letter topic")
			span.SetStatus(otelcodes.Error, "dead letter")
			c.bury(ctx, r, err)
			return
		}
		log.WarnContext(ctx, "event failed, trying again", "try", try)
		sleep(ctx, wait)
		wait *= 2
		try++
	}
}

func (c consumer) once(ctx context.Context, r *kgo.Record) (err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("panic: %v", p)
		}
	}()
	ctx, cancel := context.WithTimeout(ctx, tryTimeout)
	defer cancel()
	e := Event{ID: header(r, idHeader), Topic: r.Topic, Key: string(r.Key), Value: r.Value}
	if e.ID == "" {
		return errors.New("event has no ID")
	}
	apply, err := c.handle(ctx, e)
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, c.db, func(tx pgx.Tx) error {
		// shortcut: rows stay forever, delete the ones older than the Kafka
		// retention when the table gets large
		tag, err := tx.Exec(ctx, `INSERT INTO inbox (event_id) VALUES ($1) ON CONFLICT DO NOTHING`, e.ID)
		if err != nil || tag.RowsAffected() == 0 || apply == nil {
			return err
		}
		return apply(tx)
	})
}

func header(r *kgo.Record, key string) string {
	for _, h := range r.Headers {
		if h.Key == key {
			return string(h.Value)
		}
	}
	return ""
}

// bury copies r to the dead letter topic. It does not give up, because the
// offset is committed afterwards.
func (c consumer) bury(ctx context.Context, r *kgo.Record, cause error) {
	dead := &kgo.Record{Topic: r.Topic + deadLetter, Key: r.Key, Value: r.Value, Headers: append(slices.Clone(r.Headers),
		kgo.RecordHeader{Key: "error", Value: []byte(cause.Error())},
		kgo.RecordHeader{Key: "source", Value: fmt.Appendf(nil, "%s/%d/%d", r.Topic, r.Partition, r.Offset)})}
	for ctx.Err() == nil {
		err := c.kafka.ProduceSync(ctx, dead).FirstErr()
		if err == nil {
			return
		}
		slog.ErrorContext(ctx, "cannot write to the dead letter topic", "error", err)
		sleep(ctx, time.Second)
	}
}
