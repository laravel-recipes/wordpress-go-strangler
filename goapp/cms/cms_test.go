package cms

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPagesTheCMSCannotFullyServeFallThroughToWordPress(t *testing.T) {
	var asked []string
	cms := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Path)
		if r.Header.Get("Cookie") != "" || r.Host != "acme.test" {
			t.Errorf("CMS got cookie %q and host %q", r.Header.Get("Cookie"), r.Host)
		}
		switch r.URL.Path {
		case "/about/team/":
			http.SetCookie(w, &http.Cookie{Name: "laravel_session", Value: "cms"})
			io.WriteString(w, "cms team")
		case "/contact/":
			w.Header().Set(Unrendered, "shortcode contact-form-7")
			io.WriteString(w, "cms contact without its form")
		case "/about-us":
			w.Header().Set("Location", "/about/")
			w.WriteHeader(http.StatusMovedPermanently)
		case "/broken/":
			http.Error(w, "boom", http.StatusInternalServerError)
		default:
			http.NotFound(w, r)
		}
	}))
	defer cms.Close()
	wp := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "wordpress "+r.URL.Path)
	})
	handler := Handler(cms.URL, wp, slog.New(slog.DiscardHandler))

	for _, c := range []struct {
		method, uri, body, location string
		status                      int
		askedCMS                    bool
	}{
		{"GET", "/about/team/", "cms team", "", 200, true},
		{"GET", "/contact/", "wordpress /contact/", "", 200, true},
		{"GET", "/about-us", "", "/about/", 301, true},
		{"GET", "/category/news/", "wordpress /category/news/", "", 200, true},
		{"GET", "/broken/", "wordpress /broken/", "", 200, true},
		{"GET", "/?s=boiler", "wordpress /", "", 200, false},
		{"GET", "/wp-admin/", "wordpress /wp-admin/", "", 200, false},
		{"GET", "/xmlrpc.php", "wordpress /xmlrpc.php", "", 200, false},
		{"POST", "/contact/", "wordpress /contact/", "", 200, false},
	} {
		asked = nil
		req := httptest.NewRequest(c.method, "http://acme.test"+c.uri, nil)
		req.AddCookie(&http.Cookie{Name: "wordpress_logged_in_abc", Value: "secret"})
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)

		if res.Code != c.status || res.Body.String() != c.body || res.Header().Get("Location") != c.location {
			t.Errorf("%s %s: got %d %q location %q", c.method, c.uri, res.Code, res.Body.String(), res.Header().Get("Location"))
		}
		if (len(asked) > 0) != c.askedCMS {
			t.Errorf("%s %s: asked the CMS %v, want %v", c.method, c.uri, asked, c.askedCMS)
		}
		if res.Header().Get("Set-Cookie") != "" {
			t.Errorf("%s %s: passed on the CMS's cookie", c.method, c.uri)
		}
	}
}

func TestKeepsTheTrailingSlashTheRouterTrimmed(t *testing.T) {
	var path string
	cms := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { path = r.URL.Path }))
	defer cms.Close()
	req := httptest.NewRequest("GET", "/about/team/", nil)
	req.URL.Path = "/about/team"
	Handler(cms.URL, http.NotFoundHandler(), slog.Default()).ServeHTTP(httptest.NewRecorder(), req)
	if path != "/about/team/" {
		t.Errorf("the CMS was asked for %q", path)
	}
}

func TestWordPressServesEverythingWhenTheCMSIsDown(t *testing.T) {
	cms := httptest.NewServer(http.NotFoundHandler())
	cms.Close()
	res := httptest.NewRecorder()
	wp := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "wordpress") })
	Handler(cms.URL, wp, slog.New(slog.DiscardHandler)).ServeHTTP(res, httptest.NewRequest("GET", "/about/team/", nil))
	if res.Body.String() != "wordpress" {
		t.Errorf("got %q", res.Body.String())
	}
}
