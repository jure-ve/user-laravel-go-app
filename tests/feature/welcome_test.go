package feature_test

import (
	"testing"

	"app/tests"
)

func TestTheWelcomePageRenders(t *testing.T) {
	client := tests.New(t)

	client.Get("/").
		AssertOK().
		AssertViewIs("welcome").
		AssertSee("Welcome to User App").
		AssertSee("Log in")
}

func TestUnknownRouteReturnsNotFound(t *testing.T) {
	client := tests.New(t)

	client.Get("/nonexistent-route").AssertNotFound()
}
