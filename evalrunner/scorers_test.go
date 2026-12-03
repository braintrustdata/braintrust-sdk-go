package evalrunner

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/braintrustdata/braintrust-sdk-go/eval"
)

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
		{name: "null score skips the case", output: `{"name":"skip","score":null}`, want: eval.Scores{}},
		{name: "null output is an error, not 0", output: `null`, wantErr: true},
		{name: "non-score output is an error", output: `"text"`, wantErr: true},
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
