package routes

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/sessions"
	"app/handlers/users"
	"app/handlers/welcome"
)

func Web(route *routing.Router, cfg *config.Config) {
	route.Get("/", welcome.Show).Name("welcome")

	route.Middleware(auth.RedirectIfAuthenticated{}).Group(func(route *routing.Router) {
		route.Get("/login", sessions.Create).Name("login")
		route.Post("/login", sessions.Store).Name("login.store")
	})

	route.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
		route.Post("/logout", sessions.Destroy).Name("logout")

		route.Get("/users", users.Index).Name("home")
		route.Get("/users/create", users.Create).Name("users.create")
		route.Post("/users", users.Store).Name("users.store")
		route.Get("/users/{user}/edit", users.Edit).Name("users.edit")
		route.Put("/users/{user}", users.Update).Name("users.update")
		route.Delete("/users/{user}", users.Destroy).Name("users.destroy")
	})

	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	}).Without(middleware.ValidateCSRFToken{})
}
