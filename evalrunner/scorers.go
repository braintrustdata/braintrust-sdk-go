package evalrunner

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"

	"github.com/braintrustdata/braintrust-sdk-go/eval"
	"github.com/braintrustdata/braintrust-sdk-go/internal/https"
	"github.com/braintrustdata/braintrust-sdk-go/openapi"
)

// newRemoteScorer wraps a playground scorer as an [eval.Scorer] that invokes
// the Braintrust function on each case.
func newRemoteScorer[I, R any](api *openapi.Client, score RemoteScore) eval.Scorer[I, R] {
	return eval.NewScorer(score.Name, func(ctx context.Context, result eval.TaskResult[I, R]) (eval.Scores, error) {
		output, err := invokeScorer(ctx, api, score.FunctionID, map[string]any{
			"input":    result.Input,
			"output":   result.Output,
			"expected": result.Expected,
			"metadata": result.Metadata,
		})
		if err != nil {
			return nil, fmt.Errorf("playground scorer %q: %w", score.Name, err)
		}
		return decodeRemoteScore(score.Name, output)
	})
}

// invokeScorer calls POST /function/invoke, which, unlike /function/{id}/invoke,
// also accepts functions without an ID such as global scorers. The generated
// client has no binding for it.
func invokeScorer(ctx context.Context, api *openapi.Client, functionID map[string]any, input any) (json.RawMessage, error) {
	body := maps.Clone(functionID)
	body["input"] = input
	body["stream"] = false
	body["mode"] = "auto"

	encoded, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("failed to encode scorer input: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, api.Server+"function/invoke", bytes.NewReader(encoded))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	for _, edit := range api.RequestEditors {
		if err := edit(ctx, req); err != nil {
			return nil, err
		}
	}

	return https.DecodeJSON[json.RawMessage](api.Client.Do(req)) //nolint:bodyclose // false positive: DecodeJSON closes the body
}

// decodeRemoteScore reads a bare number or a {name, score, metadata} object.
// A null score means the scorer skipped the case.
func decodeRemoteScore(name string, output json.RawMessage) (eval.Scores, error) {
	// Checked first: json.Unmarshal treats null as a no-op, which would read as 0.
	if bytes.Equal(bytes.TrimSpace(output), []byte("null")) {
		return nil, fmt.Errorf("scorer returned null")
	}

	var number float64
	if err := json.Unmarshal(output, &number); err == nil {
		return eval.Scores{{Name: name, Score: number}}, nil
	}

	var obj struct {
		Name     string         `json:"name"`
		Score    *float64       `json:"score"`
		Metadata map[string]any `json:"metadata"`
	}
	if err := json.Unmarshal(output, &obj); err != nil {
		return nil, fmt.Errorf("unexpected scorer output: %s", output)
	}
	if obj.Score == nil {
		return eval.Scores{}, nil
	}
	if obj.Name != "" {
		name = obj.Name
	}
	return eval.Scores{{Name: name, Score: *obj.Score, Metadata: obj.Metadata}}, nil
}
