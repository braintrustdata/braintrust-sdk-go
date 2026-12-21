package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"testing"

	"github.com/a2aproject/a2a-go/a2a"
	"github.com/a2aproject/a2a-go/a2aclient"
	"github.com/a2aproject/a2a-go/a2asrv"
	"github.com/a2aproject/a2a-go/a2asrv/eventqueue"
	"github.com/anthropics/anthropic-sdk-go"
	anthropicoption "github.com/anthropics/anthropic-sdk-go/option"
	anthropicv2 "github.com/anthropics/anthropic-sdk-go/v2"
	anthropicv2option "github.com/anthropics/anthropic-sdk-go/v2/option"
	"github.com/firebase/genkit/go/ai"
	"github.com/firebase/genkit/go/genkit"
	compatopenai "github.com/firebase/genkit/go/plugins/compat_oai/openai"
	"github.com/openai/openai-go"
	openaioption "github.com/openai/openai-go/option"
	openaiv2 "github.com/openai/openai-go/v2"
	openaiv2option "github.com/openai/openai-go/v2/option"
	openaiv3 "github.com/openai/openai-go/v3"
	openaiv3option "github.com/openai/openai-go/v3/option"
	openaiv4 "github.com/openai/openai-go/v4"
	openaiv4option "github.com/openai/openai-go/v4/option"
	sashabaranovopenai "github.com/sashabaranov/go-openai"
	"github.com/stretchr/testify/require"
	"github.com/tmc/langchaingo/llms"
	langchainopenai "github.com/tmc/langchaingo/llms/openai"
	"go.opentelemetry.io/otel"
	"google.golang.org/adk/agent"
	"google.golang.org/adk/agent/llmagent"
	"google.golang.org/adk/model/gemini"
	"google.golang.org/adk/runner"
	"google.golang.org/adk/session"
	"google.golang.org/genai"

	"github.com/braintrustdata/braintrust-sdk-go/internal/oteltest"
	"github.com/braintrustdata/braintrust-sdk-go/internal/vcr"
)

// TestADK verifies both callback injection and context propagation to the genai
// HTTP middleware, without installing either integration manually.
func TestADK(t *testing.T) {
	exporter := setupOtel(t)
	ctx, outer := otel.Tracer("test").Start(t.Context(), "caller")
	defer outer.End()
	apiKey := providerAPIKey(t, "GOOGLE_API_KEY")
	llm, err := gemini.NewModel(ctx, "gemini-2.5-flash", &genai.ClientConfig{
		APIKey: apiKey, Backend: genai.BackendGeminiAPI, HTTPClient: vcr.NewHTTPClient(t),
	})
	require.NoError(t, err)
	a, err := llmagent.New(llmagent.Config{
		Name: "greeter", Model: llm, Instruction: "Reply with one short greeting.",
		GenerateContentConfig: &genai.GenerateContentConfig{
			MaxOutputTokens: 100,
			ThinkingConfig:  &genai.ThinkingConfig{ThinkingBudget: genai.Ptr(int32(0))},
		},
	})
	require.NoError(t, err)
	svc := session.InMemoryService()
	_, err = svc.Create(ctx, &session.CreateRequest{AppName: "test", UserID: "user", SessionID: "session"})
	require.NoError(t, err)
	r, err := runner.New(runner.Config{AppName: "test", Agent: a, SessionService: svc})
	require.NoError(t, err)
	for _, err := range r.Run(ctx, "user", "session", genai.NewContentFromText("Hello", genai.RoleUser), agent.RunConfig{}) {
		require.NoError(t, err)
	}
	spans := exporter.Flush()
	byName := map[string]oteltest.Span{}
	spanCount := 0
	for _, span := range spans {
		// ADK also emits native spans, including another call_llm span.
		if span.Stub.InstrumentationScope.Name == "adk" ||
			span.Stub.InstrumentationScope.Name == "genai" {
			spanCount++
			byName[span.Name()] = span
		}
	}
	require.Equal(t, 3, spanCount, "expected exactly one agent, model, and provider span")
	agentSpan, ok := byName["agent_run [greeter]"]
	require.True(t, ok)
	modelSpan, ok := byName["call_llm"]
	require.True(t, ok)
	providerSpan, ok := byName["generate_content"]
	require.True(t, ok)
	require.Equal(t, outer.SpanContext().SpanID(), agentSpan.Stub.Parent.SpanID())
	modelSpan.AssertChildOf(&agentSpan)
	providerSpan.AssertChildOf(&modelSpan)
}

