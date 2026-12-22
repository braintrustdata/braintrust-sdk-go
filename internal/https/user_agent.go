package https

import (
	"errors"
	"net/http"
	"strings"

	"github.com/braintrustdata/braintrust-sdk-go/internal/sdkinfo"
)

var canonicalUserAgentHeader = http.CanonicalHeaderKey(sdkinfo.UserAgentHeader)

// DoBraintrustRequest sends a request to a configured Braintrust endpoint.
// The SDK header follows same-origin redirects only.
func DoBraintrustRequest(client *http.Client, req *http.Request) (*http.Response, error) {
	if _, ok := req.Header[canonicalUserAgentHeader]; !ok {
		req.Header.Set(sdkinfo.UserAgentHeader, sdkinfo.UserAgent())
	}

	// Preserve the client's transport, timeout, jar, and redirect decisions.
	// A copy avoids modifying a client shared with signed uploads or callers.
	scoped := *client
	scoped.CheckRedirect = func(next *http.Request, via []*http.Request) error {
		if client.CheckRedirect != nil {
			if err := client.CheckRedirect(next, via); err != nil {
				return err
			}
		} else if len(via) >= 10 {
			return errors.New("stopped after 10 redirects")
		}

		origin := via[0].URL
		if next.URL.Scheme != origin.Scheme || !strings.EqualFold(next.URL.Host, origin.Host) {
			next.Header.Del(sdkinfo.UserAgentHeader)
		}
		return nil
	}
	return scoped.Do(req)
}
