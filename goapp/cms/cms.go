// Package cms puts the Laravel CMS in front of WordPress. The CMS serves the
// public pages it has imported, and WordPress keeps everything else: its
// admin, login, files, forms, searches, and any page the CMS can't fully
// render yet.
package cms

import (
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"app/wordpress"
)

// Unrendered is the header the CMS sets on a page that uses a shortcode or
// block it has no renderer for, such as a plugin's form.
const Unrendered = "X-Cms-Unrendered"

// Handler asks the CMS at base (such as http://127.0.0.1:8100) for each
// public page and falls back to wordpress when the CMS doesn't have it, can't
// render all of it, or is down. An empty base sends everything to wordpress.
func Handler(base string, wp http.Handler, logger *slog.Logger) http.Handler {
	if base == "" {
		return wp
	}
	base = strings.TrimRight(base, "/")
	client := &http.Client{
		Timeout: 5 * time.Second,
		// The visitor follows the CMS's redirects, not the Go app.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r = wordpress.Untrimmed(r)
		if !public(r) {
			wp.ServeHTTP(w, r)
			return
		}
		res, body, err := fetch(client, base, r)
		if err != nil {
			logger.Warn("CMS unavailable, serving WordPress", "path", r.URL.Path, "error", err)
			wp.ServeHTTP(w, r)
			return
		}
		if res.StatusCode == http.StatusNotFound || res.StatusCode >= 500 || res.Header.Get(Unrendered) != "" {
			wp.ServeHTTP(w, r)
			return
		}

		for name, values := range res.Header {
			// Both apps are Laravel apps with session cookies of their
			// own; the CMS's public pages don't need one.
			if name == "Set-Cookie" {
				continue
			}
			w.Header()[name] = values
		}
		w.Header().Set("X-Served-By", "cms")
		w.WriteHeader(res.StatusCode)
		w.Write(body)
	})
}

// public reports whether the CMS may answer r: a plain page view. WordPress
// keeps form posts, its own paths, PHP files, and URLs with a query string
// (searches, previews, ?p=123 links), whose meaning the CMS doesn't know.
func public(r *http.Request) bool {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return false
	}
	path := r.URL.Path
	return r.URL.RawQuery == "" && !strings.HasPrefix(path, "/wp-") && !strings.HasSuffix(path, ".php")
}

// fetch asks the CMS for r's path as the visitor's browser would, minus its
// cookies: WordPress's login cookie is no business of the CMS's.
func fetch(client *http.Client, base string, r *http.Request) (*http.Response, []byte, error) {
	req, err := http.NewRequestWithContext(r.Context(), r.Method, base+r.URL.EscapedPath(), nil)
	if err != nil {
		return nil, nil, err
	}
	for _, name := range []string{"Accept", "Accept-Language", "User-Agent", "If-None-Match", "If-Modified-Since"} {
		if value := r.Header.Get(name); value != "" {
			req.Header.Set(name, value)
		}
	}
	// The CMS builds canonical links and redirects from the visitor's host.
	req.Host = r.Host
	proto := r.Header.Get("X-Forwarded-Proto")
	if proto == "" {
		proto = "http"
		if r.TLS != nil {
			proto = "https"
		}
	}
	req.Header.Set("X-Forwarded-Proto", proto)
	req.Header.Set("X-Forwarded-Host", r.Host)

	res, err := client.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 16<<20))
	if err != nil {
		return nil, nil, err
	}
	return res, body, nil
}
