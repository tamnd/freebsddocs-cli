// Package freebsddocs is the library behind the fbsd command line:
// the HTTP client, request shaping, and the typed data models for the
// FreeBSD documentation portal at https://docs.freebsd.org.
//
// The Client sets a real User-Agent, paces requests so a busy session stays
// polite, and retries transient failures (429 and 5xx). Build your endpoint
// calls and HTML parsing on top of it.
package freebsddocs

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// DefaultUserAgent identifies the client to FreeBSD docs servers.
const DefaultUserAgent = "fbsd/dev (+https://github.com/tamnd/freebsddocs-cli)"

// Config holds constructor parameters for the client.
type Config struct {
	// BaseURL is the root of the documentation site.
	BaseURL   string
	Rate      time.Duration
	Retries   int
	UserAgent string
}

// DefaultConfig returns sensible defaults.
func DefaultConfig() Config {
	return Config{
		BaseURL:   "https://docs.freebsd.org",
		Rate:      200 * time.Millisecond,
		Retries:   3,
		UserAgent: DefaultUserAgent,
	}
}

// Client talks to the FreeBSD docs site over HTTP.
type Client struct {
	cfg  Config
	http *http.Client
	last time.Time
}

// NewClient returns a Client ready to use.
func NewClient(cfg Config) *Client {
	if cfg.BaseURL == "" {
		cfg.BaseURL = DefaultConfig().BaseURL
	}
	if cfg.UserAgent == "" {
		cfg.UserAgent = DefaultUserAgent
	}
	return &Client{
		cfg:  cfg,
		http: &http.Client{Timeout: 30 * time.Second},
	}
}

// Doc represents a single FreeBSD documentation item (book or article).
type Doc struct {
	Title       string `json:"title"`
	Type        string `json:"type"` // "book" or "article"
	Slug        string `json:"slug"`
	Description string `json:"description"`
	URL         string `json:"url"`
}

// Docs fetches the list of available books and articles from the FreeBSD
// documentation portal. If limit <= 0, all found documents are returned.
func (c *Client) Docs(ctx context.Context, limit int) ([]Doc, error) {
	books, err := c.fetchDocList(ctx, "/en/books/", "book")
	if err != nil {
		return nil, fmt.Errorf("books: %w", err)
	}
	articles, err := c.fetchDocList(ctx, "/en/articles/", "article")
	if err != nil {
		return nil, fmt.Errorf("articles: %w", err)
	}

	out := make([]Doc, 0, len(books)+len(articles))
	out = append(out, books...)
	out = append(out, articles...)

	if limit > 0 && limit < len(out) {
		out = out[:limit]
	}
	return out, nil
}

// Search returns documents whose title or description contains query
// (case-insensitive). If limit <= 0, all matches are returned.
func (c *Client) Search(ctx context.Context, query string, limit int) ([]Doc, error) {
	docs, err := c.Docs(ctx, 0)
	if err != nil {
		return nil, err
	}
	q := strings.ToLower(query)
	var out []Doc
	for _, d := range docs {
		if strings.Contains(strings.ToLower(d.Title), q) ||
			strings.Contains(strings.ToLower(d.Description), q) {
			out = append(out, d)
			if limit > 0 && len(out) >= limit {
				break
			}
		}
	}
	return out, nil
}

// fetchDocList fetches a listing page (books or articles) and parses the
// <ul class=documents-list> items into Doc records.
func (c *Client) fetchDocList(ctx context.Context, path, docType string) ([]Doc, error) {
	body, err := c.get(ctx, c.cfg.BaseURL+path)
	if err != nil {
		return nil, err
	}
	return parseDocList(string(body), docType, c.cfg.BaseURL), nil
}

