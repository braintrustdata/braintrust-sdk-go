package eval

import (
	"context"
	"encoding/json"
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/braintrustdata/braintrust-sdk-go/openapi"
)

type testDatasetInput struct {
	Question string `json:"question"`
}

type testDatasetOutput struct {
	Answer string `json:"answer"`
}

// TestDatasetAPI_Get_Integration tests loading a dataset by ID with real API calls
func TestDatasetAPI_Get_Integration(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	// Create API client with VCR support
	apiClient := createIntegrationTestAPIClient(t)
	// Create a test dataset
	project, err := decodeFixtureResponse(apiClient.PostProject(ctx, openapi.CreateProject{Name: integrationTestProject}))
	require.NoError(t, err)

	// Use fixed name for VCR determinism
	dataset, err := decodeFixtureResponse(apiClient.PostDatasetWithBody(ctx, "application/json", fixtureBody(t, map[string]any{"project_id": project.ID, "name": "test-dataset-get", "description": "Test dataset for DatasetAPI.Get"})))
	require.NoError(t, err)
	defer func() {
		_ = closeFixtureResponse(apiClient.DeleteDatasetId(ctx, dataset.ID))
	}()

	// Insert test data
	events := []fixtureDatasetEvent{
		{
			Input: map[string]interface{}{
				"question": "What is 2+2?",
			},
			Expected: map[string]interface{}{
				"answer": "4",
			},
			Tags: []string{"math", "easy"},
		},
		{
			Input: map[string]interface{}{
				"question": "What is the capital of France?",
			},
			Expected: map[string]interface{}{
				"answer": "Paris",
			},
			Tags: []string{"geography"},
		},
	}

	err = closeFixtureResponse(apiClient.PostDatasetIdInsertWithBody(ctx, dataset.ID, "application/json", fixtureBody(t, map[string]any{"events": events})))
	require.NoError(t, err)

	// Now test the DatasetAPI
	datasetAPI := &DatasetAPI[testDatasetInput, testDatasetOutput]{
		api: apiClient,
	}

	cases, err := datasetAPI.Get(ctx, dataset.ID)
	require.NoError(t, err)
	require.NotNil(t, cases)

	// Read all cases (order may not be guaranteed)
	var questions []string
	var answers []string
	for {
		testCase, err := cases.Next()
		if err == io.EOF {
			break
		}
		require.NoError(t, err)
		questions = append(questions, testCase.Input.Question)
		answers = append(answers, testCase.Expected.Answer)
	}

	// Verify we got both cases
	assert.Len(t, questions, 2)
	assert.Contains(t, questions, "What is 2+2?")
	assert.Contains(t, questions, "What is the capital of France?")
	assert.Contains(t, answers, "4")
	assert.Contains(t, answers, "Paris")
}

// TestDatasetAPI_Get_EmptyID tests error handling
func TestDatasetAPI_Get_EmptyID(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	// Create API client with VCR support
	apiClient := createIntegrationTestAPIClient(t)
	datasetAPI := &DatasetAPI[testDatasetInput, testDatasetOutput]{
		api: apiClient,
	}

	// Should error on empty ID
	_, err := datasetAPI.Get(ctx, "")
	require.Error(t, err)

}

// TestDatasetAPI_Query_Integration tests querying a dataset with options
func TestDatasetAPI_Query_Integration(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	// Create API client with VCR support
	apiClient := createIntegrationTestAPIClient(t)
	// Create a test dataset
	project, err := decodeFixtureResponse(apiClient.PostProject(ctx, openapi.CreateProject{Name: integrationTestProject}))
	require.NoError(t, err)

	// Use fixed name for VCR determinism
	datasetName := "test-dataset-query"
	dataset, err := decodeFixtureResponse(apiClient.PostDatasetWithBody(ctx, "application/json", fixtureBody(t, map[string]any{"project_id": project.ID, "name": datasetName, "description": "Test dataset for DatasetAPI.Query"})))
	require.NoError(t, err)
	defer func() {
		_ = closeFixtureResponse(apiClient.DeleteDatasetId(ctx, dataset.ID))
	}()

	// Insert test data
	events := []fixtureDatasetEvent{
		{
			Input: map[string]interface{}{
				"question": "Test question 1",
			},
			Expected: map[string]interface{}{
				"answer": "Test answer 1",
			},
		},
		{
			Input: map[string]interface{}{
				"question": "Test question 2",
			},
			Expected: map[string]interface{}{
				"answer": "Test answer 2",
			},
		},
		{
			Input: map[string]interface{}{
				"question": "Test question 3",
			},
			Expected: map[string]interface{}{
				"answer": "Test answer 3",
			},
		},
	}

	err = closeFixtureResponse(apiClient.PostDatasetIdInsertWithBody(ctx, dataset.ID, "application/json", fixtureBody(t, map[string]any{"events": events})))
	require.NoError(t, err)

	// Test Query with ID and Limit
	datasetAPI := &DatasetAPI[testDatasetInput, testDatasetOutput]{
		api: apiClient,
	}

	cases, err := datasetAPI.Query(ctx, DatasetQueryOpts{
		ID:    dataset.ID,
		Limit: 2, // Only get 2 cases
	})
	require.NoError(t, err)
	require.NotNil(t, cases)

	// Read exactly 2 cases (limit was 2)
	case1, err := cases.Next()
	require.NoError(t, err)
	assert.NotEmpty(t, case1.Input.Question)

	case2, err := cases.Next()
	require.NoError(t, err)
	assert.NotEmpty(t, case2.Input.Question)

	// Should get EOF (limit was 2)
	_, err = cases.Next()
	assert.Equal(t, io.EOF, err)
}

