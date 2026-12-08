# Braintrust Go SDK

## Commands
- `make ci`: lint, `mod-verify`, release-prep dry run, tests, and build. Work is ready for review when it passes. CI also runs `make check-api-client-codegen`, which matters when you touch `openapi/` or `internal/genapi/`.
- `make test`: Run tests for the root module, every nested module, and `btx` with VCR replay
- `make lint`: Run golangci-lint
- `make fmt`: Format code
- `make test` includes `TestOrchestrionInjection`, which needs `orchestrion` on `PATH` (`mise install` provides it) and builds an instrumented binary per variant, so it is slow. For faster local runs pass `GO_TEST_FLAGS=-skip=TestOrchestrionInjection`, and run `make test-orchestrion` when you change an integration or an `orchestrion.yml`.
- `CONTRIBUTING.md` covers setup, re-recording every cassette, and OpenAPI client generation; `docs/PUBLISHING.md` covers releases and nested modules.

## Testing
- For bug fixes and new behavior, write the test first and confirm it fails before implementing: a test that never failed may not cover the change.
- Integration tests use real API requests recorded via VCR, because cassettes catch wire-format, header-scrubbing, and streaming-framing bugs that mocks hide. Use mocks, fake HTTP handlers, canned JSON responses, or stub SDK clients only when the real API cannot be recorded (e.g. non-deterministic binary protocols the cassette can't replay, or third-party services without a test account), and document in the test *why* VCR wasn't viable.
- Single test: `go test -v -run=TestName ./path/to/package`
- Record single cassette: `VCR_MODE=record go test -v -run=TestName ./path/to/package`
- VCR modes:
  - `VCR_MODE=replay` (default): Use recorded responses
  - `VCR_MODE=record`: Record new cassettes (needs API keys)
  - `VCR_MODE=off`: Hit live APIs (needs API keys)

## Examples
- Every new feature needs coverage in `examples/internal/`. These examples exercise features end to end against real APIs, which CI's replayed tests don't, so a feature without one hasn't been validated. Extend an existing per-integration example when the feature belongs to one (e.g. add an embeddings function to `examples/internal/openai-v2/main.go`), or create a new subdirectory when the feature stands alone.
- Run a single example: `go run examples/internal/<name>/main.go`
- Run all examples: `make examples`
