package telemetry

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"testing"

	"go.opentelemetry.io/otel/sdk/trace"
)

func TestLogLine(t *testing.T) {
	var out bytes.Buffer
	log := slog.New(newHandler(&out)).With("service", "payment-service")
	ctx, span := trace.NewTracerProvider().Tracer("").Start(context.Background(), "test")

	payment := With(ctx, "payment_id", "p1")
	// Two attempts of one payment must not write into each other's list.
	first, second := With(payment, "attempt_id", "a1"), With(payment, "attempt_id", "a2")
	for want, ctx := range map[string]context.Context{"a1": first, "a2": second} {
		out.Reset()
		log.InfoContext(ctx, "sent")
		var line map[string]any
		if err := json.Unmarshal(out.Bytes(), &line); err != nil {
			t.Fatalf("%v: %s", err, &out)
		}
		if line["trace_id"] != span.SpanContext().TraceID().String() || line["service"] != "payment-service" || line["payment_id"] != "p1" || line["attempt_id"] != want {
			t.Errorf("want attempt %s, got %s", want, &out)
		}
	}
}
