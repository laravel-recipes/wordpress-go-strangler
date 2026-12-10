package routes

import (
	"go.laravel.com/config"
	"go.laravel.com/routing"

	"app/wordpress"
)

// WordPress hands every request the Go app hasn't claimed to WordPress. A
// wildcard is the least specific route, so a route in web.go wins over it,
// and a method web.go doesn't claim on a path (a form POST to /about/) still
// reaches WordPress.
func WordPress(site *wordpress.Site) func(route *routing.Router, cfg *config.Config) {
	return func(route *routing.Router, cfg *config.Config) {
		route.Handle("/", site.PHP)
		route.Handle("/{path...}", site.PHP)
	}
}
