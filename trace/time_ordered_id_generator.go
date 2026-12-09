package trace

import (
	"context"
	"encoding/binary"
	"math/rand/v2"

	"github.com/google/uuid"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	oteltrace "go.opentelemetry.io/otel/trace"
)

// TimeOrderedIDGenerator returns an OpenTelemetry ID generator whose trace IDs
// sort by creation time. Braintrust uses the trace ID as the trace's
// root_span_id.
//
// The high 64 bits follow the UUIDv7 layout: a 48-bit Unix millisecond
// timestamp, the version nibble 7, the marker bits 10 and 10 more bits, so the
// hex form matches ^[0-9a-f]{12}7[89ab]. The low 64 bits are fully
// random and deliberately omit the UUID variant bits, because
// sdktrace.TraceIDRatioBased and W3C Trace Context read them as uniformly
// random. Span IDs stay random.
//
// Pass it when creating the tracer provider:
//
//	tp := sdktrace.NewTracerProvider(sdktrace.WithIDGenerator(trace.TimeOrderedIDGenerator()))
func TimeOrderedIDGenerator() sdktrace.IDGenerator {
	return timeOrderedIDGenerator{}
}

type timeOrderedIDGenerator struct{}

func (timeOrderedIDGenerator) NewIDs(context.Context) (oteltrace.TraceID, oteltrace.SpanID) {
	traceID := oteltrace.TraceID(uuid.Must(uuid.NewV7()))
	traceID[6] = traceID[6]&0xf3 | 0x08
	binary.BigEndian.PutUint64(traceID[8:], rand.Uint64())
	return traceID, newRandomSpanID()
}

func (timeOrderedIDGenerator) NewSpanID(context.Context, oteltrace.TraceID) oteltrace.SpanID {
	return newRandomSpanID()
}

func newRandomSpanID() oteltrace.SpanID {
	var id oteltrace.SpanID
	for !id.IsValid() {
		binary.BigEndian.PutUint64(id[:], rand.Uint64())
	}
	return id
}
