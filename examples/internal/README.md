# Internal Examples

This directory contains comprehensive examples that test all features of the Braintrust Go SDK. These examples are primarily used for:

- **SDK development and validation** - Ensuring all features work correctly
- **Regression testing** - Catching breaking changes during development
- **Feature coverage** - Demonstrating every SDK capability

## Purpose

Unlike the customer-facing examples in the parent directory, these examples are **not optimized for learning**. They are "kitchen sink" examples that exercise many features at once to verify SDK functionality.

## Examples

### Provider Kitchen Sinks

Comprehensive examples testing all features for each AI provider:

- **[anthropic/](anthropic/)** - All Anthropic features (messages, tools, streaming, citations, thinking, vision)
- **[openai-v1/](openai-v1/)** - All OpenAI v1 features (chat, streaming, tools, vision)
- **[openai-v2/](openai-v2/)** - All OpenAI v2 features (Responses API, reasoning, conversations)
- **[genai/](genai/)** - All Gemini features (text, system instruction, multi-turn, thinking, streaming, functions, safety, JSON mode, multimodal)
- **[genkit/](genkit/)** - Genkit generation with manual middleware, config, and streaming coverage
- **[langchaingo/](langchaingo/)** - All LangChainGo features (simple, multi-turn, chains, tools, agents, retriever, streaming, system prompt, temperature, max tokens, prefill, stop sequences, long context, metadata)

### Specialized Testing

- **[autoinstrumentation/](autoinstrumentation/)** - Orchestrion tracing for multiple providers, including openai-go v3 and v4
- **[span-origin/](span-origin/)** - SDK and instrumentation provenance, explicit environment configuration, and preserved caller context.
- **[workflow-eval/](workflow-eval/)** - Durable workflow tasks/scorers, provider batching, polling, webhook completion, and Redis restart

- **[langchaingo-anthropic/](langchaingo-anthropic/)** - LangChainGo with Anthropic provider (uses forked langchaingo)
- **[functions/](functions/)** - Functions API usage (loading tasks/scorers with FunctionOpts)
- **[braintrust-json/](braintrust-json/)** - Braintrust API key discovery from environment or `.braintrust.json`
- **[openapi/](openapi/)** - Direct use of the public generated `openapi` client. Run `go run ./examples/internal/openapi` offline, or add `-live` with `BRAINTRUST_API_KEY` set to list/get a project without modifying data. Add `-automation-id "<id>"` with `-live` to fetch an existing project automation. For opt-in CRUD lifecycles, see the [public API client example](../api-client/).
- **[span-customizers/](span-customizers/)** - Completed-span export redaction using ordered customizer hooks; run `go run ./examples/internal/span-customizers/main.go` from the repository root with `BRAINTRUST_API_KEY` set.
- **[rewrite/](rewrite/)** - Manual tracing and evaluator API testing
- **[email-evals/](email-evals/)** - Realistic eval example with complex scoring
- **[eval-updates/](eval-updates/)** - Testing Update option for appending to experiments
- **[eval-runner/](eval-runner/)** - Remote evals under `bt eval --dev`, with model and prompt parameters
- **[temporal/](temporal/)** - Temporal workflow distributed tracing (worker + client)

## For Learning

If you're learning the Braintrust SDK, **start with the examples in the parent directory** (`../`). Those examples are concise, focused, and designed for customer education.
