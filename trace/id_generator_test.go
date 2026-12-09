package trace

import (
	"context"
	"encoding/binary"
	"regexp"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

// Braintrust uses the trace ID as root_span_id, so a tracer provider built with
// UUIDv7IDGenerator must emit undashed UUIDv7 trace IDs that embed the creation
// time and valid random span IDs.
func TestUUIDv7IDGeneratorTraceIDs(t *testing.T) {
	tp := sdktrace.NewTracerProvider(sdktrace.WithIDGenerator(UUIDv7IDGenerator()))
	defer func() { _ = tp.Shutdown(context.Background()) }()

	before := time.Now().UnixMilli()
	_, span := tp.Tracer("uuidv7").Start(context.Background(), "root")
	after := time.Now().UnixMilli()
	span.End()

	sc := span.SpanContext()
	traceID := sc.TraceID().String()
	assert.Regexp(t, regexp.MustCompile(`^[0-9a-f]{12}7[0-9a-f]{3}[89ab][0-9a-f]{15}$`), traceID)
	createdMs, err := strconv.ParseInt(traceID[:12], 16, 64)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, createdMs, before)
	assert.LessOrEqual(t, createdMs, after)
	assert.True(t, sc.SpanID().IsValid())
}

// OpenTelemetry's ProbabilitySampler reads the rightmost 7 bytes of the trace
// ID as its randomness, so a 10% threshold must keep about 10% of UUIDv7 trace
// IDs.
func TestUUIDv7IDGeneratorKeepsRightmost56BitsUniform(t *testing.T) {
	generator := UUIDv7IDGenerator()
	const total = 20_000
	sampled := 0
	for range total {
		traceID, _ := generator.NewIDs(context.Background())
		if binary.BigEndian.Uint64(traceID[8:])&(1<<56-1) < (1<<56)/10 {
			sampled++
		}
	}
	assert.InDelta(t, 0.1, float64(sampled)/total, 0.02)
}
