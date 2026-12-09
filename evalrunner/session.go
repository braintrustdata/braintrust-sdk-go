package evalrunner

import (
	"context"
	"fmt"
	"time"

	"github.com/braintrustdata/braintrust-sdk-go/config"
	"github.com/braintrustdata/braintrust-sdk-go/internal/auth"
	"github.com/braintrustdata/braintrust-sdk-go/internal/https"
	"github.com/braintrustdata/braintrust-sdk-go/logger"
	"github.com/braintrustdata/braintrust-sdk-go/openapi"
)

// session holds the authenticated Braintrust context for this process.
//
// Under bt there is no auth code to write: bt validates the browser's token
// before spawning us and passes it through as BRAINTRUST_API_KEY, so we simply
// read the environment. The token belongs to the person who clicked Run, which
// is what attributes the resulting experiment to them.
type session struct {
	session *auth.Session
	api     *openapi.Client
	scorers *openapi.Client
}

// scorerInvokeTimeout bounds one playground scorer call. An LLM judge sends no
// response headers until it finishes, which can take longer than the API
// client's timeout allows.
const scorerInvokeTimeout = 5 * time.Minute

// newSession logs in and builds an API client.
func newSession(ctx context.Context, apiKey, appURL, apiURL, orgName string, log logger.Logger) (*session, error) {
	httpClient := https.NewClient(apiKey, appURL, log)
	authSession, err := auth.NewSession(ctx, auth.Options{
		APIKey:       apiKey,
		AppURL:       appURL,
		AppPublicURL: appURL,
		APIURL:       apiURL,
		OrgName:      orgName,
		Logger:       log,
		Client:       httpClient,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create session: %w", err)
	}

	if err := authSession.Login(ctx); err != nil {
		authSession.Close()
		return nil, fmt.Errorf("authentication failed: %w", err)
	}

	apiInfo := authSession.APIInfo()
	apiTransport := https.NewClient(apiInfo.APIKey, apiInfo.APIURL, log)

	return &session{
		session: authSession,
		api:     https.NewGenerated(apiTransport),
		scorers: newScorerClient(apiTransport),
	}, nil
}

func newScorerClient(transport *https.Client) *openapi.Client {
	return https.NewGenerated(transport.WithTimeout(scorerInvokeTimeout))
}

// newSessionFromEnv builds a session from the environment bt gave us.
//
// bt sets BRAINTRUST_API_KEY to the caller's own token and BRAINTRUST_APP_URL /
// BRAINTRUST_API_URL / BRAINTRUST_ORG_NAME alongside it. Outside bt these come
// from the user's own environment, so a standalone run works the same way.
func newSessionFromEnv(ctx context.Context, log logger.Logger) (*session, error) {
	cfg := config.FromEnv()
	if cfg.APIKey == "" {
		return nil, fmt.Errorf("BRAINTRUST_API_KEY is required to run evals")
	}

	appURL := cfg.AppURL
	if appURL == "" {
		appURL = defaultAppURL
	}

	return newSession(ctx, cfg.APIKey, appURL, cfg.APIURL, cfg.OrgName, log)
}

// authSession, apiClient, and scorerClient tolerate a nil session, which is
// what a --no-send-logs run has.
func (s *session) authSession() *auth.Session {
	if s == nil {
		return nil
	}
	return s.session
}

func (s *session) apiClient() *openapi.Client {
	if s == nil {
		return nil
	}
	return s.api
}

func (s *session) scorerClient() *openapi.Client {
	if s == nil {
		return nil
	}
	return s.scorers
}

func (s *session) Close() {
	if s != nil && s.session != nil {
		s.session.Close()
	}
}
