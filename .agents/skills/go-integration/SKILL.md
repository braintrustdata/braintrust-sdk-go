---
name: go-integration
description: Use when adding or extending an LLM provider or framework integration under trace/contrib/ (OpenAI-like or Anthropic-like SDKs, agent frameworks). Covers choosing an integration pattern, per-integration Go module setup, VCR-recorded tests (streaming/non-streaming/tokens), orchestrion auto-instrumentation, and examples.
---

# Writing Go SDK Integrations

## Reference Integrations

Study existing integrations as examples. Choose the pattern that matches your provider SDK's design:

| Pattern | Reference Implementation | Use When |
|---------|-------------------------|----------|
| **Middleware** | `trace/contrib/openai/` | SDK supports `option.WithMiddleware()` |
| **Middleware** | `trace/contrib/anthropic/` | SDK supports `option.WithMiddleware()` |
| **Middleware** | `trace/contrib/genkit/` | Framework exposes a `ModelMiddleware` / `ai.WithMiddleware` hook |
| **HTTP Wrapper** | `trace/contrib/genai/` | SDK accepts custom `*http.Client` |
| **HTTP Wrapper** | `trace/contrib/github.com/sashabaranov/go-openai/` | SDK accepts custom `*http.Client` |
| **Callback** | `trace/contrib/langchaingo/` | SDK has callback/handler interface |
| **Callback** | `trace/contrib/cloudwego/eino/` | Framework has a global `callbacks.Handler` + per-invocation hook |
| **Callback** | `trace/contrib/adk/` | Framework wires per-agent / per-tool callbacks on a config struct |

An integration should trace every provider SDK method that calls an LLM API (chat, streaming, embeddings, and so on), so read the provider library's documentation and source to list them before choosing a pattern.

## Integration Patterns

### Pattern 1: Middleware-Based
- **Reference**: `trace/contrib/openai/traceopenai.go`, `trace/contrib/anthropic/traceanthropic.go`
- **Key components**: `NewMiddleware()` function, `middlewareConfig` struct, URL router
- **Uses**: `trace/internal.Middleware()` helper with a router function
- **Endpoint tracers**: Separate files per endpoint (e.g., `chatcompletions.go`, `responses.go`, `messages.go`)
- **Framework-level variant**: `trace/contrib/genkit/tracegenkit.go` — wraps `ai.ModelFunc` instead of an HTTP middleware, but the shape (`NewMiddleware()` + config struct + options) is the same.

### Pattern 2: HTTP Client Wrapper
- **Reference**: `trace/contrib/genai/tracegenai.go`, `trace/contrib/github.com/sashabaranov/go-openai/traceopenai.go`
- **Key components**: `WrapClient()` / `Client()` function, custom `roundTripper` implementing `http.RoundTripper`
- **Intercepts**: Request/response at transport level

### Pattern 3: Callback-Based
- **Reference**: `trace/contrib/langchaingo/tracelangchaingo.go` (chain → llm → tool span stack)
- **Reference**: `trace/contrib/cloudwego/eino/traceeino.go` (global `callbacks.Handler` + per-invocation registration, streaming `wg`)
- **Reference**: `trace/contrib/adk/traceadk.go` (per-agent / per-model / per-tool callbacks keyed by session + invocation id)
- **Key components**: Handler / Callbacks struct implementing the framework's callback interface
- **Manages**: Span stack or session-keyed span map for nested calls (chain/agent → llm → tools)

## Endpoint-Specific Tracers

Follow the `internal.MiddlewareTracer` interface pattern:
- **Reference**: `trace/internal/middleware.go`
- **Example implementation**: `trace/contrib/anthropic/messages.go`

Key methods:
- `StartSpan()` - Parse request, start span, set input/metadata attributes
- `TagSpan()` - Parse response, set output/metrics attributes

## Streaming