// TestOpenAI verifies that orchestrion auto-injects the Braintrust middleware
// for the official OpenAI Go SDK. This test creates an OpenAI client WITHOUT
// manually adding middleware. If orchestrion is working, it will inject
// the middleware at compile time, and spans will be created.
func TestOpenAI(t *testing.T) {
	exporter := setupOtel(t)

	httpClient := vcr.NewHTTPClient(t)

	// Create OpenAI client WITHOUT middleware - orchestrion should inject it
	client := openai.NewClient(
		openaioption.WithAPIKey(providerAPIKey(t, "OPENAI_API_KEY")),
		openaioption.WithHTTPClient(httpClient),
		// NOTE: No WithMiddleware here! Orchestrion should inject it.
	)

	// Make a chat completion request
	_, err := client.Chat.Completions.New(context.Background(), openai.ChatCompletionNewParams{
		Model: "gpt-4o-mini",
		Messages: []openai.ChatCompletionMessageParamUnion{
			openai.UserMessage("Say hello"),
		},
	})
	require.NoError(t, err)

	// Verify spans were created - this proves middleware was injected
	spans := exporter.Flush()
	require.NotEmpty(t, spans, "No spans created - orchestrion did not inject middleware for OpenAI")

	t.Logf("SUCCESS: %d span(s) created for OpenAI", len(spans))
	for _, span := range spans {
		t.Logf("  - %s", span.Name())
	}

	// Verify the span is from OpenAI middleware
	found := false
	for _, span := range spans {
		if span.Name() == "Chat Completion" {
			found = true
			break
		}
	}
	require.True(t, found, "Expected Chat Completion span")
}

// TestOpenAIV2 verifies that orchestrion auto-injects the Braintrust middleware
// for the official OpenAI Go SDK v2. This test creates an OpenAI v2 client WITHOUT
// manually adding middleware. If orchestrion is working, it will inject
// the middleware at compile time, and spans will be created.
func TestOpenAIV2(t *testing.T) {
	exporter := setupOtel(t)

	httpClient := vcr.NewHTTPClient(t)

	// Create OpenAI v2 client WITHOUT middleware - orchestrion should inject it
	client := openaiv2.NewClient(
		openaiv2option.WithAPIKey(providerAPIKey(t, "OPENAI_API_KEY")),
		openaiv2option.WithHTTPClient(httpClient),
		// NOTE: No WithMiddleware here! Orchestrion should inject it.
	)

	// Make a chat completion request
	_, err := client.Chat.Completions.New(context.Background(), openaiv2.ChatCompletionNewParams{
		Model: "gpt-4o-mini",
		Messages: []openaiv2.ChatCompletionMessageParamUnion{
			openaiv2.UserMessage("Say hello"),
		},
	})
	require.NoError(t, err)

	// Verify spans were created - this proves middleware was injected
	spans := exporter.Flush()
	require.NotEmpty(t, spans, "No spans created - orchestrion did not inject middleware for OpenAI v2")

	t.Logf("SUCCESS: %d span(s) created for OpenAI v2", len(spans))
	for _, span := range spans {
		t.Logf("  - %s", span.Name())
	}

	// Verify the span is from OpenAI middleware
	found := false
	for _, span := range spans {
		if span.Name() == "Chat Completion" {
			found = true
			break
		}
	}
	require.True(t, found, "Expected Chat Completion span")
}

