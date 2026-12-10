package bootstrap

import (
	"net/url"
	"os"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/middleware"

	"app/commands"
	"app/database/schema"
	"app/resources"
	"app/routes"
	"app/services"
	"app/wordpress"
)

func Options(site *wordpress.Site) laravel.Options {
	return laravel.Options{
		Routes: laravel.Routes{
			Web:    routes.Web,
			Bare:   routes.WordPress(site),
			Health: "/up",
		},
		// The portal's proxy connects over loopback and ends TLS. Trusting
		// it keeps X-Forwarded-Proto, which WordPress needs to see HTTPS.
		// (Laravel Cloud trusts its proxy by default.)
		Middleware: func(m *laravel.Middleware, cfg *config.Config) {
			m.Proxies = append(m.Proxies, "127.0.0.0/8", "::1")
			// A proxy in front of WordPress, such as the Laravel CMS, reaches
			// it on a hostname of its own, which production would refuse.
			if origin := os.Getenv("ORIGIN_HOST"); origin != "" {
				site, _ := url.Parse(os.Getenv("APP_URL"))
				m.Replace(middleware.TrustHosts{Hosts: []string{site.Hostname(), "*." + site.Hostname(), origin}})
			}
		},
		Configure: func(cfg *config.Config, env *config.Env) {
			// Laravel Cloud sets DB_CONNECTION=mysql for Laravel PHP's
			// config; Laravel for Go has no connection by that name.
			if _, ok := cfg.Database.Connections[cfg.Database.Default]; !ok {
				cfg.Database.Default = ""
			}
		},
		Views: resources.Views,

		// WordPress's own database: the Go side reads its tables and owns none.
		Drivers: []db.Driver{mysql.Driver},
		Schema:  schema.Dumps,

		Commands: commands.All,
		Schedule: commands.Schedule,

		Services: laravel.BuildServices(func(env *config.Env, app *laravel.App) services.Services {
			return services.Services{WordPress: site}
		}),
	}
}