For streaming responses, aggregate chunks and capture final usage:
- **Reference**: `trace/contrib/anthropic/messages.go` (streaming handling)
- **Reference**: `trace/contrib/openai/chatcompletions.go` (tool call aggregation)

## Required Components

Each integration lives in its own Go module under `trace/contrib/`, and it is complete when all of these exist. Order only matters for the generated steps: run `make generate` and `make mod-verify` after the files they read are in place.

- [ ] **Go module**: `trace/contrib/yourprovider/go.mod` (see [Module Setup](#module-setup) below)
- [ ] **Register module**: Add to `scripts/nested_modules.txt` and `go.work`
- [ ] **Core tracer**: `trace/contrib/yourprovider/traceyourprovider.go`
- [ ] **Endpoint parsers**: `trace/contrib/yourprovider/messages.go` (etc.)
- [ ] **Tests**: `trace/contrib/yourprovider/traceyourprovider_test.go`
- [ ] **VCR cassettes**: `trace/contrib/yourprovider/testdata/cassettes/`
- [ ] **Orchestrion config**: `trace/contrib/yourprovider/orchestrion.yml`
- [ ] **Orchestrion deps**: `trace/contrib/yourprovider/orchestrion.go`, even if the YAML template's imports appear already satisfied (see [Orchestrion Auto-Instrumentation](#orchestrion-auto-instrumentation) for why)
- [ ] **Update all package**: Add blank import to `trace/contrib/all/all.go` + add `require` and `replace` directives in `trace/contrib/all/go.mod`
- [ ] **Run generate**: `make generate` to regenerate `trace/contrib/all/orchestrion.yml` from the per-integration YAML files
- [ ] **Tidy all modules**: `make mod-verify` to ensure all go.mod/go.sum are consistent and the manifest matches
- [ ] **Customer example**: `examples/yourprovider/main.go` (nested paths are fine, e.g. `examples/cloudwego/eino/main.go`)
- [ ] **Internal example**: `examples/internal/yourprovider/main.go` (nested paths are fine, e.g. `examples/internal/cloudwego/eino/main.go`)

## Module Setup

Every integration is its own Go module. This keeps the root SDK dependency-free of provider SDKs — users only pull in what they need.

**Reference**: `trace/contrib/anthropic/go.mod`, `trace/contrib/openai/go.mod`

### 1. Create `go.mod`

```
module github.com/braintrustdata/braintrust-sdk-go/trace/contrib/yourprovider

go <same as the root go.mod>

toolchain <same as the root go.mod>

require (
    github.com/braintrustdata/braintrust-sdk-go v0.0.0
    github.com/yourprovider/sdk-go vX.Y.Z
    // ... other deps
)

// Required: point to repo root so local development works in go.work mode.
// The release pipeline pins v0.0.0 to the real version (e.g. v0.5.0) before
// tagging via `go mod edit` + `GOWORK=off go mod tidy`, so leave it to the pipeline.
replace github.com/braintrustdata/braintrust-sdk-go => ../../..
```

- Copy the `go` and `toolchain` lines from the root `go.mod`; `go_version_policy_test.go` fails when a nested module's `go` directive doesn't match the oldest Go version CI tests.
- Use `v0.0.0` when first creating the module. After the next release, the merged `go.mod` on `main` will carry the real pinned version — that is expected (see `docs/PUBLISHING.md`).
- The `replace` directive depth depends on nesting: `../../..` for `trace/contrib/yourprovider/`, `../../../..` for `trace/contrib/cloudwego/eino/`, etc.

### 2. Register the module

Add the repo-relative path to **both**:

- `scripts/nested_modules.txt` — one path per line (this drives the release pipeline)
- `go.work` — add a `use` entry so the workspace resolves the module locally

### 3. Update `trace/contrib/all`

Add a blank import in `trace/contrib/all/all.go` and update `trace/contrib/all/go.mod`:

```go
// In all.go
_ "github.com/braintrustdata/braintrust-sdk-go/trace/contrib/yourprovider"
```

```
// In trace/contrib/all/go.mod — add to the existing require() and replace() blocks.
// all/go.mod already lists every nested integration's require + replace; add yours
// in the same style. For nested paths, keep the full import path intact.
require github.com/braintrustdata/braintrust-sdk-go/trace/contrib/yourprovider v0.0.0
replace github.com/braintrustdata/braintrust-sdk-go/trace/contrib/yourprovider => ../yourprovider
// Nested example (see the existing cloudwego/eino entry):
// replace github.com/braintrustdata/braintrust-sdk-go/trace/contrib/cloudwego/eino => ../cloudwego/eino
```

### 4. Run `make mod-verify`

This tidies all modules (with `GOWORK=off` for nested ones) and runs `scripts/check_nested_modules.sh` to verify the manifest matches actual `go.mod` files.

## Test Coverage

1. Non-streaming requests (basic + attributes + metrics)
2. Streaming requests (full consumption)
3. Early stream termination (close without reading)
4. Error handling (network errors, API errors)
5. **All critical features**:
   - Tool/function calling (if supported) — verify `span_attributes.type = "tool"`, input args, output result
   - Agentic spans — if the SDK has a callback/handler system, implement span capture for tool calls and subagent invocations in addition to LLM calls
   - Images/vision (if supported)
   - System messages (if supported)
   - Multiple messages/chat history
   - Any provider-specific features (reasoning, caching, etc.)
6. Token usage edge cases (cached tokens, reasoning tokens)
7. Multiple APIs (if provider has multiple endpoints)

## Agentic Spans

Many LLM frameworks support multi-step agents with tool calling, subagent delegation, or graph-based orchestration. When the SDK has an event/callback system, capture all of these as spans:

- **Tool calls**: `span_attributes.type = "tool"`. Set `input` to the tool arguments, `output` to the result, and `metadata.name` to the tool name.
- **Subagents / nested agents**: If the framework emits a callback when one agent calls another, capture it as a child span. Use a descriptive span type (`"function"` or `"task"`) and include the subagent name.
- **Graph nodes / chains**: If the SDK wraps components (retrievers, embedders, rerankers) in a graph and fires per-node callbacks, capture them too using the appropriate span type.

**Key pattern**: Dispatch on the SDK's callback input/output type to determine what kind of span to create. Ignore types that don't map to a recognizable span type. See `trace/contrib/cloudwego/eino/traceeino.go` (uses `model.ConvCallbackInput` / `tool.ConvCallbackInput` and falls through to `return ctx` for unknown types) and `trace/contrib/adk/traceadk.go` (session + invocation-id keyed span map across `BeforeAgent`/`AfterAgent`/`BeforeModel`/`AfterModel`/`BeforeTool`/`AfterTool`).

**Internal example must cover**: at minimum one full agentic turn — model call → tool execution → model incorporating result — to verify the full span chain appears correctly in Braintrust. See `examples/internal/adk-parallel/main.go` and `examples/internal/cloudwego/eino/main.go`.

## VCR Testing

Integration tests record real HTTP against the live provider into a cassette that later runs in replay mode (AGENTS.md has the rule and when a mock is acceptable). For integrations, the test doubles to avoid include `httptest.NewServer` with canned JSON, stub SDK clients, and hand-crafted eventstream frames: they are faster to write but miss the wire-format and streaming-framing bugs that cassettes catch.

Use `internal/vcr` and `internal/oteltest` packages for HTTP recording/replay and span verification.

**References:**
- VCR package: `internal/vcr/vcr.go`
- OTel test helpers: `internal/oteltest/oteltest.go`
- Test setup pattern: `trace/contrib/openai/traceopenai_test.go` (`setUpTest` function)
- Test assertions: `trace/contrib/anthropic/traceanthropic_test.go`

**Key patterns:**
1. Create `setUpTest(t)` helper that returns client + exporter
2. Use `oteltest.Setup(t)` for tracer provider
3. Use `vcr.NewHTTPClient(t)` for VCR-wrapped HTTP client (cassette auto-named from `t.Name()`)
4. Use dummy API key in replay mode, require real key in record/off modes
5. Use `oteltest.NewTimer()` and `timer.Tick()` for timing assertions
6. Use `exporter.FlushOne()` or `exporter.Flush()` to get spans
7. Use span helper methods: `AssertNameIs()`, `AssertInTimeRange()`, `Metadata()`, `Metrics()`, `Input()`, `Output()`

**Cassette location:** `testdata/cassettes/<TestFunctionName>.yaml`

## Orchestrion Auto-Instrumentation

Orchestrion injects tracing at compile time, so users get an integration without code changes.

**References:**
- Middleware pattern (SDK option): `trace/contrib/openai/orchestrion.yml`, `trace/contrib/anthropic/orchestrion.yml`
- Middleware pattern (framework option append): `trace/contrib/genkit/orchestrion.yml`
- HTTP wrapper pattern: `trace/contrib/genai/orchestrion.yml`, `trace/contrib/github.com/sashabaranov/go-openai/orchestrion.yml`
- Callback pattern (append to `AppendGlobalHandlers`): `trace/contrib/cloudwego/eino/orchestrion.yml`
- Callback pattern (struct-literal wrap): `trace/contrib/adk/orchestrion.yml`
- Callback pattern (function-call arg append): `trace/contrib/langchaingo/orchestrion.yml`
- Dependency file: `trace/contrib/openai/orchestrion.go`, `trace/contrib/anthropic/orchestrion.go`
- Combined config: `trace/contrib/all/orchestrion.yml` (auto-generated — do not hand-edit)
- Generator source: `internal/genorchestrion/` (run via `make generate`)

**Files each integration ships:**
1. `orchestrion.yml` — Define join-points and advice. Pick the closest reference above.
2. `orchestrion.go` — Blank imports pulling every package referenced by `orchestrion.yml` templates into the module graph (e.g. `_ "github.com/openai/openai-go/option"`), because the injected code needs them at compile time. Add it even when those packages are already imported elsewhere in the integration, so the contract stays uniform and a later import change can't drop a template dependency. (`adk` and `langchaingo` don't have one yet.)
3. Blank import in `trace/contrib/all/all.go`.
4. Corresponding `require` + `replace` in `trace/contrib/all/go.mod`.
5. Run `make generate` to update the combined `trace/contrib/all/orchestrion.yml`, then `make mod-verify` to tidy go.mod/go.sum everywhere.

`make test-orchestrion` runs `TestOrchestrionInjection` (`trace/contrib/orchestrion_test.go`), which builds an orchestrion-instrumented consumer and checks that spans are created.

## Examples

**References:**
- Customer example pattern: `examples/openai/main.go`, `examples/anthropic/main.go`, `examples/genkit/main.go`, `examples/cloudwego/eino/main.go`, `examples/adk/main.go`
- Internal example pattern: `examples/internal/autoinstrumentation/main.go` (orchestrion end-to-end), `examples/internal/kitchensink/main.go` (multi-provider coverage), `examples/internal/genkit/main.go`, `examples/internal/cloudwego/eino/main.go`, `examples/internal/adk-parallel/main.go`
- Internal examples README: `examples/internal/README.md` — shows the "kitchen sink" convention per provider

**Customer example** (`examples/yourprovider/main.go`):
- Concise, shows basic usage with manual middleware
- Creates root span, makes API call, prints permalink

**Internal example** (`examples/internal/yourprovider/main.go`):
- Comprehensive feature coverage for end-to-end validation
- Covers non-streaming, streaming, tool calling (agentic turn), and multiple providers where available
- Skip sections gracefully when optional API keys are not set (e.g. `if key := os.Getenv("ANTHROPIC_API_KEY"); key != ""`)
- Read API keys from environment variables

Both kinds use the real provider SDK with real API keys, never mock models, stub implementations, or hardcoded responses: examples are where users and maintainers see the integration produce real spans in Braintrust. For callback-based integrations, use the real model implementation from the provider's extension library rather than a hand-rolled callback invoker.

## Running Tests

Integration modules are separate Go modules, so pass `-C <module-dir>` to run `go test` in the right module context. `make test` does this for every module, and the integration is done when `make ci` passes.

```bash
# Test a single nested module:
VCR_MODE=replay go test -C trace/contrib/yourprovider ./...

# Record cassettes for a single nested module:
VCR_MODE=record go test -C trace/contrib/yourprovider -v -run=TestName ./...
```

## Defensive Coding

Tracing must never break the user's API call: `trace/internal/middleware.go` logs span start/tag errors and still passes the request and response through. Tracers follow the same rule, so a parsing or marshaling failure is logged or recorded on the span, not returned to the caller. In practice:

- Nil checks before accessing nested fields
- Type assertions with ok checks: `if v, ok := m["key"].(string); ok { ... }`
- Error handling with proper span status
- JSON serialization safety (handle marshal errors)
- Graceful handling of missing/unexpected response fields

## Token Normalization

Normalize provider-specific token fields to standard Braintrust metric names.

**References:**
- OpenAI token parsing: `trace/contrib/openai/chatcompletions.go` (`parseUsageTokens`)
- Anthropic token parsing: `trace/contrib/anthropic/messages.go` (`parseUsageTokens`)
- Token parsing tests: `trace/contrib/openai/traceopenai_test.go` (`TestParseUsageTokens`)

**Standard metric names:**
- `prompt_tokens` - Input tokens (from `input_tokens` or `prompt_tokens`)
- `completion_tokens` - Output tokens (from `output_tokens` or `completion_tokens`)
- `tokens` - Total tokens
- `prompt_cached_tokens` - Cache read tokens
- `prompt_cache_creation_tokens` - Cache write tokens
- `completion_reasoning_tokens` - Reasoning tokens
- `time_to_first_token` - Streaming latency (seconds)

## Span Attributes

Set these standard Braintrust attributes:

| Attribute | Description |
|-----------|-------------|
| `braintrust.input_json` | Request input (messages array) |
| `braintrust.output_json` | Response output (content) |
| `braintrust.metadata` | Provider, model, parameters |
| `braintrust.metrics` | Token counts, timing |
| `braintrust.span_attributes` | Span type info |

## Reference Files

- Integrations (one Go module each): the paths in `scripts/nested_modules.txt`, except the `trace/contrib/all` meta-module
- Module manifests: `trace/contrib/*/go.mod`
- Tests: `trace/contrib/*/trace*_test.go` (also `context_test.go`, `nested_test.go`, `integration_test.go`, `golden_test.go` in some integrations)
- Shared middleware helper: `trace/internal/middleware.go`, `trace/internal/utils.go`
- Test helpers: `internal/oteltest/oteltest.go`, `internal/vcr/vcr.go`
- Customer examples: `examples/<provider>/main.go` (e.g. `examples/openai/main.go`, `examples/cloudwego/eino/main.go`)
- Internal examples: `examples/internal/*/main.go` (see `examples/internal/README.md`)
- Orchestrion per-integration: `trace/contrib/*/orchestrion.yml` + `trace/contrib/*/orchestrion.go`
- Orchestrion combined (generated): `trace/contrib/all/orchestrion.yml`
- Orchestrion generator: `internal/genorchestrion/` (invoked by `make generate`)
- All-integrations meta-module: `trace/contrib/all/all.go`, `trace/contrib/all/go.mod`
- Workspace: `go.work`
- Nested module registry: `scripts/nested_modules.txt`, verified by `scripts/check_nested_modules.sh`
- Manual-instrumentation guide (user-facing): `trace/contrib/README.md`
- Release docs: `docs/PUBLISHING.md` (explains the v0.0.0 → real-version pin flow)
