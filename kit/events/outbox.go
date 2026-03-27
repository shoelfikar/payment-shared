package events

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

// Write puts e in the outbox. Relay sends it after tx commits. To keep the order
// of a key, tx must already hold the lock on the row that the key names.
func Write(ctx context.Context, tx pgx.Tx, e Event) error {
	// Kafka would refuse these forever, and they would hold up all later events.
	if e.ID == "" || !slices.Contains(topics, e.Topic) || len(e.Value) > 512<<10 {
		return fmt.Errorf("event %q for topic %q with %d bytes cannot be sent", e.ID, e.Topic, len(e.Value))
	}
	// The request ends before Relay runs, so the row remembers its trace.
	ctx, span := tracer.Start(ctx, "send "+e.Topic, trace.WithSpanKind(trace.SpanKindProducer))
	defer span.End()
	header := propagation.MapCarrier{}
	propagation.TraceContext{}.Inject(ctx, header)
	_, err := tx.Exec(ctx, `INSERT INTO outbox (event_id, topic, key, value, traceparent) VALUES ($1, $2, $3, $4, $5)`, e.ID, e.Topic, e.Key, e.Value, header[traceHeader])
	return err
}

// Relay sends the outbox to Kafka until ctx ends. Every instance may run it.
func Relay(ctx context.Context, db *pgxpool.Pool) error {
	k, err := connect(kgo.RecordDeliveryTimeout(30 * time.Second))
	if err != nil {
		return err
	}
	defer k.Close()
	createTopics(ctx, k)
	for {
		// The wait lets events gather, so one commit covers several.
		sleep(ctx, 50*time.Millisecond)
		if ctx.Err() != nil {
			return nil
		}
		if err := relay(ctx, db, k); err != nil && ctx.Err() == nil {
			slog.ErrorContext(ctx, "cannot send the outbox", "error", err)
			sleep(ctx, time.Second)
		}
	}
}

func relay(ctx context.Context, db *pgxpool.Pool, k *kgo.Client) error {
	var waiting bool
	if err := db.QueryRow(ctx, `SELECT EXISTS (SELECT FROM outbox)`).Scan(&waiting); err != nil || !waiting {
		return err
	}
	return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		// Two senders at once could change the order of events with one key.
		var alone bool
		if err := tx.QueryRow(ctx, `SELECT pg_try_advisory_xact_lock(hashtext('outbox'))`).Scan(&alone); err != nil || !alone {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT id, event_id, topic, key, value, traceparent FROM outbox ORDER BY id LIMIT 200`)
		if err != nil {
			return err
		}
		var ids []int64
		var records []*kgo.Record
		for rows.Next() {
			var id int64
			var e Event
			var parent string
			if err := rows.Scan(&id, &e.ID, &e.Topic, &e.Key, &e.Value, &parent); err != nil {
				return err
			}
			ids = append(ids, id)
			records = append(records, &kgo.Record{Topic: e.Topic, Key: []byte(e.Key), Value: e.Value, Headers: []kgo.RecordHeader{{Key: idHeader, Value: []byte(e.ID)}, {Key: traceHeader, Value: []byte(parent)}}})
		}
		if err := rows.Err(); err != nil {
			return err
		}
		if err := k.ProduceSync(ctx, records...).FirstErr(); err != nil {
			return err
		}
		// If the process dies here, the events are sent again.
		_, err = tx.Exec(ctx, `DELETE FROM outbox WHERE id = ANY($1)`, ids)
		return err
	})
}
