package services

import (
	"context"

	laravel "go.laravel.com"

	"app/wordpress"
)

type Services struct {
	WordPress *wordpress.Site
}

func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}