func TestOpenAIV3(t *testing.T) {
	exporter := setupOtel(t)

	// Orchestrion supplies the tracing middleware.
	client := openaiv3.NewClient(
		openaiv3option.WithAPIKey(providerAPIKey(t, "OPENAI_API_KEY")),
		openaiv3option.WithHTTPClient(vcr.NewHTTPClient(t)),
	)
	_, err := client.Chat.Completions.New(context.Background(), openaiv3.ChatCompletionNewParams{
		Model: "gpt-4o-mini",
		Messages: []openaiv3.ChatCompletionMessageParamUnion{
			openaiv3.UserMessage("Say hello"),
		},
	})
	require.NoError(t, err)

	span := exporter.FlushOne()
	span.AssertNameIs("Chat Completion")
}

func TestOpenAIV4(t *testing.T) {
	exporter := setupOtel(t)

	// Orchestrion supplies the tracing middleware.
	client := openaiv4.NewClient(
		openaiv4option.WithAPIKey(providerAPIKey(t, "OPENAI_API_KEY")),
		openaiv4option.WithHTTPClient(vcr.NewHTTPClient(t)),
	)
	_, err := client.Chat.Completions.New(context.Background(), openaiv4.ChatCompletionNewParams{
		Model: "gpt-4o-mini",
		Messages: []openaiv4.ChatCompletionMessageParamUnion{
			openaiv4.UserMessage("Say hello"),
		},
	})
	require.NoError(t, err)

	span := exporter.FlushOne()
	span.AssertNameIs("Chat Completion")
}

// TestA2A verifies that orchestrion auto-injects Braintrust tracing for the
// A2A Go SDK, using the *ellipsis/spread* call form for both the client and
// server constructors (existingOpts... rather than individual literal args).
// This form is what broke the original wrap-expression-based aspects (fixed
// by switching to Orchestrion's append-args advice, which handles spread
// calls natively) - a literal-args-only test would not have caught it.
func TestA2A(t *testing.T) {
	exporter := setupOtel(t)

	existingHandlerOpts := []a2asrv.RequestHandlerOption{}
	handler := a2asrv.NewHandler(a2aEchoExecutor{}, existingHandlerOpts...)
	mux := http.NewServeMux()
	mux.Handle("/invoke", a2asrv.NewJSONRPCHandler(handler))
	server := httptest.NewServer(mux)
	defer server.Close()

	existingClientOpts := []a2aclient.FactoryOption{}
	client, err := a2aclient.NewFromEndpoints(context.Background(), []a2a.AgentInterface{
		{Transport: a2a.TransportProtocolJSONRPC, URL: server.URL + "/invoke"},
	}, existingClientOpts...)
	require.NoError(t, err)
	defer func() { _ = client.Destroy() }()

	_, err = client.SendMessage(context.Background(), &a2a.MessageSendParams{
		Message: a2a.NewMessage(a2a.MessageRoleUser, a2a.TextPart{Text: "hello"}),
	})
	require.NoError(t, err)

	// Direct factory creation must be instrumented too, not only the two
	// convenience constructors above.
	existingFactoryOpts := []a2aclient.FactoryOption{}
	factory := a2aclient.NewFactory(existingFactoryOpts...)
	factoryClient, err := factory.CreateFromEndpoints(context.Background(), []a2a.AgentInterface{
		{Transport: a2a.TransportProtocolJSONRPC, URL: server.URL + "/invoke"},
	})
	require.NoError(t, err)
	defer func() { _ = factoryClient.Destroy() }()

	_, err = factoryClient.SendMessage(context.Background(), &a2a.MessageSendParams{
		Message: a2a.NewMessage(a2a.MessageRoleUser, a2a.TextPart{Text: "hello from factory"}),
	})
	require.NoError(t, err)

	spans := exporter.Flush()
	require.NotEmpty(t, spans, "No spans created - orchestrion did not inject tracing for A2A")

	t.Logf("SUCCESS: %d span(s) created for A2A", len(spans))
	for _, span := range spans {
		t.Logf("  - %s", span.Name())
	}

	clientSpanCount := 0
	for _, span := range spans {
		if span.Name() == "a2a.SendMessage" && span.Metadata()["role"] == "client" {
			clientSpanCount++
		}
	}
	require.Equal(t, 2, clientSpanCount, "expected direct constructor and factory-created clients to be instrumented")
}

