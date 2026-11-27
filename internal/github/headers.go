package github

import (
	"context"
	"net/http"
)

// OwnerHeaderClient returns a client that adds headers(owner) to every request
// [GithubSCM] makes on behalf of owner. headers is consulted per request, and a
// nil result leaves the request unchanged. This suits a proxy that routes or
// authenticates requests per owner, e.g. by the GitHub host each owner lives on.
func OwnerHeaderClient(client *http.Client, headers func(owner string) map[string]string) *http.Client {
	wrapped := *client
	wrapped.Transport = &ownerHeaderTransport{
		base:    baseTransport(client.Transport),
		headers: headers,
	}
	return &wrapped
}

type ownerHeaderTransport struct {
	base    http.RoundTripper
	headers func(owner string) map[string]string
}

func (t *ownerHeaderTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	owner, _ := req.Context().Value(ownerContextKey{}).(string)
	if headers := t.headers(owner); len(headers) > 0 {
		// A RoundTripper must not modify the request it is given.
		req = req.Clone(req.Context())
		for name, value := range headers {
			req.Header.Set(name, value)
		}
	}

	return t.base.RoundTrip(req)
}

type ownerContextKey struct{}

func baseTransport(rt http.RoundTripper) http.RoundTripper {
	if rt == nil {
		return http.DefaultTransport
	}
	return rt
}

func contextWithOwner(ctx context.Context, owner string) context.Context {
	return context.WithValue(ctx, ownerContextKey{}, owner)
}
