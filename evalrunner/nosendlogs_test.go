package evalrunner

import (
	"context"
	"encoding/json"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/braintrustdata/braintrust-sdk-go/eval"
)

// refuseSession fails the test if the runner tries to log in. Under
// --no-send-logs nothing may reach Braintrust, and logging in is the first
// thing that would.
func refuseSession(t *testing.T) func(context.Context) (*session, error) {
	t.Helper()
	return func(context.Context) (*session, error) {
		t.Error("runner logged in to Braintrust despite --no-send-logs")
		return nil, assert.AnError
	}
}

// `bt eval --no-send-logs` must keep the run local: no login, no experiment,
// and a summary computed from the local scores.
func TestBatchMode_NoSendLogsRunsLocally(t *testing.T) {
	bt := startFakeBT(t)

	r, _ := newTestRunner(t, map[string]string{
		"BT_EVAL_SSE_SOCK":     bt.sockPath,
		"BT_EVAL_NO_SEND_LOGS": "1",
	})
	r.newSession = refuseSession(t)
	registerFoodClassifier(r)

	require.NoError(t, Run(context.Background(), r))
	assert.Equal(t, 0, r.exitCode())

	frames := bt.collected(t)
	names := eventNames(frames)
	assert.NotContains(t, names, "start", "there is no experiment to announce")
	assert.NotContains(t, names, "error")

	var summary summaryEvent
	require.NoError(t, json.Unmarshal([]byte(firstFrame(t, frames, "summary").data), &summary))
	assert.Equal(t, "food-classifier", summary.ExperimentName)
	assert.Empty(t, summary.ExperimentID)
	assert.Empty(t, summary.ExperimentURL)
	assert.InDelta(t, 0.5, summary.Scores["exact_match"].Score, 1e-9)
}

// The caller of a remote eval picks the trial count for the whole run in the
// request. A row's own count still wins, as it does over [eval.RunOpts].
func TestEvalMode_RequestTrialCountRunsEachCaseThatManyTimes(t *testing.T) {
	bt := startFakeBT(t)

	r, _ := newTestRunner(t, map[string]string{
		"BT_EVAL_SSE_SOCK":     bt.sockPath,
		"BT_EVAL_NO_SEND_LOGS": "1",
		"BT_EVAL_DEV_MODE":     "eval",
		"BT_EVAL_DEV_REQUEST_JSON": `{"name":"trial-counter","trial_count":3,` +
			`"data":{"data":[{"input":"apple"},{"input":"banana","trialCount":1}]}}`,
	})
	r.newSession = refuseSession(t)

	var mu sync.Mutex
	runsByInput := map[string]int{}
	RegisterEval(r, &eval.Eval[string, string]{
		Name: "trial-counter",
		Task: eval.T(func(_ context.Context, input string) (string, error) {
			mu.Lock()
			defer mu.Unlock()
			runsByInput[input]++
			return input, nil
		}),
		Scorers: []eval.Scorer[string, string]{
			eval.NewScorer("ran", func(context.Context, eval.TaskResult[string, string]) (eval.Scores, error) {
				return eval.S(1), nil
			}),
		},
	})

	require.NoError(t, Run(context.Background(), r))
	assert.Equal(t, 0, r.exitCode())
	assert.Equal(t, map[string]int{"apple": 3, "banana": 1}, runsByInput)
}