type a2aEchoExecutor struct{}

func (a2aEchoExecutor) Execute(ctx context.Context, reqCtx *a2asrv.RequestContext, q eventqueue.Queue) error {
	return q.Write(ctx, a2a.NewMessage(a2a.MessageRoleAgent, a2a.TextPart{Text: "hi"}))
}

func (a2aEchoExecutor) Cancel(_ context.Context, _ *a2asrv.RequestContext, _ eventqueue.Queue) error {
	return nil
}

// TestAnthropic verifies that orchestrion auto-injects the Braintrust middleware
// for the Anthropic Go SDK. This test creates an Anthropic client WITHOUT
// manually adding middleware. If orchestrion is working, it will inject
// the middleware at compile time, and spans will be created.
func TestAnthropic(t *testing.T) {
	exporter := setupOtel(t)

	httpClient := vcr.NewHTTPClient(t)

	// Create Anthropic client WITHOUT middleware - orchestrion should inject it
	client := anthropic.NewClient(
		anthropicoption.WithAPIKey(providerAPIKey(t, "ANTHROPIC_API_KEY")),
		anthropicoption.WithHTTPClient(httpClient),
		// NOTE: No WithMiddleware here! Orchestrion should inject it.
	)

	// Make a messages request
	_, err := client.Messages.New(context.Background(), anthropic.MessageNewParams{
		Model:     "claude-haiku-4-5-20251001",
		MaxTokens: 1024,
		Messages: []anthropic.MessageParam{
			anthropic.NewUserMessage(anthropic.NewTextBlock("Say hello")),
		},
	})
	require.NoError(t, err)

	// Verify spans were created - this proves middleware was injected
	spans := exporter.Flush()
	require.NotEmpty(t, spans, "No spans created - orchestrion did not inject middleware for Anthropic")

	t.Logf("SUCCESS: %d span(s) created for Anthropic", len(spans))
	for _, span := range spans {
		t.Logf("  - %s", span.Name())
	}

	// Verify the span is from Anthropic middleware
	found := false
	for _, span := range spans {
		if span.Name() == "anthropic.messages.create" {
			found = true
			break
		}
	}
	require.True(t, found, "Expected anthropic.messages.create span")
}