// parseDocList extracts Doc records from the HTML of a books or articles page.
// The page structure is:
//
//	<ul class=documents-list>
//	  <li><a href=URL><strong>Title</strong></a><p>Description</p></li>
//	  ...
//	</ul>
//
// No external HTML parser is used; stdlib strings only.
func parseDocList(html, docType, baseURL string) []Doc {
	// Locate the documents list
	listStart := strings.Index(html, `class=documents-list`)
	if listStart == -1 {
		listStart = strings.Index(html, `class="documents-list"`)
	}
	if listStart == -1 {
		return nil
	}
	// Find opening <ul
	ulStart := strings.LastIndex(html[:listStart], "<ul")
	if ulStart == -1 {
		ulStart = listStart
	}
	// Find closing </ul>
	ulEnd := strings.Index(html[listStart:], "</ul>")
	if ulEnd == -1 {
		return nil
	}
	chunk := html[ulStart : listStart+ulEnd]

	var docs []Doc
	// Split on <li> to process each entry
	items := strings.Split(chunk, "<li>")
	for _, item := range items[1:] { // skip first empty segment
		d := parseDocItem(item, docType, baseURL)
		if d.Title != "" && d.URL != "" {
			docs = append(docs, d)
		}
	}
	return docs
}

// parseDocItem parses one <li> block into a Doc.
func parseDocItem(item, docType, baseURL string) Doc {
	var d Doc
	d.Type = docType

	// Extract href from the first <a href=...> or <a href="...">
	aIdx := strings.Index(item, "<a href")
	if aIdx == -1 {
		return d
	}
	rest := item[aIdx+7:] // after "<a href"
	// skip optional space and =
	rest = strings.TrimLeft(rest, " =")
	var rawURL string
	if strings.HasPrefix(rest, `"`) {
		end := strings.Index(rest[1:], `"`)
		if end == -1 {
			return d
		}
		rawURL = rest[1 : end+1]
	} else {
		// unquoted attribute value
		end := strings.IndexAny(rest, " \t\n\r>")
		if end == -1 {
			return d
		}
		rawURL = rest[:end]
	}

	if rawURL == "" {
		return d
	}
	// Make absolute
	if strings.HasPrefix(rawURL, "/") {
		rawURL = baseURL + rawURL
	}
	d.URL = rawURL

	// Extract slug from URL: last path segment
	parts := strings.Split(strings.TrimRight(rawURL, "/"), "/")
	if len(parts) > 0 {
		d.Slug = parts[len(parts)-1]
	}

	// Extract title from <strong>...</strong>
	sIdx := strings.Index(item, "<strong>")
	eIdx := strings.Index(item, "</strong>")
	if sIdx != -1 && eIdx != -1 && eIdx > sIdx {
		d.Title = strings.TrimSpace(item[sIdx+8 : eIdx])
	}

	// Extract description from first <p>...</p> after the </a>
	closeA := strings.Index(item, "</a>")
	if closeA != -1 {
		afterA := item[closeA:]
		pStart := strings.Index(afterA, "<p>")
		pEnd := strings.Index(afterA, "</p>")
		if pStart != -1 && pEnd != -1 && pEnd > pStart {
			d.Description = strings.TrimSpace(afterA[pStart+3 : pEnd])
		}
	}

	return d
}

// get fetches a URL with pacing and retries.
func (c *Client) get(ctx context.Context, url string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt <= c.cfg.Retries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff(attempt)):
			}
		}
		body, retry, err := c.do(ctx, url)
		if err == nil {
			return body, nil
		}
		lastErr = err
		if !retry {
			return nil, err
		}
	}
	return nil, fmt.Errorf("get %s: %w", url, lastErr)
}

func (c *Client) do(ctx context.Context, url string) ([]byte, bool, error) {
	c.pace()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", c.cfg.UserAgent)
	req.Header.Set("Accept", "text/html")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, true, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return nil, true, fmt.Errorf("http %d", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("http %d", resp.StatusCode)
	}

	b, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, true, err
	}
	return b, false, nil
}

// pace blocks until at least Rate has elapsed since the previous request.
func (c *Client) pace() {
	if c.cfg.Rate <= 0 {
		return
	}
	if wait := c.cfg.Rate - time.Since(c.last); wait > 0 {
		time.Sleep(wait)
	}
	c.last = time.Now()
}

func backoff(attempt int) time.Duration {
	d := time.Duration(attempt) * 500 * time.Millisecond
	if d > 5*time.Second {
		d = 5 * time.Second
	}
	return d
}
