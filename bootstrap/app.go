package bootstrap

import (
	"context"
	"html/template"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/validation/rule"

	"app/database/migrations"
	"app/database/schema"
	"app/database/seeders"
	"app/models"
	"app/resources"
	"app/routes"
)

func Options() laravel.Options {
	return laravel.Options{
		Routes: laravel.Routes{
			Web:    routes.Web,
			API:    routes.API,
			Health: "/up",
		},
		Middleware: func(m *laravel.Middleware, cfg *config.Config) {
			m.Web.Append(auth.Session[models.User]{Username: "username"})
		},
		Views: resources.Views,
		ViewFuncs: func(_ context.Context) template.FuncMap {
			return template.FuncMap{
				"createUser": models.CreateUser,
				"deleteUser": func(user models.User) auth.Ability[models.User] {
					return models.DeleteUser(&user)
				},
			}
		},
		Password: rule.Password.Min(12).Message("Password must be at least 12 characters"),

		Drivers:    []db.Driver{sqlite.Driver},
		Migrations: migrations.All,
		Schema:     schema.Dumps,
		Seeders:    seeders.All,
	}
}
