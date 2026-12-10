package routes

import (
	"log/slog"
	"os"

	"go.laravel.com/config"
	"go.laravel.com/routing"

	"app/cms"
	"app/wordpress"
)

// WordPress hands every request the Go app hasn't claimed to WordPress. A
// wildcard is the least specific route, so a route in web.go wins over it,
// and a method web.go doesn't claim on a path (a form POST to /about/) still
// reaches WordPress. When CMS_URL is set, the Laravel CMS answers the public
// pages it has imported first (see cms.Handler).
func WordPress(site *wordpress.Site) func(route *routing.Router, cfg *config.Config) {
	return func(route *routing.Router, cfg *config.Config) {
		unclaimed := cms.Handler(os.Getenv("CMS_URL"), site.PHP, slog.Default())
		route.Handle("/", unclaimed)
		route.Handle("/{path...}", unclaimed)
	}
}
