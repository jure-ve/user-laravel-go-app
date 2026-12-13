package users

import (
	"context"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
)

type StoreUser struct {
	Username string `json:"username"`
	Email    string `json:"email" transform:"lowercase"`
	Password string `json:"password"`
}

func (StoreUser) Authorize(r *web.Request) error {
	return auth.Authorize(r, models.CreateUser())
}

func (f *StoreUser) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Username,
			rule.Required,
			rule.Min(3).Message("Username must be at least 3 characters"),
			model.Unique[models.User]().Message("Username already exists"),
		),
		rule.Field(&f.Email,
			rule.Required,
			rule.Email.Message("Invalid email address"),
			model.Unique[models.User]().Message("Email already exists"),
		),
		rule.Field(&f.Password,
			rule.Required,
			rule.Password,
			hash.Password,
		),
	)
}

type UpdateUser struct {
	Username string           `json:"username"`
	Email    string           `json:"email" transform:"lowercase"`
	Password *string          `json:"password"`
	Role     *models.UserRole `json:"role"`

	target models.User
}

func (f UpdateUser) Authorize(r *web.Request) error {
	return auth.Authorize(r, models.UpdateUser(&f.target))
}

func (f *UpdateUser) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Username,
			rule.Required,
			rule.Min(3).Message("Username must be at least 3 characters"),
			model.Unique[models.User]().Ignore(f.target).Message("Username already exists"),
		),
		rule.Field(&f.Email,
			rule.Required,
			rule.Email.Message("Invalid email address"),
			model.Unique[models.User]().Ignore(f.target).Message("Email already exists"),
		),
		rule.Field(&f.Password,
			rule.Password,
			hash.Password,
		),
		rule.Field(&f.Role,
			rule.In(models.RoleAdmin, models.RoleUser),
		),
	)
}

type IndexPage struct {
	Users         []models.User
	CurrentUserID int64
}

type EditPage struct {
	Target      models.User
	EditingSelf bool
}

func Index(r *web.Request) *web.Response {
	if err := auth.Authorize(r, models.ViewAnyUser()); err != nil {
		return web.Fail(err)
	}

	list, err := model.Query[models.User]().OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	if r.ExpectsJSON() {
		return web.JSON(list)
	}

	return web.View("users.index", IndexPage{
		Users:         list,
		CurrentUserID: models.CurrentUser(r).ID,
	})
}

func Create(r *web.Request) *web.Response {
	if err := auth.Authorize(r, models.CreateUser()); err != nil {
		return web.Fail(err)
	}

	return web.View("users.create", nil)
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[StoreUser]()
	if err != nil {
		return web.Fail(err)
	}

	hashed, err := hash.Make(r, form.Password)
	if err != nil {
		return web.Fail(err)
	}

	user := models.User{
		Username: form.Username,
		Email:    form.Email,
		Password: hashed,
	}
	if err := model.Create(r, &user); err != nil {
		return web.Fail(err)
	}

	if r.ExpectsJSON() {
		return web.Created(user)
	}

	return web.RedirectRoute("home").With("status", "User created successfully")
}

func Edit(r *web.Request) *web.Response {
	target, err := model.FromRoute[models.User](r, "user")
	if err != nil {
		return web.Fail(err)
	}

	if err := auth.Authorize(r, models.UpdateUser(&target)); err != nil {
		return web.Fail(err)
	}

	return web.View("users.edit", EditPage{
		Target:      target,
		EditingSelf: models.CurrentUser(r).ID == target.ID,
	})
}

func Update(r *web.Request) *web.Response {
	target, err := model.FromRoute[models.User](r, "user")
	if err != nil {
		return web.Fail(err)
	}

	form := UpdateUser{target: target}
	if err := r.ValidateInto(&form); err != nil {
		return web.Fail(err)
	}

	if form.Role != nil {
		if err := auth.Authorize(r, models.SetUserRole(&target, *form.Role)); err != nil {
			return web.Fail(err)
		}
	}

	values := db.Values{
		"username": form.Username,
		"email":    form.Email,
	}

	if form.Password != nil {
		hashed, err := hash.Make(r, *form.Password)
		if err != nil {
			return web.Fail(err)
		}
		values["password"] = hashed
	}

	if form.Role != nil {
		values["role"] = *form.Role
	}

	if err := model.Update(r, &target, values); err != nil {
		return web.Fail(err)
	}

	if r.ExpectsJSON() {
		return web.JSON(target)
	}

	return web.RedirectRoute("home").With("status", "User updated successfully")
}

func Destroy(r *web.Request) *web.Response {
	target, err := model.FromRoute[models.User](r, "user")
	if err != nil {
		return web.Fail(err)
	}

	if err := auth.Authorize(r, models.DeleteUser(&target)); err != nil {
		return web.Fail(err)
	}

	deletedID := target.ID
	err = db.Transaction(r, func(ctx context.Context) error {
		if err := model.Delete(ctx, &target); err != nil {
			return err
		}

		_, err := db.Table("sessions").WhereEq("user_id", deletedID).Delete(ctx)
		return err
	})
	if err != nil {
		return web.Fail(err)
	}

	if r.ExpectsJSON() {
		return web.NoContent()
	}

	return web.RedirectRoute("home").With("status", "User deleted successfully")
}
