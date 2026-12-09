package trace

import (
	"context"
	"regexp"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

// Braintrust uses the trace ID as root_span_id, so a tracer provider built with
// TimeOrderedIDGenerator must emit trace IDs that start with the creation time,
// the UUIDv7 version nibble and the [89ab] marker, and valid random span IDs.
func TestTimeOrderedIDGeneratorTraceIDs(t *testing.T) {
	tp := sdktrace.NewTracerProvider(sdktrace.WithIDGenerator(TimeOrderedIDGenerator()))
	defer func() { _ = tp.Shutdown(context.Background()) }()

	before := time.Now().UnixMilli()
	_, span := tp.Tracer("time-ordered").Start(context.Background(), "root")
	after := time.Now().UnixMilli()
	span.End()

	sc := span.SpanContext()
	traceID := sc.TraceID().String()
	assert.Regexp(t, regexp.MustCompile(`^[0-9a-f]{12}7[89ab][0-9a-f]{18}$`), traceID)
	createdMs, err := strconv.ParseInt(traceID[:12], 16, 64)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, createdMs, before)
	assert.LessOrEqual(t, createdMs, after)
	assert.True(t, sc.SpanID().IsValid())
}

// TraceIDRatioBased reads the low 64 bits as uniformly random, so fixed bits
// there would make a 10% sampler drop every trace.
func TestTimeOrderedIDGeneratorKeepsRatioSamplingRate(t *testing.T) {
	tp := sdktrace.NewTracerProvider(
		sdktrace.WithIDGenerator(TimeOrderedIDGenerator()),
		sdktrace.WithSampler(sdktrace.TraceIDRatioBased(0.1)),
	)
	defer func() { _ = tp.Shutdown(context.Background()) }()

	const total = 20000
	sampled := 0
	tracer := tp.Tracer("time-ordered")
	for range total {
		_, span := tracer.Start(context.Background(), "root")
		if span.SpanContext().IsSampled() {
			sampled++
		}
		span.End()
	}
	assert.InDelta(t, 0.1, float64(sampled)/total, 0.02)
}
