package github

import (
	"net/http"
	"testing"
)

type recordingTransport struct {
	last *http.Request
}

func (t *recordingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	t.last = req
	return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody, Header: http.Header{}}, nil
}

func TestOwnerHeaderClient(t *testing.T) {
	rt := &recordingTransport{}
	src := map[string]map[string]string{"corp-test": {"x-host": "ghec"}}
	client := OwnerHeaderClient(&http.Client{Transport: rt}, func(owner string) map[string]string { return src[owner] })

	do := func(owner string) string {
		req, err := http.NewRequest(http.MethodGet, "http://example.com", nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := client.Do(req.WithContext(contextWithOwner(req.Context(), owner)))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		return rt.last.Header.Get("x-host")
	}

	if got := do("corp-test"); got != "ghec" {
		t.Errorf("owner in source, x-host = %q, want %q", got, "ghec")
	}
	if got := do("corp"); got != "" {
		t.Errorf("owner not in source, x-host = %q, want empty", got)
	}

	src["corp-test"] = nil
	if got := do("corp-test"); got != "" {
		t.Errorf("after source drops owner, x-host = %q, want empty", got)
	}
}
