package routes

import (
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/pages"
)

// Web holds the pages moved from WordPress. Every other request, wp-admin
// included, falls through to WordPress (see WordPress).
func Web(route *routing.Router, cfg *config.Config) {
	route = route.Middleware(servedByGo{})

	route.Get("/about", pages.Show)
}

type servedByGo struct{}

func (servedByGo) Handle(r *web.Request, next web.Next) *web.Response {
	res := next(r)
	res.Header.Set("X-Served-By", "go")
	return res
}
