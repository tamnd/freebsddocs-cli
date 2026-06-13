package freebsddocs_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tamnd/freebsddocs-cli/freebsddocs"
)

const booksHTML = `<!doctype html><html><body><main>
<ul class=documents-list>
<li><a href=https://example.com/en/books/handbook/><strong>FreeBSD Handbook</strong></a><p>A comprehensive resource for FreeBSD users</p></li>
<li><a href=https://example.com/en/books/faq/><strong>Frequently Asked Questions for FreeBSD</strong></a><p>Frequently Asked Questions</p></li>
</ul>
</main></body></html>`

const articlesHTML = `<!doctype html><html><body><main>
<ul class=documents-list>
<li><a href=https://example.com/en/articles/contributing/><strong>Contributing to FreeBSD</strong></a><p>How to contribute to the FreeBSD Project</p></li>
<li><a href=https://example.com/en/articles/linux-users/><strong>FreeBSD Quickstart Guide for Linux Users</strong></a><p>Familiarize Linux users with FreeBSD basics</p></li>
</ul>
</main></body></html>`

func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			t.Errorf("request to %s carried no User-Agent", r.URL.Path)
		}
		switch {
		case strings.HasSuffix(r.URL.Path, "/books/") || strings.HasSuffix(r.URL.Path, "/books"):
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(booksHTML))
		case strings.HasSuffix(r.URL.Path, "/articles/") || strings.HasSuffix(r.URL.Path, "/articles"):
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(articlesHTML))
		default:
			http.NotFound(w, r)
		}
	}))
	return srv
}

func TestDocs(t *testing.T) {
	srv := newTestServer(t)
	defer srv.Close()

	cfg := freebsddocs.DefaultConfig()
	cfg.BaseURL = srv.URL
	cfg.Rate = 0
	c := freebsddocs.NewClient(cfg)

	docs, err := c.Docs(context.Background(), 0)
	if err != nil {
		t.Fatalf("Docs: %v", err)
	}
	if len(docs) != 4 {
		t.Errorf("got %d docs, want 4", len(docs))
	}

	// Check first book
	if docs[0].Title != "FreeBSD Handbook" {
		t.Errorf("docs[0].Title = %q, want FreeBSD Handbook", docs[0].Title)
	}
	if docs[0].Type != "book" {
		t.Errorf("docs[0].Type = %q, want book", docs[0].Type)
	}
	if docs[0].URL == "" {
		t.Error("docs[0].URL is empty")
	}

	// Check first article
	found := false
	for _, d := range docs {
		if d.Type == "article" {
			found = true
			if d.Title == "" {
				t.Error("article has empty title")
			}
			break
		}
	}
	if !found {
		t.Error("no articles in results")
	}
}

func TestDocsLimit(t *testing.T) {
	srv := newTestServer(t)
	defer srv.Close()

	cfg := freebsddocs.DefaultConfig()
	cfg.BaseURL = srv.URL
	cfg.Rate = 0
	c := freebsddocs.NewClient(cfg)

	docs, err := c.Docs(context.Background(), 2)
	if err != nil {
		t.Fatalf("Docs: %v", err)
	}
	if len(docs) != 2 {
		t.Errorf("got %d docs, want 2", len(docs))
	}
}

func TestSearch(t *testing.T) {
	srv := newTestServer(t)
	defer srv.Close()

	cfg := freebsddocs.DefaultConfig()
	cfg.BaseURL = srv.URL
	cfg.Rate = 0
	c := freebsddocs.NewClient(cfg)

	results, err := c.Search(context.Background(), "handbook", 0)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) != 1 {
		t.Errorf("got %d results, want 1", len(results))
	}
	if len(results) > 0 && results[0].Title != "FreeBSD Handbook" {
		t.Errorf("result[0].Title = %q", results[0].Title)
	}
}

func TestSearchCaseInsensitive(t *testing.T) {
	srv := newTestServer(t)
	defer srv.Close()

	cfg := freebsddocs.DefaultConfig()
	cfg.BaseURL = srv.URL
	cfg.Rate = 0
	c := freebsddocs.NewClient(cfg)

	results, err := c.Search(context.Background(), "LINUX", 0)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) == 0 {
		t.Error("expected at least one result for LINUX query")
	}
}

func TestSearchLimit(t *testing.T) {
	srv := newTestServer(t)
	defer srv.Close()

	cfg := freebsddocs.DefaultConfig()
	cfg.BaseURL = srv.URL
	cfg.Rate = 0
	c := freebsddocs.NewClient(cfg)

	// "freebsd" appears in most titles
	results, err := c.Search(context.Background(), "freebsd", 1)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) != 1 {
		t.Errorf("got %d results, want 1", len(results))
	}
}

func TestRetriesOn503(t *testing.T) {
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if hits < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(booksHTML))
	}))
	defer srv.Close()

	cfg := freebsddocs.DefaultConfig()
	cfg.BaseURL = srv.URL
	cfg.Rate = 0
	cfg.Retries = 5
	c := freebsddocs.NewClient(cfg)

	// Fetch just books — hits /en/books/ which recovers on 3rd attempt
	docs, err := c.Docs(context.Background(), 0)
	if err != nil {
		t.Fatalf("Docs after retries: %v", err)
	}
	// books page recovered; articles page will 503 then recover too
	// (we just care that retries work and we got docs)
	if len(docs) == 0 {
		t.Error("expected docs after retries")
	}
}

func TestDefaultConfig(t *testing.T) {
	cfg := freebsddocs.DefaultConfig()
	if cfg.BaseURL != "https://docs.freebsd.org" {
		t.Errorf("BaseURL = %q", cfg.BaseURL)
	}
	if cfg.Rate <= 0 {
		t.Error("Rate should be positive")
	}
	if cfg.Retries <= 0 {
		t.Error("Retries should be positive")
	}
	if cfg.UserAgent == "" {
		t.Error("UserAgent is empty")
	}
}
