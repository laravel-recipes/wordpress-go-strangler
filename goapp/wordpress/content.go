package wordpress

import (
	"context"
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"net/http/httptest"
	"net/url"
)

// Page is a page as WordPress renders it: the title and content after every
// filter (blocks, shortcodes, plugins' output), and the <head> tags Yoast SEO
// would print, so the Go side owns the layout and WordPress keeps owning the
// content until it moves.
type Page struct {
	ID       int64
	Title    template.HTML
	Content  template.HTML
	SEOHead  template.HTML
	Modified string
}

// Page asks the embedded WordPress for a published page through its REST
// API, in-process: no network hop and no visitor cookies, so it's the guest
// rendering every visitor gets. It keeps the visitor's host and scheme, so
// links in the content point where WordPress's own pages would.
func (s *Site) Page(ctx context.Context, visitor *http.Request, slug string) (*Page, error) {
	query := url.Values{"slug": {slug}, "_fields": {"id,title,content,modified_gmt,yoast_head"}}
	req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/wp-json/wp/v2/pages?"+query.Encode(), nil)
	req.Host = visitor.Host
	req.Header.Set("X-Forwarded-Proto", visitor.Header.Get("X-Forwarded-Proto"))
	res := httptest.NewRecorder()
	s.PHP.ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		return nil, fmt.Errorf("wordpress: REST pages answered %d: %.200s", res.Code, res.Body.String())
	}

	var pages []struct {
		ID       int64                     `json:"id"`
		Title    struct{ Rendered string } `json:"title"`
		Content  struct{ Rendered string } `json:"content"`
		Modified string                    `json:"modified_gmt"`
		Yoast    string                    `json:"yoast_head"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &pages); err != nil {
		return nil, fmt.Errorf("wordpress: REST pages: %w", err)
	}
	if len(pages) == 0 {
		return nil, nil
	}
	p := pages[0]
	// WordPress already escaped and filtered these for output, as the theme would print them.
	return &Page{
		ID:       p.ID,
		Title:    template.HTML(p.Title.Rendered),
		Content:  template.HTML(p.Content.Rendered),
		SEOHead:  template.HTML(p.Yoast),
		Modified: p.Modified,
	}, nil
}
