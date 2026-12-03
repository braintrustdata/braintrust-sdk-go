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

// decodeRemoteScore reads any ScoreResult form (see openapi/spec.json): a
// number or boolean, a {name, score, metadata} object, an array of named
// scores, or null. A null score skips the case rather than recording 0.
func decodeRemoteScore(name string, output json.RawMessage) (eval.Scores, error) {
	trimmed := bytes.TrimSpace(output)
	switch {
	case bytes.Equal(trimmed, []byte("null")):
		return eval.Scores{}, nil
	case len(trimmed) > 0 && trimmed[0] == '[':
		var items []scoreObject
		if err := json.Unmarshal(trimmed, &items); err != nil {
			return nil, fmt.Errorf("unexpected scorer output: %s", output)
		}
		scores := eval.Scores{}
		for _, item := range items {
			if item.Name == "" {
				return nil, fmt.Errorf("scorer returned a score without a name: %s", output)
			}
			scores = append(scores, item.toScores(item.Name)...)
		}
		return scores, nil
	case len(trimmed) > 0 && trimmed[0] == '{':
		var obj scoreObject
		if err := json.Unmarshal(trimmed, &obj); err != nil {
			return nil, fmt.Errorf("unexpected scorer output: %s", output)
		}
		if obj.Name != "" {
			name = obj.Name
		}
		return obj.toScores(name), nil
	default:
		var value scoreValue
		if err := json.Unmarshal(trimmed, &value); err != nil {
			return nil, fmt.Errorf("unexpected scorer output: %s", output)
		}
		return scoreObject{Score: &value}.toScores(name), nil
	}
}

type scoreObject struct {
	Name     string         `json:"name"`
	Score    *scoreValue    `json:"score"` // nil when null or missing
	Metadata map[string]any `json:"metadata"`
}

func (o scoreObject) toScores(name string) eval.Scores {
	if o.Score == nil {
		return eval.Scores{}
	}
	return eval.Scores{{Name: name, Score: float64(*o.Score), Metadata: o.Metadata}}
}

// scoreValue is a number or a boolean, where true is 1 and false is 0.
type scoreValue float64

func (v *scoreValue) UnmarshalJSON(data []byte) error {
	var b bool
	if err := json.Unmarshal(data, &b); err == nil {
		if b {
			*v = 1
		} else {
			*v = 0
		}
		return nil
	}
	return json.Unmarshal(data, (*float64)(v))
}
