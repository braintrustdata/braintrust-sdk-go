[![Braintrust](./braintrust-logo.svg)](https://www.braintrust.dev/)

# Braintrust Go SDK

[![Go Reference](https://pkg.go.dev/badge/github.com/braintrustdata/braintrust-sdk-go.svg)](https://pkg.go.dev/github.com/braintrustdata/braintrust-sdk-go)
![Beta](https://img.shields.io/badge/status-beta-yellow)

## Overview

This library provides tools for **evaluating** and **tracing** AI applications in [Braintrust](https://www.braintrust.dev). Use it to:

- **Evaluate** your AI models with custom test cases and scoring functions
- **Trace** LLM calls and monitor AI application performance with OpenTelemetry
- **Integrate** seamlessly with OpenAI, Anthropic, Google Gemini, Genkit, ADK, CloudWeGo Eino, LangChainGo, and other LLM providers

This SDK is currently in BETA status and APIs may change.

## Installation

```bash
go get github.com/braintrustdata/braintrust-sdk-go

export BRAINTRUST_API_KEY="your-api-key"  # Get from https://www.braintrust.dev/app/settings
```

Each tracing integration is published as its own Go module. Install only the ones you need:

```bash
go get github.com/braintrustdata/braintrust-sdk-go/trace/contrib/openai       # OpenAI (openai-go)
go get github.com/braintrustdata/braintrust-sdk-go/trace/contrib/anthropic     # Anthropic
go get github.com/braintrustdata/braintrust-sdk-go/trace/contrib/genai         # Google GenAI
go get github.com/braintrustdata/braintrust-sdk-go/trace/contrib/genkit        # Firebase Genkit
go get github.com/braintrustdata/braintrust-sdk-go/trace/contrib/adk           # Google ADK
go get github.com/braintrustdata/braintrust-sdk-go/trace/contrib/cloudwego/eino # CloudWeGo Eino
go get github.com/braintrustdata/braintrust-sdk-go/trace/contrib/langchaingo   # LangChainGo
go get github.com/braintrustdata/braintrust-sdk-go/trace/contrib/github.com/sashabaranov/go-openai # sashabaranov/go-openai
go get github.com/braintrustdata/braintrust-sdk-go/trace/contrib/bedrockruntime # AWS Bedrock Runtime
go get github.com/braintrustdata/braintrust-sdk-go/trace/contrib/a2a          # A2A protocol
```

Or install all integrations at once with the meta-module:

```bash
go get github.com/braintrustdata/braintrust-sdk-go/trace/contrib/all
```

## Instrumentation

Trace LLM calls with **automatic** or **manual** instrumentation.

### Automatic Instrumentation

Use [Orchestrion](https://github.com/DataDog/orchestrion) to automatically inject tracing at compile time—no code changes required.

**1. Install orchestrion:**
```bash
go install github.com/DataDog/orchestrion@v1.14.0
```

**2. Create `orchestrion.tool.go` in your project root:**
```go
//go:build tools

package main

import (
    _ "github.com/DataDog/orchestrion"
    _ "github.com/braintrustdata/braintrust-sdk-go/trace/contrib/all" // Dedicated meta-module for all Braintrust LLM integrations
)
```

Or import only the integrations you need:
```go
import (
    _ "github.com/DataDog/orchestrion"
    _ "github.com/braintrustdata/braintrust-sdk-go/trace/contrib/openai"    // OpenAI (openai-go)
    _ "github.com/braintrustdata/braintrust-sdk-go/trace/contrib/anthropic" // Anthropic
    _ "github.com/braintrustdata/braintrust-sdk-go/trace/contrib/genai"     // Google GenAI
    _ "github.com/braintrustdata/braintrust-sdk-go/trace/contrib/genkit"    // Firebase Genkit
    _ "github.com/braintrustdata/braintrust-sdk-go/trace/contrib/adk"       // Google ADK
    _ "github.com/braintrustdata/braintrust-sdk-go/trace/contrib/cloudwego/eino" // CloudWeGo Eino
    _ "github.com/braintrustdata/braintrust-sdk-go/trace/contrib/langchaingo" // LangChainGo
    _ "github.com/braintrustdata/braintrust-sdk-go/trace/contrib/github.com/sashabaranov/go-openai" // sashabaranov/go-openai
    _ "github.com/braintrustdata/braintrust-sdk-go/trace/contrib/bedrockruntime" // AWS Bedrock Runtime
    _ "github.com/braintrustdata/braintrust-sdk-go/trace/contrib/a2a" // A2A protocol
)
```

**3. Build with orchestrion:**
```bash
# Build with orchestrion
orchestrion go build ./...

# Or configure GOFLAGS to use orchestrion automatically
export GOFLAGS="-toolexec='orchestrion toolexec'"
go build ./...
```

**4. Initialize OpenTelemetry and Braintrust in your application:**
```go
import (
    "context"
    "log"

    "go.opentelemetry.io/otel"
    "go.opentelemetry.io/otel/sdk/trace"
    "github.com/braintrustdata/braintrust-sdk-go"
    bttrace "github.com/braintrustdata/braintrust-sdk-go/trace"
)

func main() {
    ctx := context.Background()

    // Set up OpenTelemetry tracer with time-ordered root span IDs
    tp := trace.NewTracerProvider(trace.WithIDGenerator(bttrace.UUIDv7IDGenerator()))
    defer tp.Shutdown(ctx)
    otel.SetTracerProvider(tp)

    // Initialize Braintrust (registers the exporter)
    _, err := braintrust.New(tp, braintrust.WithProject("my-project"))
    if err != nil {
        log.Fatal(err)
    }

    // Your LLM calls are now automatically traced
}
```

That's it! Your LLM client calls are now automatically traced. No middleware or wrapper code needed in your application.

For the official OpenAI Go SDK, Orchestrion adds tracing middleware to `openai.NewClient` in v1, v2, v3, and v4. See the [auto-instrumentation example](./examples/internal/autoinstrumentation) for v3 and v4.

### Manual Instrumentation

If you prefer explicit control, you can add tracing middleware manually to your LLM clients. See the [Manual Instrumentation Guide](./trace/contrib/README.md) for detailed examples with OpenAI, Anthropic, Google Gemini, and other providers.

### Span customizers

Register ordered, synchronous export hooks with `braintrust.WithSpanCustomizers`.
Each `config.SpanCustomizer` has an optional `OnSpanExport` hook; an omitted hook
is a no-op. Hooks receive completed OpenTelemetry `sdktrace.ReadOnlySpan` export
snapshots, not live spans or provider responses. Embed the snapshot and override
the fields you want to export, for example:

```go
package main

import (
    "context"
    "log"

    braintrust "github.com/braintrustdata/braintrust-sdk-go"
    "github.com/braintrustdata/braintrust-sdk-go/config"
    "go.opentelemetry.io/otel/attribute"
    sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

type redactedSpan struct {
    sdktrace.ReadOnlySpan
    attrs []attribute.KeyValue
}

func (s redactedSpan) Attributes() []attribute.KeyValue { return s.attrs }

func redact(span sdktrace.ReadOnlySpan) (sdktrace.ReadOnlySpan, error) {
    attrs := make([]attribute.KeyValue, 0, len(span.Attributes()))
    for _, attr := range span.Attributes() {
        if attr.Key != "braintrust.input_json" && attr.Key != "braintrust.output_json" {
            attrs = append(attrs, attr)
        }
    }
    return redactedSpan{ReadOnlySpan: span, attrs: attrs}, nil
}

func main() {
    tp := sdktrace.NewTracerProvider()
    defer tp.Shutdown(context.Background())
    client, err := braintrust.New(tp,
        braintrust.WithSpanCustomizers(config.SpanCustomizer{OnSpanExport: redact}),
    )
    if err != nil {
        log.Fatal(err)
    }
    _, span := client.Tracer("example").Start(context.Background(), "redacted")
    span.SetAttributes(attribute.String("braintrust.input_json", `"private"`))
    span.End()
}
```

- Repeated options append in execution order. Each hook receives its predecessor's
  result. Registration copies the list and hook functions; exporter construction
  takes another snapshot. Changes to caller-owned slices do not change existing
  exporters. Mutable state captured by callbacks is still your responsibility.
  There is no environment-variable registration.
- Hooks apply to **all spans reaching the Braintrust exporter**, including manual
  and instrumented spans, after filtering and span-origin metadata, but before
  automatic attachment conversion/uploads and OTLP serialization. Customizers see
  inline attachment data; removing or redacting it prevents its upload.
  Customization finishes for the entire batch before attachment processing begins.
  Only attachments remaining on successfully customized spans are processed;
  stripped hook-failure records upload no attachments. This also applies with lazy
  authentication or a custom exporter.
  Other span processors and application-visible values are unchanged. Separately
  enabled trace-console logging is not customized.
- Return the original snapshot or a valid replacement. Replacements are not merged;
  retain all fields you want to export. Returning `nil` (including a typed nil)
  is an error, not a way to drop spans. Attribute removal removes it from this
  completed export, not from any data previously exported.
- The trace ID, span ID, parent trace ID, and parent span ID must remain identical,
  including zero/invalid IDs for root spans. They are checked after **each** hook.
  Context flags and trace state are not protected IDs. Routing attributes such as
  `braintrust.parent` may be changed.
- Errors, panics, nil results, or changed IDs **fail closed for the affected span**:
  later hooks stop for that span and its content is stripped. The stripped record
  retains the original IDs, timestamps, protocol flags, and `braintrust.parent`
  routing; `braintrust.context_json` is replaced with `{"customizer_error":true}`.
  The stripped record and unrelated spans continue through export. Hook failures
  do not themselves cause an export or `ForceFlush` error, so a successful flush
  does not imply every hook succeeded or that no data was exported.
  Failures are logged at most once per process, without hook error/panic text or
  payloads. Original content is never exported as a fallback, and the caller's
  batch is not mutated. External side effects performed by hooks are not rolled back.
- Hooks run synchronously on the export path, often on a background goroutine.
  Keep them fast, avoid blocking I/O, and make shared state concurrency-safe.
  Do not retain or asynchronously mutate the supplied or returned span.
  Submitting the batch to the exporter again runs hooks again; retries inside
  the OTLP transport reuse the already transformed payload. With no hooks,
  export skips customization and still performs configured attachment processing.
- With the built-in uploader, a temporarily full upload queue briefly delays
  export, within part of the exporter's timeout, while waiting for capacity.
  If capacity does not free up in time, the span is exported with its
  (customized) attachment data inline rather than dropped, and none of that
  span's attachments are uploaded. Uploader failure or shutdown also falls back
  to inline data.

Run the [complete redaction example](./examples/internal/span-customizers/main.go)
with `BRAINTRUST_API_KEY` set:

```bash
go run ./examples/internal/span-customizers/main.go
```

The example prints Braintrust links for a redacted span and a stripped failure
record. The redacted span's input is `"[redacted]"`, its output is absent, and its
`redacted` attribute is `true`. The failure record has its content stripped and
`context.customizer_error` set to `true`; it does not prevent the redacted span
from being exported.

## Evaluations

Run [evals](https://docs.braintrust.dev/evaluate) with custom test cases and scoring functions.

### Define and run

Define an eval once with its task and scorers, then run it against any dataset:

```go
package main

import (
    "context"
    "log"

    "go.opentelemetry.io/otel"
    "go.opentelemetry.io/otel/sdk/trace"

    "github.com/braintrustdata/braintrust-sdk-go"
    "github.com/braintrustdata/braintrust-sdk-go/eval"
)

func main() {
    ctx := context.Background()

    // Set up OpenTelemetry tracer
    tp := trace.NewTracerProvider()
    defer tp.Shutdown(ctx)
    otel.SetTracerProvider(tp)

    // Initialize Braintrust
    client, err := braintrust.New(tp)
    if err != nil {
        log.Fatal(err)
    }

    // Create an eval
    e := braintrust.NewEval(client, &eval.Eval[string, string]{
        Name: "greeting-experiment",
        Task: eval.T(func(ctx context.Context, input string) (string, error) {
            return "Hello " + input, nil
        }),
        Scorers: []eval.Scorer[string, string]{
            eval.NewScorer("exact_match", func(ctx context.Context, r eval.TaskResult[string, string]) (eval.Scores, error) {
                score := 0.0
                if r.Expected == r.Output {
                    score = 1.0
                }
                return eval.S(score), nil
            }),
        },
    })

    // Run against a dataset
    _, err = e.Run(ctx, eval.RunOpts[string, string]{
        Dataset: eval.NewDataset([]eval.Case[string, string]{
            {Input: "World", Expected: "Hello World"},
            {Input: "Alice", Expected: "Hello Alice"},
        }),
    })
    if err != nil {
        log.Fatal(err)
    }
}
```

## Examples

Complete working examples are available in [`examples/`](./examples/):

**Getting Started:**
- **[openai](./examples/openai/main.go)** - OpenAI tracing
- **[anthropic](./examples/anthropic/main.go)** - Anthropic tracing
- **[genai](./examples/genai/main.go)** - Google Gemini tracing
- **[genkit](./examples/genkit/main.go)** - Firebase Genkit middleware tracing
- **[api-client](./examples/api-client/main.go)** - Generated REST client: read-only browsing, with opt-in dataset-row and paused project-automation CRUD

**Evaluations:**
- **[evals](./examples/evals/evals.go)** - Evaluations with custom scorers
- **[datasets](./examples/datasets/main.go)** - Run evals against downloaded datasets
- **[dataset-api](./examples/dataset-api/main.go)** - Create datasets, use prompts, run evals
- **[scorers](./examples/scorers/scorers.go)** - Custom scoring with online and code-based scorers

**Alternative Providers & Libraries:**
- **[sashabaranov-openai](./examples/sashabaranov-openai/main.go)** - sashabaranov/go-openai tracing
- **[openrouter](./examples/openrouter/main.go)** - OpenRouter tracing
- **[langchaingo](./examples/langchaingo/main.go)** - LangChainGo integration
- **[adk](./examples/adk/main.go)** - Google ADK agent tracing
- **[cloudwego/eino](./examples/cloudwego/eino/main.go)** - CloudWeGo Eino integration

**Advanced:**
- **[manual-llm-logging](./examples/manual-llm-logging/main.go)** - Manually log LLM calls
- **[attachments](./examples/attachments/main.go)** - Include images and files in traces
- **[prompts](./examples/prompts/main.go)** - Render a prompt locally and call the model yourself, or invoke it server-side
- **[distributed-tracing](./examples/distributed-tracing/main.go)** - W3C baggage propagation across services
- **[otel](./examples/otel/main.go)** - Add Braintrust to existing OpenTelemetry setup

## Features

- **Evaluations** - Systematic testing with custom scoring functions
- **Tracing** - Automatic instrumentation for major LLM providers
- **Prompts** - Load Braintrust prompts, render them locally, and call any LLM client
- **Datasets** - Manage and version evaluation datasets
- **Experiments** - Track versions and configurations
- **Observability** - Monitor AI applications in production

## Documentation

- [Braintrust Documentation](https://docs.braintrust.dev)
- [API Reference](https://pkg.go.dev/github.com/braintrustdata/braintrust-sdk-go)
- [HTTP API client guide](./docs/api-client.md) - Public generated client, configuration, models, and a runnable example

## Contributing

See [CONTRIBUTING.md](./CONTRIBUTING.md) for development setup and contribution guidelines.

## License

Apache License 2.0. See [LICENSE](./LICENSE) for details.
