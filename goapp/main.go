package main

import (
	"log/slog"

	laravel "go.laravel.com"

	"app/bootstrap"
	"app/wordpress"
)

func main() {
	site, stop := wordpress.Boot(slog.Default())
	defer stop()

	laravel.Run(bootstrap.Options(site))
}
