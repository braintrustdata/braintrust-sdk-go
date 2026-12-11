// Package auth provides authentication functionality for the Braintrust SDK.
package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/braintrustdata/braintrust-sdk-go/internal/https"
	"github.com/braintrustdata/braintrust-sdk-go/logger"
)

const (
	// TestAPIKey is a special API key used for testing
	TestAPIKey = "___TEST_API_KEY___"
	// DefaultAppURL is the default Braintrust app URL
	DefaultAppURL = "https://www.braintrust.dev"
)

// loginError wraps an error with HTTP status code information
type loginError struct {
	err        error
	statusCode int
}

func (e *loginError) Error() string {
	return e.err.Error()
}

func (e *loginError) Unwrap() error {
	return e.err
}

// Note: Caching is now handled by auth.Session per-client, not globally

// Options contains options for the Login function
type Options struct {
	// AppURL is the URL of the Braintrust app
	AppURL string
	// AppPublicURL is the public URL of the Braintrust app
	AppPublicURL string
	// APIURL is the URL of the Braintrust API
	APIURL string
	// APIKey is the API key to use
	APIKey string
	// APIKeyResolver resolves the API key when APIKey is not provided
	APIKeyResolver APIKeyResolver
	// OrgName is the name of a specific organization to connect to (optional)
	OrgName string
	// Logger is the logger to use (optional, defaults to noop logger)
	Logger logger.Logger
	// Client is the HTTPS client to use for login requests (optional)
	// If not provided, a default https.Client will be created
	// This is primarily used for testing with VCR
	Client *https.Client
}

// APIKeyResolver resolves a Braintrust API key on demand.
type APIKeyResolver interface {
	APIKey(context.Context) (string, bool)
}

// loginResult holds only the server response data from authentication.
// This is an internal struct used by login() function.
type loginResult struct {
	OrgID    string
	OrgName  string
	APIURL   string
	ProxyURL string
}

// OrgInfo represents organization information from the login response
type OrgInfo struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	APIURL   string `json:"api_url"`
	ProxyURL string `json:"proxy_url"`
}

// loginResponse represents the response from the login API
type loginResponse struct {
	OrgInfo []OrgInfo `json:"org_info"`
}