// TestAnthropicV2 exercises the v2 client with Orchestrion-injected middleware.
func TestAnthropicV2(t *testing.T) {
	const prompt = "Reply with a short greeting."
	params := anthropicv2.MessageNewParams{
		Model:     anthropicv2.ModelClaudeHaiku4_5,
		MaxTokens: 128,
		Messages: []anthropicv2.MessageParam{
			anthropicv2.NewUserMessage(anthropicv2.NewTextBlock(prompt)),
		},
	}

	for _, tc := range []struct {
		name      string
		streaming bool
		spanName  string
	}{
		{name: "messages", spanName: "anthropic.messages.create"},
		{name: "streaming", streaming: true, spanName: "anthropic.messages.stream"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			exporter := setupOtel(t)
			client := anthropicv2.NewClient(
				anthropicv2option.WithAPIKey(providerAPIKey(t, "ANTHROPIC_API_KEY")),
				anthropicv2option.WithHTTPClient(vcr.NewHTTPClient(t)),
			)

			var message anthropicv2.Message
			if tc.streaming {
				stream := client.Messages.NewStreaming(t.Context(), params)
				defer stream.Close()
				for stream.Next() {
					require.NoError(t, message.Accumulate(stream.Current()))
				}
				require.NoError(t, stream.Err())
			} else {
				response, err := client.Messages.New(t.Context(), params)
				require.NoError(t, err)
				message = *response
			}

			require.Len(t, message.Content, 1)
			require.NotEmpty(t, message.Content[0].Text)

			// The SDK may also emit its own OpenTelemetry spans.
			spans := slices.DeleteFunc(exporter.Flush(), func(span oteltest.Span) bool {
				return !span.HasAttr("braintrust.span_attributes")
			})
			require.Len(t, spans, 1, "expected one span from the injected Anthropic middleware")
			span := spans[0]
			span.AssertNameIs(tc.spanName)
			require.Equal(t, []any{map[string]any{"role": "user", "content": prompt}}, span.Input())
			metadata := span.Metadata()
			require.Equal(t, "anthropic", metadata["provider"])
			require.Equal(t, string(message.Model), metadata["model"])
			output, ok := span.Output().(map[string]any)
			require.True(t, ok)
			require.Equal(t, []any{map[string]any{"type": "text", "text": message.Content[0].Text}}, output["content"])
			require.Equal(t, string(message.StopReason), output["stop_reason"])
			metrics := span.Metrics()
			promptTokens := message.Usage.InputTokens + message.Usage.CacheCreationInputTokens + message.Usage.CacheReadInputTokens
			require.Equal(t, float64(promptTokens), metrics["prompt_tokens"])
			require.Equal(t, float64(message.Usage.OutputTokens), metrics["completion_tokens"])
			require.Equal(t, float64(promptTokens+message.Usage.OutputTokens), metrics["tokens"])
			if tc.streaming {
				require.Positive(t, metrics["time_to_first_token"])
			}
		})
	}
}

// TestSashabaranovOpenAI verifies that orchestrion auto-injects the Braintrust
// tracing for the sashabaranov/go-openai library. This test creates a client
// config WITHOUT manually wrapping the HTTPClient. If orchestrion is working,
// it will wrap the HTTPClient at compile time, and spans will be created.
func TestSashabaranovOpenAI(t *testing.T) {
	exporter := setupOtel(t)

	httpClient := vcr.NewHTTPClient(t)

	// Create config with VCR HTTPClient - orchestrion should wrap it
	config := sashabaranovopenai.DefaultConfig(providerAPIKey(t, "OPENAI_API_KEY"))
	config.HTTPClient = httpClient
	// NOTE: No traceopenai.WrapClient here! Orchestrion should inject it.

	client := sashabaranovopenai.NewClientWithConfig(config)

	// Make a chat completion request
	_, err := client.CreateChatCompletion(context.Background(), sashabaranovopenai.ChatCompletionRequest{
		Model: sashabaranovopenai.GPT4oMini,
		Messages: []sashabaranovopenai.ChatCompletionMessage{
			{
				Role:    sashabaranovopenai.ChatMessageRoleUser,
				Content: "Say hello",
			},
		},
	})
	require.NoError(t, err)

	// Verify spans were created - this proves HTTPClient was wrapped
	spans := exporter.Flush()
	require.NotEmpty(t, spans, "No spans created - orchestrion did not wrap HTTPClient for sashabaranov/go-openai")

	t.Logf("SUCCESS: %d span(s) created for sashabaranov/go-openai", len(spans))
	for _, span := range spans {
		t.Logf("  - %s", span.Name())
	}

	// Verify the span is from our tracing
	found := false
	for _, span := range spans {
		if span.Name() == "Chat Completion" {
			found = true
			break
		}
	}
	require.True(t, found, "Expected Chat Completion span")
}