// TestDatasetAPI_TypeSafety verifies compile-time type safety
func TestDatasetAPI_TypeSafety(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	// Create a minimal session for compile-time type checking

	apiClient := &openapi.Client{}

	// This should compile
	datasetAPI := &DatasetAPI[testDatasetInput, testDatasetOutput]{
		api: apiClient,
	}

	// The returned Dataset should have the correct type
	var _ = func() (Dataset[testDatasetInput, testDatasetOutput], error) {
		return datasetAPI.Get(ctx, "test-id")
	}

	// This is a compile-time check - if it compiles, the test passes
	assert.NotNil(t, datasetAPI)
}

// TestDatasetAPI_PopulatesDatasetFields tests that dataset iterator populates ID, XactID, and Created
func TestDatasetAPI_PopulatesDatasetFields(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	// Create API client with VCR support
	apiClient := createIntegrationTestAPIClient(t)
	// Create a test dataset
	project, err := decodeFixtureResponse(apiClient.PostProject(ctx, openapi.CreateProject{Name: integrationTestProject}))
	require.NoError(t, err)

	// Use fixed name for VCR determinism
	dataset, err := decodeFixtureResponse(apiClient.PostDatasetWithBody(ctx, "application/json", fixtureBody(t, map[string]any{"project_id": project.ID, "name": "test-dataset-fields", "description": "Test dataset for verifying ID, XactID, Created fields"})))
	require.NoError(t, err)
	defer func() {
		_ = closeFixtureResponse(apiClient.DeleteDatasetId(ctx, dataset.ID))
	}()

	// Insert a test event
	events := []fixtureDatasetEvent{
		{
			Input: map[string]interface{}{
				"question": "What is 2+2?",
			},
			Expected: map[string]interface{}{
				"answer": "4",
			},
		},
	}

	err = closeFixtureResponse(apiClient.PostDatasetIdInsertWithBody(ctx, dataset.ID, "application/json", fixtureBody(t, map[string]any{"events": events})))
	require.NoError(t, err)

	// Load dataset
	datasetAPI := &DatasetAPI[testDatasetInput, testDatasetOutput]{
		api: apiClient,
	}

	cases, err := datasetAPI.Get(ctx, dataset.ID)
	require.NoError(t, err)
	require.NotNil(t, cases)

	// Read the first case
	testCase, err := cases.Next()
	require.NoError(t, err)

	// Verify that dataset-specific fields are populated
	assert.NotEmpty(t, testCase.ID, "Case should have ID populated from dataset record")
	assert.NotEmpty(t, testCase.XactID, "Case should have XactID populated from dataset record")
	assert.NotEmpty(t, testCase.Created, "Case should have Created populated from dataset record")

	t.Logf("Dataset record fields: ID=%s, XactID=%s, Created=%s",
		testCase.ID, testCase.XactID, testCase.Created)
}

// TestDataset_SkipsEventThatFailsToDecode checks that an event that cannot be
// decoded is reported once and the iterator moves on to the next event, so a
// caller that keeps iterating after an error reaches the end of the dataset.
func TestDataset_SkipsEventThatFailsToDecode(t *testing.T) {
	t.Parallel()

	it := &datasetIterator[testDatasetInput, testDatasetOutput]{
		dataset: &dataset{
			events: []json.RawMessage{
				json.RawMessage(`{"input": "not an object", "expected": {"answer": "a"}}`),
				json.RawMessage(`{"input": {"question": "q2"}, "expected": {"answer": "b"}}`),
			},
			exhausted: true,
		},
	}

	_, err := it.Next()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed to unmarshal event")

	c, err := it.Next()
	require.NoError(t, err)
	assert.Equal(t, "q2", c.Input.Question)
	assert.Equal(t, "b", c.Expected.Answer)

	_, err = it.Next()
	assert.Equal(t, io.EOF, err)
}