// makeLoginRequest makes an HTTP request to the login API and returns the parsed response.
func makeLoginRequest(ctx context.Context, client *https.Client) (*loginResponse, error) {
	// Make POST request using https.Client (gets automatic logging and VCR support)
	resp, err := client.POST(ctx, "/api/apikey/login", nil)
	if err != nil {
		// Check if it's an HTTP error for retry logic
		var httpErr *https.HTTPError
		if errors.As(err, &httpErr) {
			// Only treat 401/403 as authentication errors
			// Other errors (5xx, network issues) should be retried
			if httpErr.StatusCode == 401 || httpErr.StatusCode == 403 {
				return nil, &loginError{
					err:        fmt.Errorf("invalid API key: [%d]", httpErr.StatusCode),
					statusCode: httpErr.StatusCode,
				}
			}
			// Wrap other HTTP errors for retry logic
			return nil, &loginError{
				err:        fmt.Errorf("login request failed: [%d] %s", httpErr.StatusCode, httpErr.Body),
				statusCode: httpErr.StatusCode,
			}
		}
		return nil, fmt.Errorf("error making login request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	var loginResp loginResponse
	if err := json.NewDecoder(resp.Body).Decode(&loginResp); err != nil {
		return nil, fmt.Errorf("error decoding login response: %w", err)
	}

	return &loginResp, nil
}

// login authenticates with the Braintrust API and returns server response data.
// The client parameter must be non-nil.
// Returns loginResult containing only server response data (OrgID, OrgName, APIURL, ProxyURL).
func login(ctx context.Context, client *https.Client, orgName string) (*loginResult, error) {
	if client == nil {
		return nil, fmt.Errorf("client is required")
	}

	result := &loginResult{}

	// Handle test API key - bypass network call
	if client.APIKey() == TestAPIKey {
		testOrgInfo := []OrgInfo{
			{
				ID:       "test-org-id",
				Name:     getOrgNameOrDefault(orgName, "test-org-name"),
				APIURL:   "https://api.braintrust.ai",
				ProxyURL: "https://proxy.braintrust.ai",
			},
		}
		if err := selectOrg(result, testOrgInfo, orgName); err != nil {
			return nil, err
		}
		return result, nil
	}

	// Make API request to login
	loginResp, err := makeLoginRequest(ctx, client)
	if err != nil {
		return nil, err
	}

	// Check and select organization
	if err := selectOrg(result, loginResp.OrgInfo, orgName); err != nil {
		return nil, err
	}

	return result, nil
}

// selectOrg selects the appropriate organization from the org_info list
func selectOrg(result *loginResult, orgInfo []OrgInfo, orgName string) error {
	if len(orgInfo) == 0 {
		return fmt.Errorf("this user is not part of any organizations")
	}

	// Find the matching org
	for _, org := range orgInfo {
		if orgName == "" || org.Name == orgName {
			result.OrgID = org.ID
			result.OrgName = org.Name
			result.APIURL = org.APIURL
			result.ProxyURL = org.ProxyURL
			return nil
		}
	}

	// If we get here, the org was not found
	orgNames := make([]string, len(orgInfo))
	for i, org := range orgInfo {
		orgNames[i] = org.Name
	}
	return fmt.Errorf("organization %q not found. Must be one of: %s", orgName, strings.Join(orgNames, ", "))
}

// getOrgNameOrDefault returns orgName if not empty, otherwise returns defaultName
func getOrgNameOrDefault(orgName, defaultName string) string {
	if orgName != "" {
		return orgName
	}
	return defaultName
}

// Logout and GetState are deprecated - use auth.Session instead

// isRetryableError determines if an error should trigger a retry.
// Returns true for 5xx errors and network errors, false for 4xx errors and validation errors.
func isRetryableError(err error) bool {
	if err == nil {
		return false
	}

	// Check if it's a loginError with status code
	var le *loginError
	if errors.As(err, &le) {
		// Retry on 5xx errors (server errors)
		if le.statusCode >= 500 && le.statusCode < 600 {
			return true
		}
		// Don't retry on 4xx errors (client errors)
		if le.statusCode >= 400 && le.statusCode < 500 {
			return false
		}
	}

	// Check for validation errors - don't retry
	if strings.Contains(err.Error(), "API key is required") ||
		strings.Contains(err.Error(), "app URL is required") ||
		strings.Contains(err.Error(), "organization") ||
		strings.Contains(err.Error(), "not part of any organizations") {
		return false
	}

	// Network errors, timeouts, and other errors - retry
	return true
}

// loginBackoff returns the delay before retry number attempt (0-based):
// 10ms * 2^attempt, capped at 10 seconds. The comparison is made before the
// conversion to a time.Duration, because the retry loop has no attempt limit
// and a large attempt would overflow the Duration and give a negative delay.
func loginBackoff(attempt int) time.Duration {
	const (
		base     = 10 * time.Millisecond
		maxDelay = 10 * time.Second
	)
	if attempt < 0 {
		attempt = 0
	}
	// base << 10 is already 10.24s, so the cap is reached by then.
	if attempt >= 10 {
		return maxDelay
	}
	return min(base<<uint(attempt), maxDelay)
}

// loginUntilSuccess attempts to login with exponential backoff retry.
// It retries indefinitely on 5xx errors and network errors, but returns immediately on 4xx errors.
// Backoff starts at 10ms and doubles each attempt, capped at 10 seconds.
// Returns early if context is cancelled.
func loginUntilSuccess(ctx context.Context, client *https.Client, orgName string) (*loginResult, error) {
	if client == nil {
		return nil, fmt.Errorf("client is required")
	}

	attempt := 0
	for {
		result, err := login(ctx, client, orgName)
		if err == nil {
			return result, nil
		}

		// Check if error is retryable
		if !isRetryableError(err) {
			return nil, err
		}

		delay := loginBackoff(attempt)

		// Sleep with context cancellation
		timer := time.NewTimer(delay)
		select {
		case <-timer.C:
			// Continue to next attempt
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		}

		attempt++
	}
}