// TestGenAI verifies that orchestrion auto-injects the Braintrust
// tracing for the Google GenAI library. This test creates a client
// config WITHOUT manually wrapping the HTTPClient. If orchestrion is working,
// it will wrap the HTTPClient at compile time, and spans will be created.
func TestGenAI(t *testing.T) {
	exporter := setupOtel(t)

	httpClient := vcr.NewHTTPClient(t)

	// Create GenAI client with VCR HTTPClient - orchestrion should wrap it
	// NOTE: No tracegenai.WrapClient here! Orchestrion should inject it.
	client, err := genai.NewClient(context.Background(), &genai.ClientConfig{
		HTTPClient: httpClient,
		APIKey:     providerAPIKey(t, "GOOGLE_API_KEY"),
		Backend:    genai.BackendGeminiAPI,
	})
	require.NoError(t, err)

	// Make a generateContent request
	resp, err := client.Models.GenerateContent(
		context.Background(),
		"gemini-2.5-flash",
		genai.Text("Say hello"),
		nil,
	)
	require.NoError(t, err)
	require.NotNil(t, resp)

	// Verify spans were created - this proves HTTPClient was wrapped
	spans := exporter.Flush()
	require.NotEmpty(t, spans, "No spans created - orchestrion did not wrap HTTPClient for GenAI")

	t.Logf("SUCCESS: %d span(s) created for GenAI", len(spans))
	for _, span := range spans {
		t.Logf("  - %s", span.Name())
	}

	// Verify the span is from our tracing
	found := false
	for _, span := range spans {
		if span.Name() == "generate_content" {
			found = true
			break
		}
	}
	require.True(t, found, "Expected generate_content span")
}

// TestLangChainGo verifies that orchestrion auto-injects the Braintrust callback
// for LangChainGo's OpenAI client. This test creates the client WITHOUT manually
// adding a callback. If orchestrion is working, it will inject the callback at
// compile time and spans will be created.
func TestLangChainGo(t *testing.T) {
	exporter := setupOtel(t)

	httpClient := vcr.NewHTTPClient(t)

	// Create LangChainGo OpenAI client WITHOUT callback - orchestrion should inject it.
	llm, err := langchainopenai.New(
		langchainopenai.WithToken(providerAPIKey(t, "OPENAI_API_KEY")),
		langchainopenai.WithModel("gpt-4o-mini"),
		langchainopenai.WithHTTPClient(httpClient),
		// NOTE: No WithCallback here! Orchestrion should inject it.
	)
	require.NoError(t, err)

	resp, err := llm.GenerateContent(context.Background(), []llms.MessageContent{
		llms.TextParts(llms.ChatMessageTypeHuman, "Say hello"),
	})
	require.NoError(t, err)
	require.NotNil(t, resp)

	// Verify spans were created - this proves the callback was injected.
	spans := exporter.Flush()
	require.NotEmpty(t, spans, "No spans created - orchestrion did not inject callback for LangChainGo")

	t.Logf("SUCCESS: %d span(s) created for LangChainGo", len(spans))
	for _, span := range spans {
		t.Logf("  - %s", span.Name())
	}

	found := false
	for _, span := range spans {
		if span.Name() == "langchain.llm.generate_content" {
			found = true
			break
		}
	}
	require.True(t, found, "Expected langchain.llm.generate_content span")
}

// TestGenkit verifies that orchestrion auto-injects the Braintrust middleware
// into genkit.Generate calls. The test initializes Genkit with the compat_oai
// OpenAI plugin but does NOT pass ai.WithMiddleware — if orchestrion is
// working, it appends tracegenkit.NewMiddleware() as a GenerateOption at
// compile time and a genkit.generate span is emitted.
func TestGenkit(t *testing.T) {
	exporter := setupOtel(t)

	httpClient := vcr.NewHTTPClient(t)

	ctx := context.Background()
	g := genkit.Init(ctx,
		genkit.WithPlugins(&compatopenai.OpenAI{
			APIKey: providerAPIKey(t, "OPENAI_API_KEY"),
			Opts: []openaioption.RequestOption{
				openaioption.WithHTTPClient(httpClient),
			},
		}),
		genkit.WithDefaultModel("openai/gpt-4o-mini"),
	)

	_, err := genkit.Generate(ctx, g,
		ai.WithPrompt("Say hello"),
		// NOTE: No WithMiddleware here! Orchestrion should inject it.
	)
	require.NoError(t, err)

	spans := exporter.Flush()
	require.NotEmpty(t, spans, "No spans created - orchestrion did not inject middleware for Genkit")

	t.Logf("SUCCESS: %d span(s) created for Genkit", len(spans))
	for _, span := range spans {
		t.Logf("  - %s", span.Name())
	}

	found := false
	for _, span := range spans {
		if span.Name() == "genkit.generate" {
			found = true
			break
		}
	}
	require.True(t, found, "Expected genkit.generate span")
}

