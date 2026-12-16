package eval

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/braintrustdata/braintrust-sdk-go/openapi"
)

func TestRegisterExperimentSendsRepoInfo(t *testing.T) {
	// A new cassette cannot be recorded without live Braintrust credentials;
	// inspect the actual registration HTTP body with a local server instead.
	var body map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"test-exp","name":"test","project_id":"test-project"}`))
	}))
	defer server.Close()
	client, err := openapi.NewClient(server.URL)
	require.NoError(t, err)
	var repo openapi.RepoInfo
	require.NoError(t, json.Unmarshal([]byte(`{"branch":"test-branch","dirty":true}`), &repo))
	_, err = registerExperiment(context.Background(), client, "test", "", "test-project", []string{"test-tag"}, Metadata{"run": 1}, &repo, false, NewDataset([]Case[string, string]{}))
	require.NoError(t, err)
	assert.Equal(t, map[string]any{"branch": "test-branch", "dirty": true}, body["repo_info"])
	assert.Equal(t, map[string]any{"run": float64(1)}, body["metadata"])
	assert.Equal(t, []any{"test-tag"}, body["tags"])
}
