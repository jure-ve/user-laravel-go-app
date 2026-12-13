package feature_test

import (
	"fmt"
	"net/http"
	"net/url"
	"sync"
	"testing"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/laraveltest"
	"go.laravel.com/middleware"
	"go.laravel.com/model"
	"go.laravel.com/rate"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func createAdminAndUser(client *laraveltest.Client) (models.User, models.User) {
	admin := client.Create(factories.User.State(factories.Admin))
	regular := client.Create(factories.User)
	return admin, regular
}

func createUserWithPassword(t *testing.T, client *laraveltest.Client, username, email, password string, role models.UserRole) models.User {
	t.Helper()

	hashed, err := hash.Make(client.Context(), password)
	if err != nil {
		t.Fatal(err)
	}

	user := models.User{
		Username: username,
		Email:    email,
		Password: hashed,
		Role:     role,
	}
	if err := model.Create(client.Context(), &user); err != nil {
		t.Fatal(err)
	}

	return user
}

// --- UserPolicy rules (unit tests) -----------------------------------------

func TestRegularUsersCannotManageUsers(t *testing.T) {
	client := tests.New(t)
	admin, actor := createAdminAndUser(client)
	ctx := client.Context()

	if err := models.ViewAnyUser()(ctx, &actor); err != nil {
		t.Errorf("expected regular user to view users, got %v", err)
	}
	if err := models.CreateUser()(ctx, &actor); err == nil {
		t.Error("expected regular user not to be allowed to create users")
	}
	if err := models.UpdateUser(&admin)(ctx, &actor); err == nil {
		t.Error("expected regular user not to be allowed to update users")
	}
	if err := models.DeleteUser(&admin)(ctx, &actor); err == nil {
		t.Error("expected regular user not to be allowed to delete users")
	}
	if err := models.SetUserRole(&admin, models.RoleUser)(ctx, &actor); err == nil {
		t.Error("expected regular user not to be allowed to change roles")
	}
}

func TestAdminsCanManageOtherUsersButNotThemselves(t *testing.T) {
	client := tests.New(t)
	admin, other := createAdminAndUser(client)
	ctx := client.Context()

	if err := models.CreateUser()(ctx, &admin); err != nil {
		t.Errorf("expected admin to create users, got %v", err)
	}
	if err := models.UpdateUser(&other)(ctx, &admin); err != nil {
		t.Errorf("expected admin to update other user, got %v", err)
	}
	if err := models.DeleteUser(&other)(ctx, &admin); err != nil {
		t.Errorf("expected admin to delete other user, got %v", err)
	}
	if err := models.SetUserRole(&other, models.RoleAdmin)(ctx, &admin); err != nil {
		t.Errorf("expected admin to promote other user, got %v", err)
	}
	if err := models.SetUserRole(&other, models.RoleUser)(ctx, &admin); err != nil {
		t.Errorf("expected admin to demote other user, got %v", err)
	}

	if err := models.DeleteUser(&admin)(ctx, &admin); err == nil {
		t.Error("expected admin not to be allowed to delete themselves")
	}
	if err := models.SetUserRole(&admin, models.RoleAdmin)(ctx, &admin); err != nil {
		t.Errorf("expected admin keeping admin role to be allowed, got %v", err)
	}
	if err := models.SetUserRole(&admin, models.RoleUser)(ctx, &admin); err == nil {
		t.Error("expected admin not to be allowed to demote themselves")
	}
}

// --- Unauthenticated: 302 for web / 401 for JSON --------------------------

func TestAnonymousWebVisitToUsersRedirectsToLogin(t *testing.T) {
	client := tests.New(t)

	client.Get("/users").AssertRedirect("/login")
}

func TestAnonymousCannotListUsers(t *testing.T) {
	client := tests.New(t)

	client.GetJSON("/users").AssertUnauthorized()
}

func TestAnonymousCannotCreateUsers(t *testing.T) {
	client := tests.New(t)
	createAdminAndUser(client)

	client.PostJSON("/users", map[string]any{
		"username": "mallory",
		"email":    "mallory@example.com",
		"password": "password123456",
	}).AssertUnauthorized()

	client.AssertDatabaseCount("users", 2)
}

func TestAnonymousCannotUpdateUsers(t *testing.T) {
	client := tests.New(t)
	_, regular := createAdminAndUser(client)

	client.PutJSON(fmt.Sprintf("/users/%d", regular.ID), map[string]any{
		"username": "hacked",
		"email":    "hacked@example.com",
	}).AssertUnauthorized()
}

func TestAnonymousCannotDeleteUsers(t *testing.T) {
	client := tests.New(t)
	_, regular := createAdminAndUser(client)

	client.DeleteJSON(fmt.Sprintf("/users/%d", regular.ID)).AssertUnauthorized()

	client.AssertModelExists(&regular)
}

func TestForgedSessionCookieIsRejected(t *testing.T) {
	client := tests.New(t)
	cookieName := config.From(client.Context()).Session.Cookie

	client.WithCookie(cookieName, "00000000-0000-0000-0000-000000000000").
		GetJSON("/users").
		AssertUnauthorized()
}

// --- Regular user: read-only, cannot manage (403) -------------------------

func TestRegularUserCanListUsersInHTMLAndJSON(t *testing.T) {
	client := tests.New(t)
	admin, regular := createAdminAndUser(client)

	client.ActingAs(&regular).
		Get("/users").
		AssertOK().
		AssertViewIs("users.index").
		AssertSee(admin.Email).
		AssertSee("Read-only").
		AssertDontSee("+ New User")

	client.ActingAs(&regular).
		GetJSON("/users").
		AssertOK().
		AssertJSONFragment(map[string]any{"email": admin.Email}).
		AssertJSONMissingPath("0.password")
}

func TestRegularUserCannotAccessCreateOrEditPages(t *testing.T) {
	client := tests.New(t)
	admin, regular := createAdminAndUser(client)

	client.ActingAs(&regular).Get("/users/create").AssertForbidden()
	client.ActingAs(&regular).Get(fmt.Sprintf("/users/%d/edit", admin.ID)).AssertForbidden()
}

func TestRegularUserCannotCreateUsers(t *testing.T) {
	client := tests.New(t)
	_, regular := createAdminAndUser(client)

	client.ActingAs(&regular).
		PostJSON("/users", map[string]any{
			"username": "mallory",
			"email":    "mallory@example.com",
			"password": "password123456",
		}).
		AssertForbidden()

	client.AssertDatabaseCount("users", 2)
}

func TestRegularUserCannotDeleteUsers(t *testing.T) {
	client := tests.New(t)
	admin, regular := createAdminAndUser(client)

	client.ActingAs(&regular).
		DeleteJSON(fmt.Sprintf("/users/%d", admin.ID)).
		AssertForbidden().
		AssertJSONPath("message", "Only administrators can manage users")

	client.AssertModelExists(&admin)
}

func TestRegularUserCannotPromoteThemselves(t *testing.T) {
	client := tests.New(t)
	_, regular := createAdminAndUser(client)

	client.ActingAs(&regular).
		PutJSON(fmt.Sprintf("/users/%d", regular.ID), map[string]any{
			"username": regular.Username,
			"email":    regular.Email,
			"role":     "admin",
		}).
		AssertForbidden()

	reloaded, err := model.Find[models.User](client.Context(), regular.ID)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Role != models.RoleUser {
		t.Errorf("expected role %q, got %q", models.RoleUser, reloaded.Role)
	}
}

// --- Administrator --------------------------------------------------------

func TestAdminCanCreateUserAndRoleCannotBeMassAssigned(t *testing.T) {
	client := tests.New(t)
	admin := client.Create(factories.User.State(factories.Admin))

	client.ActingAs(&admin).
		PostJSON("/users", map[string]any{
			"username": "carlos",
			"email":    "Carlos@Example.com",
			"password": "secret_pass_12",
			"role":     "admin",
		}).
		AssertCreated().
		AssertJSONPath("username", "carlos").
		AssertJSONPath("email", "carlos@example.com").
		AssertJSONPath("role", "user")

	client.AssertDatabaseHas("users", db.Values{
		"username": "carlos",
		"email":    "carlos@example.com",
		"role":     "user",
	})
}

func TestAdminCanUpdateOtherUserAndPreservePasswordWhenBlank(t *testing.T) {
	client := tests.New(t)
	admin, regular := createAdminAndUser(client)

	client.ActingAs(&admin).
		Put(fmt.Sprintf("/users/%d", regular.ID), url.Values{
			"username": {"alice_updated"},
			"email":    {"Alice.New@Example.com"},
			"password": {""},
			"role":     {"admin"},
		}).
		AssertRedirect("/users").
		AssertSessionHas("status", "User updated successfully")

	updated, err := model.Find[models.User](client.Context(), regular.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Username != "alice_updated" {
		t.Errorf("expected username alice_updated, got %q", updated.Username)
	}
	if updated.Email != "alice.new@example.com" {
		t.Errorf("expected email alice.new@example.com, got %q", updated.Email)
	}
	if updated.Role != models.RoleAdmin {
		t.Errorf("expected role admin, got %q", updated.Role)
	}

	client.NewBrowser().
		Post("/login", url.Values{
			"username": {"alice_updated"},
			"password": {"password"},
		}).
		AssertRedirect("/users").
		AssertAuthenticatedAs(&updated)
}

func TestAdminCanDeleteOtherUsers(t *testing.T) {
	client := tests.New(t)
	admin, regular := createAdminAndUser(client)

	client.ActingAs(&admin).
		DeleteJSON(fmt.Sprintf("/users/%d", regular.ID)).
		AssertNoContent()

	client.AssertModelMissing(&regular)
}

func TestDeletingAUserRevokesTheirSessions(t *testing.T) {
	client := tests.New(t)
	createUserWithPassword(t, client, "admin_main", "admin_main@example.com", "password", models.RoleAdmin)
	regular := createUserWithPassword(t, client, "alice", "alice@example.com", "password", models.RoleUser)

	aliceBrowser := client.NewBrowser()
	aliceBrowser.Post("/login", url.Values{
		"username": {"alice"},
		"password": {"password"},
	}).AssertRedirect("/users")

	adminBrowser := client.NewBrowser()
	adminBrowser.Post("/login", url.Values{
		"username": {"admin_main"},
		"password": {"password"},
	}).AssertRedirect("/users")

	adminBrowser.DeleteJSON(fmt.Sprintf("/users/%d", regular.ID)).AssertNoContent()

	aliceBrowser.GetJSON("/users").AssertUnauthorized()
}

func TestAdminCannotDeleteThemselves(t *testing.T) {
	client := tests.New(t)
	admin := client.Create(factories.User.State(factories.Admin))

	client.ActingAs(&admin).
		DeleteJSON(fmt.Sprintf("/users/%d", admin.ID)).
		AssertForbidden().
		AssertJSONPath("message", "You cannot delete your own account")

	client.AssertModelExists(&admin)
}

func TestAdminCannotDemoteThemselves(t *testing.T) {
	client := tests.New(t)
	admin := client.Create(factories.User.State(factories.Admin))

	client.ActingAs(&admin).
		PutJSON(fmt.Sprintf("/users/%d", admin.ID), map[string]any{
			"username": admin.Username,
			"email":    admin.Email,
			"role":     "user",
		}).
		AssertForbidden().
		AssertJSONPath("message", "You cannot remove your own admin role")

	reloaded, err := model.Find[models.User](client.Context(), admin.ID)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Role != models.RoleAdmin {
		t.Errorf("expected role %q, got %q", models.RoleAdmin, reloaded.Role)
	}
}

func TestDuplicateUsernameOrEmailFailsValidation(t *testing.T) {
	client := tests.New(t)
	admin, regular := createAdminAndUser(client)

	client.ActingAs(&admin).
		PostJSON("/users", map[string]any{
			"username": regular.Username,
			"email":    "other@example.com",
			"password": "secret_pass_12",
		}).
		AssertUnprocessable().
		AssertInvalid("username")

	client.ActingAs(&admin).
		PostJSON("/users", map[string]any{
			"username": "new_user",
			"email":    regular.Email,
			"password": "secret_pass_12",
		}).
		AssertUnprocessable().
		AssertInvalid("email")
}

// --- Login and Logout -----------------------------------------------------

func TestWrongPasswordAndUnknownUserReturnTheSameError(t *testing.T) {
	client := tests.New(t)
	createUserWithPassword(t, client, "admin_check", "admin_check@example.com", "secret123", models.RoleAdmin)

	wrongPass := client.NewBrowser().PostJSON("/login", map[string]any{
		"username": "admin_check",
		"password": "wrong_password",
	}).AssertUnprocessable().AssertGuest()

	unknownUser := client.NewBrowser().PostJSON("/login", map[string]any{
		"username": "nonexistent_user",
		"password": "wrong_password",
	}).AssertUnprocessable().AssertGuest()

	if wrongPass.Status != unknownUser.Status {
		t.Fatalf("status mismatch: wrongPass=%d unknownUser=%d", wrongPass.Status, unknownUser.Status)
	}
	unknownUser.AssertExactJSON(wrongPass.JSON[map[string]any]())
}

func TestAuthenticatedUserVisitingLoginRedirectsToUsers(t *testing.T) {
	client := tests.New(t)
	regular := client.Create(factories.User)

	client.ActingAs(&regular).Get("/login").AssertRedirect("/users")
}

func TestLogoutInvalidatesTheSession(t *testing.T) {
	client := tests.New(t)
	createUserWithPassword(t, client, "alice", "alice@example.com", "password", models.RoleUser)

	browser := client.NewBrowser()
	browser.Post("/login", url.Values{
		"username": {"alice"},
		"password": {"password"},
	}).AssertRedirect("/users")

	browser.Post("/logout", nil).AssertRedirect("/").AssertGuest()

	browser.GetJSON("/users").AssertUnauthorized()
}

func TestLoginAndAdminManagementViewsRender(t *testing.T) {
	client := tests.New(t)
	admin, regular := createAdminAndUser(client)

	client.Get("/login").
		AssertOK().
		AssertViewIs("auth.login").
		AssertSee("Log in")

	client.ActingAs(&admin).
		Get("/users").
		AssertOK().
		AssertViewIs("users.index").
		AssertSee("+ New User").
		AssertSee(regular.Email).
		AssertSee("(you)")

	client.ActingAs(&admin).
		Get("/users/create").
		AssertOK().
		AssertViewIs("users.create").
		AssertSee("New User")

	client.ActingAs(&admin).
		Get(fmt.Sprintf("/users/%d/edit", regular.ID)).
		AssertOK().
		AssertViewIs("users.edit").
		AssertSee("Edit User").
		AssertDontSee("You cannot change your own role")

	client.ActingAs(&admin).
		Get(fmt.Sprintf("/users/%d/edit", admin.ID)).
		AssertOK().
		AssertViewIs("users.edit").
		AssertSee("You cannot change your own role")
}

func TestCrossSiteMutationIsRejected(t *testing.T) {
	client := tests.New(t)
	admin, regular := createAdminAndUser(client)

	client.ActingAs(&admin).
		WithHeader("Sec-Fetch-Site", "cross-site").
		Delete(fmt.Sprintf("/users/%d", regular.ID)).
		AssertForbidden().
		AssertHeader("X-CSRF-Error", "token-mismatch").
		AssertError(middleware.ErrCSRFTokenMismatch)

	client.AssertModelExists(&regular)
}

func TestStoreUserRejectsShortPasswordWhileLoginAllowsExistingAccounts(t *testing.T) {
	client := tests.New(t)
	admin := client.Create(factories.User.State(factories.Admin))
	createUserWithPassword(t, client, "legacy_user", "legacy@example.com", "admin123", models.RoleUser)

	client.ActingAs(&admin).
		PostJSON("/users", map[string]any{
			"username": "short_pw_user",
			"email":    "short@example.com",
			"password": "short123",
		}).
		AssertUnprocessable().
		AssertInvalid("password")

	client.NewBrowser().
		Post("/login", url.Values{
			"username": {"legacy_user"},
			"password": {"admin123"},
		}).
		AssertRedirect("/users")
}

func TestDeletingUserRollsBackWhenSessionCleanupFails(t *testing.T) {
	client := tests.New(t)
	admin, regular := createAdminAndUser(client)
	ctx := client.Context()

	if _, err := db.Exec(ctx,
		"INSERT INTO sessions (id, user_id, payload, last_activity) VALUES (?, ?, ?, ?)",
		"sess-rollback-1", regular.ID, "payload", "2026-12-05 00:00:00",
	); err != nil {
		t.Fatal(err)
	}

	if _, err := db.Exec(ctx,
		"CREATE TEMP TRIGGER fail_session_delete BEFORE DELETE ON sessions BEGIN SELECT RAISE(ABORT, 'simulated session delete failure'); END",
	); err != nil {
		t.Fatal(err)
	}

	client.ActingAs(&admin).
		DeleteJSON(fmt.Sprintf("/users/%d", regular.ID)).
		AssertInternalServerError()

	if _, err := db.Exec(ctx, "DROP TRIGGER IF EXISTS temp.fail_session_delete"); err != nil {
		t.Fatal(err)
	}

	client.AssertModelExists(&regular)
	client.AssertDatabaseHas("sessions", db.Values{
		"id":      "sess-rollback-1",
		"user_id": regular.ID,
	})
}

func TestLoginRotatesSessionIDAndSetsSecureCookieAttributes(t *testing.T) {
	client := tests.New(t)
	createUserWithPassword(t, client, "cookie_user", "cookie@example.com", "password123456", models.RoleUser)
	cookieName := config.From(client.Context()).Session.Cookie

	browser := client.NewBrowser()
	initial := browser.Get("/login").AssertOK()
	beforeCookie := initial.Cookie(cookieName)
	if beforeCookie == nil {
		t.Fatalf("expected initial %q session cookie", cookieName)
	}
	beforeXSRF := initial.Cookie("XSRF-TOKEN")
	if beforeXSRF == nil {
		t.Fatal("expected initial XSRF-TOKEN cookie")
	}

	login := browser.WithoutRedirects().Post("/login", url.Values{
		"username": {"cookie_user"},
		"password": {"password123456"},
	}).AssertRedirect("/users")
	afterCookie := login.Cookie(cookieName)
	if afterCookie == nil {
		t.Fatalf("expected rotated %q session cookie", cookieName)
	}
	afterXSRF := login.Cookie("XSRF-TOKEN")
	if afterXSRF == nil {
		t.Fatal("expected rotated XSRF-TOKEN cookie")
	}

	if beforeCookie.Value == afterCookie.Value {
		t.Error("expected session ID to rotate on login")
	}
	if beforeXSRF.Value == afterXSRF.Value {
		t.Error("expected CSRF token to rotate on login")
	}
	if !afterCookie.HttpOnly {
		t.Error("expected session cookie to be HttpOnly")
	}
	if afterCookie.SameSite != http.SameSiteLaxMode {
		t.Errorf("expected session cookie SameSite=Lax, got %v", afterCookie.SameSite)
	}
}

func TestDeletingAUserRemovesTheirDatabaseSessions(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{
		"SESSION_DRIVER": "database",
	}))
	createUserWithPassword(t, client, "admin_db_sess", "admin_db_sess@example.com", "password", models.RoleAdmin)
	regular := createUserWithPassword(t, client, "alice_db_sess", "alice_db_sess@example.com", "password", models.RoleUser)

	aliceBrowser := client.NewBrowser()
	aliceBrowser.Post("/login", url.Values{
		"username": {"alice_db_sess"},
		"password": {"password"},
	}).AssertRedirect("/users")

	client.AssertDatabaseHas("sessions", db.Values{"user_id": regular.ID})

	adminBrowser := client.NewBrowser()
	adminBrowser.Post("/login", url.Values{
		"username": {"admin_db_sess"},
		"password": {"password"},
	}).AssertRedirect("/users")

	adminBrowser.DeleteJSON(fmt.Sprintf("/users/%d", regular.ID)).AssertNoContent()

	client.AssertDatabaseMissing("sessions", db.Values{"user_id": regular.ID})

	aliceBrowser.GetJSON("/users").AssertUnauthorized()
}

