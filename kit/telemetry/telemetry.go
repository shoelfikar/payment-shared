// Package telemetry sends traces to Jaeger and writes logs as JSON. A log line
// has the trace ID of the request that it belongs to.
package telemetry

import (
	"context"
	"io"
	"log/slog"
	"os"
	"slices"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	"go.opentelemetry.io/otel/sdk/trace"
	oteltrace "go.opentelemetry.io/otel/trace"
)

// Start sets up traces and logs for the whole process. Call stop before the
// process ends, or the last spans get lost. Spans go to
// OTEL_EXPORTER_OTLP_ENDPOINT, and stay in the process if that is empty.
func Start(ctx context.Context, service string) (stop func(), err error) {
	// The only other user of package log is log.Fatal.
	slog.SetLogLoggerLevel(slog.LevelError)
	slog.SetDefault(slog.New(newHandler(os.Stderr)).With("service", service))

	opts := []trace.TracerProviderOption{
		trace.WithResource(resource.NewSchemaless(attribute.String("service.name", service))),
	}
	if os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT") != "" {
		// This does not wait for Jaeger. Spans are dropped while it is down.
		exporter, err := otlptracegrpc.New(ctx)
		if err != nil {
			return nil, err
		}
		opts = append(opts, trace.WithBatcher(exporter))
	}
	provider := trace.NewTracerProvider(opts...)
	otel.SetTracerProvider(provider)
	otel.SetTextMapPropagator(propagation.TraceContext{})
	return func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if err := provider.Shutdown(ctx); err != nil {
			slog.Warn("cannot send the last spans", "error", err)
		}
	}, nil
}

type attrsKey struct{}

// With adds an ID, such as payment_id, to the current span and to all log lines
// written with the returned context. It must not be a secret or personal data.
func With(ctx context.Context, key, value string) context.Context {
	oteltrace.SpanFromContext(ctx).SetAttributes(attribute.String(key, value))
	attrs, _ := ctx.Value(attrsKey{}).([]slog.Attr)
	return context.WithValue(ctx, attrsKey{}, append(slices.Clip(attrs), slog.String(key, value)))
}

// handler adds what the context knows to each log line.
type handler struct{ slog.Handler }

func newHandler(w io.Writer) slog.Handler { return handler{slog.NewJSONHandler(w, nil)} }

func (h handler) Handle(ctx context.Context, r slog.Record) error {
	if span := oteltrace.SpanContextFromContext(ctx); span.IsValid() {
		r.AddAttrs(slog.String("trace_id", span.TraceID().String()), slog.String("span_id", span.SpanID().String()))
	}
	attrs, _ := ctx.Value(attrsKey{}).([]slog.Attr)
	r.AddAttrs(attrs...)
	return h.Handler.Handle(ctx, r)
}

func (h handler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return handler{h.Handler.WithAttrs(attrs)}
}

func (h handler) WithGroup(name string) slog.Handler { return handler{h.Handler.WithGroup(name)} }
