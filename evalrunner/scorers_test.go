package evalrunner

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/braintrustdata/braintrust-sdk-go/eval"
	"github.com/braintrustdata/braintrust-sdk-go/internal/https"
	"github.com/braintrustdata/braintrust-sdk-go/logger"
)

// An LLM judge sends no response headers until it finishes, so a slow one must
// not hit the API client's timeout. A fake server stands in for Braintrust
// because a cassette replays at once and cannot reproduce a slow response.
// https://github.com/braintrustdata/braintrust-sdk-go/issues/313
func TestInvokeScorer_OutlastsTheAPIClientTimeout(t *testing.T) {
	t.Parallel()

	const apiTimeout = 50 * time.Millisecond
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(4 * apiTimeout):
		case <-r.Context().Done():
			return
		}
		_, _ = w.Write([]byte(`{"name":"judge","score":1}`))
	}))
	t.Cleanup(server.Close)

	transport := https.NewWrappedClient("test-key", server.URL, &http.Client{Timeout: apiTimeout}, logger.Discard())

	output, err := invokeScorer(context.Background(), newScorerClient(transport), map[string]any{"function_id": "judge"}, map[string]any{"output": "fruit"})
	require.NoError(t, err)
	assert.JSONEq(t, `{"name":"judge","score":1}`, string(output))
}

func TestDecodeRemoteScore(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		output  string
		want    eval.Scores
		wantErr bool
	}{
		{name: "bare number takes the playground name", output: `0.25`, want: eval.Scores{{Name: "mine", Score: 0.25}}},
		{name: "object fields win", output: `{"name":"Levenshtein","score":1,"metadata":{"why":"exact"}}`,
			want: eval.Scores{{Name: "Levenshtein", Score: 1, Metadata: map[string]any{"why": "exact"}}}},
		{name: "bare boolean", output: `true`, want: eval.Scores{{Name: "mine", Score: 1}}},
		{name: "boolean score field", output: `{"score":false}`, want: eval.Scores{{Name: "mine", Score: 0}}},
		{name: "array of named scores", output: `[{"name":"a","score":1},{"name":"b","score":true},{"name":"c","score":null},{"name":"d"}]`,
			want: eval.Scores{{Name: "a", Score: 1}, {Name: "b", Score: 1}}},
		{name: "null score skips the case", output: `{"name":"skip","score":null}`, want: eval.Scores{}},
		{name: "null output skips the case", output: `null`, want: eval.Scores{}},
		{name: "non-score output is an error", output: `"text"`, wantErr: true},
		{name: "array entry without a name is an error", output: `[{"score":1}]`, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := decodeRemoteScore("mine", json.RawMessage(tc.output))
			if tc.wantErr {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}