// TestGenkitTool verifies that orchestrion replaces Genkit tool definitions so
// the actual handler execution is traced without a manual wrapper.
func TestGenkitTool(t *testing.T) {
	exporter := setupOtel(t)
	g := genkit.Init(context.Background())
	type input struct {
		Value string `json:"value"`
	}
	tool := genkit.DefineTool(g, "echo_tool", "Echo a value",
		func(_ *ai.ToolContext, in input) (string, error) {
			return in.Value, nil
		},
	)

	output, err := tool.RunRaw(context.Background(), map[string]any{"value": "hello"})
	require.NoError(t, err)
	require.Equal(t, "hello", output)

	found := false
	for _, span := range exporter.Flush() {
		if span.Name() == "echo_tool" && span.HasAttr("braintrust.span_attributes") {
			span.AssertJSONAttrEquals("braintrust.span_attributes", map[string]any{"type": "tool"})
			found = true
			break
		}
	}
	require.True(t, found, "orchestrion did not replace genkit.DefineTool")
}

// TestGenkitFlow verifies that orchestrion replaces Genkit flow definitions so
// the flow span carries its input and output without a manual wrapper.
func TestGenkitFlow(t *testing.T) {
	exporter := setupOtel(t)
	g := genkit.Init(context.Background())
	flow := genkit.DefineFlow(g, "echo_flow", func(_ context.Context, in string) (string, error) {
		return in + "!", nil
	})

	output, err := flow.Run(context.Background(), "hello")
	require.NoError(t, err)
	require.Equal(t, "hello!", output)

	found := false
	for _, span := range exporter.Flush() {
		if span.Name() == "echo_flow" && span.HasAttr("braintrust.input_json") {
			span.AssertJSONAttrEquals("braintrust.input_json", "hello")
			span.AssertJSONAttrEquals("braintrust.output_json", "hello!")
			found = true
			break
		}
	}
	require.True(t, found, "orchestrion did not replace genkit.DefineFlow")

	unregistered := genkit.NewFlow("unregistered_flow", func(_ context.Context, in string) (string, error) {
		return in + "?", nil
	})
	_, err = unregistered.Run(context.Background(), "hello")
	require.NoError(t, err)
	found = false
	for _, span := range exporter.Flush() {
		if span.Name() == "unregistered_flow" && span.HasAttr("braintrust.output_json") {
			span.AssertJSONAttrEquals("braintrust.output_json", "hello?")
			found = true
			break
		}
	}
	require.True(t, found, "orchestrion did not replace genkit.NewFlow")
}

