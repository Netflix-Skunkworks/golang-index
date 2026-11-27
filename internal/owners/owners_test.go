package owners

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"
	"time"
)

func TestSource(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeBody(t, w, `[{"login": "myorg"}, {"login": "otherorg", "headers": {"x-host": "ghec"}}]`)
	}))
	defer srv.Close()

	src := New(srv.URL)

	if got := src.Headers("otherorg"); got != nil {
		t.Errorf("before first fetch, Headers = %v, want nil", got)
	}

	got, err := src.Owners(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"myorg", "otherorg"}; !slices.Equal(got, want) {
		t.Errorf("Owners = %v, want %v", got, want)
	}
	if got := src.Headers("otherorg")["x-host"]; got != "ghec" {
		t.Errorf("after fetch, Headers(otherorg)[x-host] = %q, want %q", got, "ghec")
	}
	if got := src.Headers("myorg"); got != nil {
		t.Errorf("after fetch, Headers(myorg) = %v, want nil", got)
	}
}

func TestHeadersIgnoresCase(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeBody(t, w, `[{"login": "OtherOrg", "headers": {"x-host": "ghec"}}]`)
	}))
	defer srv.Close()

	src := New(srv.URL)
	if _, err := src.Owners(context.Background()); err != nil {
		t.Fatal(err)
	}

	if got := src.Headers("otherorg")["x-host"]; got != "ghec" {
		t.Errorf("Headers(otherorg)[x-host] = %q, want %q", got, "ghec")
	}
}

func TestOwnersBadStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	if _, err := New(srv.URL).Owners(context.Background()); err == nil {
		t.Error("Owners on 503, want error")
	}
}

func TestLoadRetriesUntilAvailable(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		writeBody(t, w, `[{"login": "otherorg", "headers": {"x-host": "ghec"}}]`)
	}))
	defer srv.Close()

	src := New(srv.URL)
	if err := src.Load(t.Context(), time.Millisecond); err != nil {
		t.Fatal(err)
	}

	if got := src.Headers("otherorg")["x-host"]; got != "ghec" {
		t.Errorf("after Load, Headers(otherorg)[x-host] = %q, want %q", got, "ghec")
	}
}

func TestLoadStopsWithContext(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Millisecond)
	defer cancel()
	if err := New(srv.URL).Load(ctx, time.Millisecond); err == nil {
		t.Error("Load with a source that never succeeds, want error once ctx is done")
	}
}

func TestRunRefreshesHeaders(t *testing.T) {
	var host atomic.Value
	host.Store("ghes")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeBody(t, w, `[{"login": "otherorg", "headers": {"x-host": "`+host.Load().(string)+`"}}]`)
	}))
	defer srv.Close()

	src := New(srv.URL)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go src.Run(ctx, time.Millisecond)

	host.Store("ghec")
	deadline := time.Now().Add(time.Second)
	for src.Headers("otherorg")["x-host"] != "ghec" {
		if time.Now().After(deadline) {
			t.Fatalf("Headers(otherorg)[x-host] = %q after 1s of Run, want %q", src.Headers("otherorg")["x-host"], "ghec")
		}
		time.Sleep(time.Millisecond)
	}
}

func writeBody(t *testing.T, w http.ResponseWriter, body string) {
	t.Helper()
	if _, err := w.Write([]byte(body)); err != nil {
		// Can't call t.Fatal off the test goroutine, so use Errorf.
		t.Errorf("writing response: %v", err)
	}
}
