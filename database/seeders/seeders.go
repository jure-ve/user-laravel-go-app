package seeders

import (
	"context"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/model"

	"app/models"
)

var All = []laravel.Seeder{
	{Name: "database", Run: database, WithoutEvents: true},
}

func database(ctx context.Context) error {
	password, err := hash.Make(ctx, "admin123")
	if err != nil {
		return err
	}

	_, _, err = model.FirstOrCreate[models.User](ctx,
		db.Values{"username": "admin"},
		db.Values{
			"email":    "admin@example.com",
			"password": password,
			"role":     models.RoleAdmin,
		},
	)

	return err
}