// TestMultipleIntegrations verifies that multiple Braintrust contrib integrations
// can be enabled together with orchestrion and all produce spans in the same trace.
func TestMultipleIntegrations(t *testing.T) {
	exporter := setupOtel(t)
	httpClient := vcr.NewHTTPClient(t)

	ctx, rootSpan := otel.Tracer("orchestrion-test").Start(context.Background(), "multi-integration-root")

	openAIClient := openai.NewClient(
		openaioption.WithAPIKey(providerAPIKey(t, "OPENAI_API_KEY")),
		openaioption.WithHTTPClient(httpClient),
		// NOTE: No WithMiddleware here! Orchestrion should inject it.
	)
	_, err := openAIClient.Chat.Completions.New(ctx, openai.ChatCompletionNewParams{
		Model: "gpt-4o-mini",
		Messages: []openai.ChatCompletionMessageParamUnion{
			openai.UserMessage("Say hello"),
		},
	})
	require.NoError(t, err)

	anthropicClient := anthropic.NewClient(
		anthropicoption.WithAPIKey(providerAPIKey(t, "ANTHROPIC_API_KEY")),
		anthropicoption.WithHTTPClient(httpClient),
		// NOTE: No WithMiddleware here! Orchestrion should inject it.
	)
	_, err = anthropicClient.Messages.New(ctx, anthropic.MessageNewParams{
		Model:     "claude-haiku-4-5-20251001",
		MaxTokens: 1024,
		Messages: []anthropic.MessageParam{
			anthropic.NewUserMessage(anthropic.NewTextBlock("Say hello")),
		},
	})
	require.NoError(t, err)

	genAIClient, err := genai.NewClient(ctx, &genai.ClientConfig{
		HTTPClient: httpClient,
		APIKey:     providerAPIKey(t, "GOOGLE_API_KEY"),
		Backend:    genai.BackendGeminiAPI,
	})
	require.NoError(t, err)
	resp, err := genAIClient.Models.GenerateContent(
		ctx,
		"gemini-2.5-flash",
		genai.Text("Say hello"),
		nil,
	)
	require.NoError(t, err)
	require.NotNil(t, resp)

	langChainClient, err := langchainopenai.New(
		langchainopenai.WithToken(providerAPIKey(t, "OPENAI_API_KEY")),
		langchainopenai.WithModel("gpt-4o-mini"),
		langchainopenai.WithHTTPClient(httpClient),
		// NOTE: No WithCallback here! Orchestrion should inject it.
	)
	require.NoError(t, err)
	resp2, err := langChainClient.GenerateContent(ctx, []llms.MessageContent{
		llms.TextParts(llms.ChatMessageTypeHuman, "Say hello"),
	})
	require.NoError(t, err)
	require.NotNil(t, resp2)

	rootSpan.End()

	spans := exporter.Flush()
	require.Len(t, spans, 5, "expected root span plus one span from each integration")

	var root oteltest.Span
	foundNames := map[string]bool{}
	for _, span := range spans {
		t.Logf("SPAN: %s", span.Name())
		if span.Name() == "multi-integration-root" {
			root = span
			continue
		}
		foundNames[span.Name()] = true
	}

	require.Equal(t, "multi-integration-root", root.Name())
	for _, name := range []string{"Chat Completion", "anthropic.messages.create", "generate_content", "langchain.llm.generate_content"} {
		require.True(t, foundNames[name], "missing expected span %q", name)
	}

	for _, span := range spans {
		if span.Name() == "multi-integration-root" {
			continue
		}
		require.Equal(t, root.Stub.SpanContext.TraceID(), span.Stub.SpanContext.TraceID(), "span %q should share the root trace", span.Name())
		require.Equal(t, root.Stub.SpanContext.SpanID(), span.Stub.Parent.SpanID(), "span %q should be a child of the root span", span.Name())
	}
}

func providerAPIKey(t *testing.T, name string) string {
	t.Helper()
	if vcr.GetVCRMode() == vcr.ModeReplay {
		return "dummy-key-for-vcr"
	}
	key := os.Getenv(name)
	require.NotEmpty(t, key, "%s is required for live API calls", name)
	return key
}

// setupOtel sets up OpenTelemetry with an in-memory exporter for testing
func setupOtel(t *testing.T) *oteltest.Exporter {
	t.Helper()

	tp, exporter := oteltest.Setup(t)
	originalTP := otel.GetTracerProvider()
	otel.SetTracerProvider(tp)
	t.Cleanup(func() {
		otel.SetTracerProvider(originalTP)
	})

	return exporter
}
