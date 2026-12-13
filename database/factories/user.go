package factories

import (
	"go.laravel.com/factory"

	"app/models"
)

var User = factory.New(func(fake *factory.Faker) models.User {
	return models.User{
		Username: fake.Unique().UserName(),
		Email:    fake.Unique().Email(),
		Password: fake.Password(),
		Role:     models.RoleUser,
	}
})

func Admin(_ *factory.Faker, user *models.User) {
	user.Role = models.RoleAdmin
}
