package repository

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func newGHCRTestClient(t *testing.T, username, token string) *githubReleaseClient {
	t.Helper()
	t.Setenv("UPDATE_GHCR_USERNAME", username)
	t.Setenv("UPDATE_GHCR_TOKEN", token)
	t.Setenv("UPDATE_GITHUB_TOKEN", "release-only-secret")
	client, ok := NewGitHubReleaseClient("", false).(*githubReleaseClient)
	require.True(t, ok)
	return client
}

func ghcrTestResponse(req *http.Request, status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    req,
	}
}

func TestGitHubReleaseClientGHCRAuthentication(t *testing.T) {
	for _, private := range []bool{false, true} {
		name := "public_anonymous"
		if private {
			name = "private_credentials_from_environment"
		}
		t.Run(name, func(t *testing.T) {
			username, token := "", ""
			if private {
				username, token = " fixture-user \n", " fixture-read-token \n"
			}
			client := newGHCRTestClient(t, username, token)
			var paths []string
			client.httpClient.Transport = githubReleaseRoundTripFunc(func(req *http.Request) (*http.Response, error) {
				require.Equal(t, "https", req.URL.Scheme)
				require.Equal(t, "ghcr.io", req.URL.Host)
				paths = append(paths, req.URL.Path)
				switch req.URL.Path {
				case "/token":
					require.Equal(t, "repository:lien0219/modurelay:pull", req.URL.Query().Get("scope"))
					if private {
						user, password, ok := req.BasicAuth()
						if !ok || user != "fixture-user" || password != "fixture-read-token" {
							return ghcrTestResponse(req, http.StatusUnauthorized, "{}"), nil
						}
					} else {
						require.Empty(t, req.Header.Get("Authorization"), "GitHub Release credentials must not authorize GHCR")
					}
					return ghcrTestResponse(req, http.StatusOK, `{"token":"registry-token"}`), nil
				case "/v2/lien0219/modurelay/tags/list":
					require.Equal(t, "Bearer registry-token", req.Header.Get("Authorization"))
					return ghcrTestResponse(req, http.StatusOK, `{"tags":["main","main-v0.4.4"]}`), nil
				default:
					t.Fatalf("unexpected request path: %s", req.URL.Path)
					return nil, nil
				}
			})

			tags, err := client.FetchContainerTags(context.Background(), "lien0219/modurelay")
			require.NoError(t, err)
			require.Equal(t, []string{"main", "main-v0.4.4"}, tags)
			require.Equal(t, []string{"/token", "/v2/lien0219/modurelay/tags/list"}, paths)

			// A GHCR credential must never replace the independent GitHub Release token.
			req, err := client.newAPIRequest(context.Background(), "https://api.github.com/repos/lien0219/modurelay/releases/latest")
			require.NoError(t, err)
			require.Equal(t, "Bearer release-only-secret", req.Header.Get("Authorization"))
		})
	}
}

func TestGitHubReleaseClientGHCRIncompleteCredentials(t *testing.T) {
	for _, tt := range []struct {
		name, username, token string
	}{
		{name: "missing token", username: "fixture-user"},
		{name: "missing username", token: "fixture-read-token"},
		{name: "blank token", username: "fixture-user", token: " \n"},
		{name: "blank username", username: " \n", token: "fixture-read-token"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			client := newGHCRTestClient(t, tt.username, tt.token)
			calls := 0
			client.httpClient.Transport = githubReleaseRoundTripFunc(func(req *http.Request) (*http.Response, error) {
				calls++
				return ghcrTestResponse(req, http.StatusUnauthorized, "{}"), nil
			})

			_, err := client.FetchContainerTags(context.Background(), "lien0219/modurelay")
			require.EqualError(t, err, "GHCR credentials incomplete: configure both UPDATE_GHCR_USERNAME and UPDATE_GHCR_TOKEN")
			require.Zero(t, calls, "incomplete credentials must fail before sending any request")
		})
	}
}

func TestGitHubReleaseClientGHCRAuthenticationErrors(t *testing.T) {
	for _, endpoint := range []string{"token", "tags"} {
		for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden} {
			t.Run(fmt.Sprintf("%s_%d", endpoint, status), func(t *testing.T) {
				client := newGHCRTestClient(t, "fixture-user", "fixture-read-token")
				client.httpClient.Transport = githubReleaseRoundTripFunc(func(req *http.Request) (*http.Response, error) {
					if endpoint == "tags" && req.URL.Path == "/token" {
						return ghcrTestResponse(req, http.StatusOK, `{"access_token":"registry-token"}`), nil
					}
					return ghcrTestResponse(req, status, "upstream body: fixture-read-token registry-token"), nil
				})

				_, err := client.FetchContainerTags(context.Background(), "lien0219/modurelay")
				require.EqualError(t, err, fmt.Sprintf("GHCR %s endpoint returned %d", endpoint, status))
				require.NotContains(t, err.Error(), "fixture-read-token")
				require.NotContains(t, err.Error(), "registry-token")
			})
		}
	}
}

func TestGitHubReleaseClientGHCRRejectsCredentialRedirects(t *testing.T) {
	for _, endpoint := range []string{"token", "tags"} {
		for _, target := range []string{
			"https://ghcr.io/redirected",
			"https://sub.ghcr.io/redirected",
			"http://ghcr.io/redirected",
			"https://ghcr.io:8443/redirected",
			"https://api.github.com/redirected",
			"https://example.com/redirected",
		} {
			t.Run(endpoint+"/"+target, func(t *testing.T) {
				client := newGHCRTestClient(t, "fixture-user", "fixture-read-token")
				redirected := false
				client.httpClient.Transport = githubReleaseRoundTripFunc(func(req *http.Request) (*http.Response, error) {
					if req.URL.Path == "/redirected" {
						redirected = true
						return ghcrTestResponse(req, http.StatusOK, "{}"), nil
					}
					if endpoint == "tags" && req.URL.Path == "/token" {
						return ghcrTestResponse(req, http.StatusOK, `{"token":"registry-token"}`), nil
					}
					resp := ghcrTestResponse(req, http.StatusFound, "")
					resp.Header.Set("Location", target)
					return resp, nil
				})

				_, err := client.FetchContainerTags(context.Background(), "lien0219/modurelay")
				require.False(t, redirected, "fixed registry endpoints must not forward authentication to redirects")
				require.EqualError(t, err, fmt.Sprintf("GHCR %s endpoint returned 302", endpoint))
			})
		}
	}
}