func TestLoginRateLimitsFailedAttemptsAndRecoversAfterTravel(t *testing.T) {
	client := tests.New(t)
	createUserWithPassword(t, client, "rate_limited", "rate_limited@example.com", "password123456", models.RoleUser)

	client.Freeze()

	for range 10 {
		client.NewBrowser().
			WithIP("203.0.113.10").
			PostJSON("/login", map[string]any{
				"username": "rate_limited",
				"password": "wrong_password",
			}).
			AssertUnprocessable()
	}

	client.NewBrowser().
		WithIP("203.0.113.10").
		PostJSON("/login", map[string]any{
			"username": "rate_limited",
			"password": "wrong_password",
		}).
		AssertTooManyRequests().
		AssertErrorWhere(func(err *rate.TooManyAttemptsError) bool {
			return err != nil
		})

	client.NewBrowser().
		WithIP("203.0.113.11").
		Post("/login", url.Values{
			"username": {"rate_limited"},
			"password": {"password123456"},
		}).
		AssertRedirect("/users")

	client.Travel(61 * time.Second)

	client.NewBrowser().
		WithIP("203.0.113.10").
		Post("/login", url.Values{
			"username": {"rate_limited"},
			"password": {"password123456"},
		}).
		AssertRedirect("/users")
}

func TestLoginRateLimiterWorksWithDatabaseCacheAndClearsOnSuccess(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{
		"CACHE_STORE": "database",
	}))
	createUserWithPassword(t, client, "db_rate_user", "db_rate@example.com", "password123456", models.RoleUser)
	createUserWithPassword(t, client, "other_ip_user", "other_ip@example.com", "password123456", models.RoleUser)

	client.Freeze()

	for range 5 {
		client.NewBrowser().
			WithIP("203.0.113.20").
			PostJSON("/login", map[string]any{
				"username": "db_rate_user",
				"password": "wrong_password",
			}).
			AssertUnprocessable()
	}

	cacheRows, err := db.SelectOne[int64](client.Context(), "select count(*) from cache")
	if err != nil {
		t.Fatal(err)
	}
	if cacheRows == 0 {
		t.Fatal("expected database cache table to record rate-limit state")
	}

	client.NewBrowser().
		WithIP("203.0.113.20").
		Post("/login", url.Values{
			"username": {"db_rate_user"},
			"password": {"password123456"},
		}).
		AssertRedirect("/users")

	for range 10 {
		client.NewBrowser().
			WithIP("203.0.113.20").
			PostJSON("/login", map[string]any{
				"username": "db_rate_user",
				"password": "wrong_password",
			}).
			AssertUnprocessable()
	}

	client.NewBrowser().
		WithIP("203.0.113.20").
		PostJSON("/login", map[string]any{
			"username": "db_rate_user",
			"password": "wrong_password",
		}).
		AssertTooManyRequests()

	client.NewBrowser().
		WithIP("203.0.113.20").
		Post("/login", url.Values{
			"username": {"other_ip_user"},
			"password": {"password123456"},
		}).
		AssertRedirect("/users")
}

