// Package owners provides sources of the repository owners to index.
package owners

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Source lists owners from a remote source serving a JSON array of owner
// entries, and hands out the headers each entry assigns its owner. Headers are
// refreshed by every fetch: [Source.Owners], [Source.Load] and [Source.Run].
type Source struct {
	url    string
	client *http.Client

	mu      sync.RWMutex
	headers map[string]map[string]string
}

func New(url string) *Source {
	return &Source{url: url, client: &http.Client{Timeout: 30 * time.Second}}
}

// Headers returns the headers the last fetch assigned to owner, matched
// case-insensitively as GitHub logins are.
func (s *Source) Headers(owner string) map[string]string {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.headers[strings.ToLower(owner)]
}

// Owners fetches the owner list, refreshing the headers.
func (s *Source) Owners(ctx context.Context) ([]string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.url, nil)
	if err != nil {
		return nil, err
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("owners source %s: %s", s.url, resp.Status)
	}

	var entries []owner
	if err := json.NewDecoder(resp.Body).Decode(&entries); err != nil {
		return nil, fmt.Errorf("owners source %s: %v", s.url, err)
	}

	owners := make([]string, 0, len(entries))
	headers := map[string]map[string]string{}
	for _, e := range entries {
		owners = append(owners, e.Login)
		if len(e.Headers) > 0 {
			headers[strings.ToLower(e.Login)] = e.Headers
		}
	}

	s.mu.Lock()
	s.headers = headers
	s.mu.Unlock()

	return owners, nil
}

// Load fetches until a fetch succeeds, waiting retry between attempts, so
// requests made afterwards carry their owners' headers. It fails only when ctx
// is done.
func (s *Source) Load(ctx context.Context, retry time.Duration) error {
	for {
		_, err := s.Owners(ctx)
		if err == nil {
			return nil
		}
		slog.Warn("loading owners failed, retrying", "url", s.url, "error", err, "retry", retry)

		select {
		case <-ctx.Done():
			return fmt.Errorf("loading owners from %s: %w", s.url, ctx.Err())
		case <-time.After(retry):
		}
	}
}

// Run refreshes the headers every period until ctx is done. A failed refresh
// keeps the previous headers.
func (s *Source) Run(ctx context.Context, period time.Duration) error {
	ticker := time.NewTicker(period)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			if _, err := s.Owners(ctx); err != nil {
				slog.Warn("refreshing owners failed", "url", s.url, "error", err)
			}
		}
	}
}

type owner struct {
	Login   string            `json:"login"`
	Headers map[string]string `json:"headers"`
}
