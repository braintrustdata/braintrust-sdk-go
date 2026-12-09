package trace

import (
	"context"
	"encoding/binary"
	"math/rand/v2"

	"github.com/google/uuid"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	oteltrace "go.opentelemetry.io/otel/trace"
)

// UUIDv7IDGenerator returns an OpenTelemetry ID generator whose trace IDs are
// RFC 9562 UUIDv7 values. Braintrust uses the trace ID as the trace's
// root_span_id, so UUIDv7 makes traces sort by creation time while staying
// valid W3C trace IDs. Span IDs stay random.
//
// Pass it when creating the tracer provider:
//
//	tp := sdktrace.NewTracerProvider(sdktrace.WithIDGenerator(trace.UUIDv7IDGenerator()))
func UUIDv7IDGenerator() sdktrace.IDGenerator {
	return uuidv7IDGenerator{}
}

type uuidv7IDGenerator struct{}

func (uuidv7IDGenerator) NewIDs(context.Context) (oteltrace.TraceID, oteltrace.SpanID) {
	return oteltrace.TraceID(uuid.Must(uuid.NewV7())), newRandomSpanID()
}

func (uuidv7IDGenerator) NewSpanID(context.Context, oteltrace.TraceID) oteltrace.SpanID {
	return newRandomSpanID()
}

func newRandomSpanID() oteltrace.SpanID {
	var id oteltrace.SpanID
	for !id.IsValid() {
		binary.BigEndian.PutUint64(id[:], rand.Uint64())
	}
	return id
}