func TestDatabaseSeederIsIdempotentAndPreservesExistingPassword(t *testing.T) {
	client := tests.New(t)

	client.Seed("database")
	client.AssertDatabaseCount("users", 1)

	admin, err := model.Query[models.User]().WhereEq("username", "admin").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	rotatedHash, err := hash.Make(client.Context(), "rotated_secret_123")
	if err != nil {
		t.Fatal(err)
	}
	if err := model.Update(client.Context(), &admin, db.Values{"password": rotatedHash}); err != nil {
		t.Fatal(err)
	}

	client.Seed("database")
	client.AssertDatabaseCount("users", 1)

	client.NewBrowser().
		PostJSON("/login", map[string]any{
			"username": "admin",
			"password": "admin123",
		}).
		AssertUnprocessable().
		AssertGuest()

	client.NewBrowser().
		Post("/login", url.Values{
			"username": {"admin"},
			"password": {"rotated_secret_123"},
		}).
		AssertRedirect("/users")
}

func TestConcurrentFailedLoginAttemptsAreRaceSafe(t *testing.T) {
	client := tests.New(t)
	createUserWithPassword(t, client, "concurrent_user", "concurrent@example.com", "password123456", models.RoleUser)

	const workers = 6
	statuses := make([]int, workers)
	var wg sync.WaitGroup

	for i := range workers {
		wg.Go(func() {
			res := client.NewBrowser().
				WithIP("203.0.113.30").
				PostJSON("/login", map[string]any{
					"username": "concurrent_user",
					"password": "wrong_password",
				})
			statuses[i] = res.Status
		})
	}
	wg.Wait()

	for i, status := range statuses {
		if status != http.StatusUnprocessableEntity && status != http.StatusTooManyRequests {
			t.Errorf("worker %d returned unexpected status %d", i, status)
		}
	}
}
