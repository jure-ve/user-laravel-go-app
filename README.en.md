# User Laravel Go App

[Español](README.md) | **English**

Full-stack web application built solely with **Laravel for Go** (`go.laravel.com v0.4.0`, beta), implementing session-cookie authentication, user CRUD on pure-Go SQLite, typed validation, atomic transactions, and real server-side authorization via policy functions.

> **Version note:** `go.laravel.com v0.4.0` is currently in **beta** and requires **Go 1.27 or newer**.

## Features

- **Session Authentication** — `username` login and `logout` via `auth.Attempt` with `Session.Regenerate()` (rotating both the session ID and CSRF token), `HttpOnly` / `SameSite=Lax` cookies (`Secure` automatically enabled with `https://`), bcrypt-hashed passwords, and Token Bucket rate limiting keyed by `(username, IP)`.
- **User CRUD & Typed Validation** — List, create, edit, and delete users with CSRF protection (`403 Forbidden` with `X-CSRF-Error: token-mismatch` on requests without a valid token), method spoofing (`PUT` / `DELETE`), a **12-character** minimum via `Options.Password` / `rule.Password` when creating or updating passwords (keeping login compatible with existing accounts), and *mass assignment* prevention via dedicated form structs (`StoreUser` / `UpdateUser`) and `r.ValidateInto`.
- **Policy-Based Authorization (`auth.Ability`)** — Role-based permissions matrix (`admin` and `user`) enforced on the server via pure policy functions in `models/user.go` and `auth.Authorize` before every action.
- **Pure-Go SQLite & Atomic Transactions** — `go.laravel.com/db/sqlite` (`modernc.org/sqlite`, zero `cgo`), forward-only migrations compiled into the binary (`migrations.All`, including `sessions`, `cache`, and `cache_locks`), an idempotent seeder (`model.FirstOrCreate`), and user deletion + session cleanup wrapped in `db.Transaction`.
- **`html/template` Views + Static CSS** — Server-rendered HTML (`//go:embed views`) using `{{user}}`, `{{route}}`, `{{can}}`, `{{csrfField}}`, and `{{methodField}}`, with no additional JavaScript frameworks.
- **HTTP Integration & Race Tests** — 36 tests using `laraveltest` (`api_test.go`=1, `authorization_test.go`=33, `welcome_test.go`=2) plus `go test -race` verification covering authorization, validation, CSRF, rate limiting, transactional rollback, session rotation, and view rendering.

## Project Structure

```text
├── bootstrap/
│   └── app.go                  # Main options, Auth, ViewFuncs, SQLite driver, and migration/seeder registration
├── database/
│   ├── factories/
│   │   └── user.go             # User factory and Admin state for tests
│   ├── migrations/
│   │   ├── 0001_01_01_000000_create_users_table.go
│   │   ├── 0001_01_01_000001_create_cache_table.go
│   │   ├── 0001_01_01_000002_create_jobs_table.go
│   │   └── migrations.go       # Explicit migration registry (migrations.All)
│   ├── schema/
│   │   └── schema.go           # Schema dumps
│   └── seeders/
│       └── seeders.go          # Idempotent demo seeder (default admin)
├── handlers/
│   ├── sessions/sessions.go    # Login and logout with auth.Attempt and rate limiting
│   ├── users/users.go          # Resource-oriented user CRUD (StoreUser, UpdateUser, Destroy)
│   └── welcome/welcome.go      # Welcome page handler
├── models/
│   └── user.go                 # UserRole, User, CurrentUser, and policy functions (auth.Ability)
├── public/
│   └── css/
│       └── app.css             # Stylesheet (dark theme)
├── resources/
│   ├── resources.go            # Embedded templates (//go:embed views)
│   └── views/
│       ├── layouts/app.html    # Base layout and navigation bar
│       ├── auth/login.html     # Login form
│       ├── users/              # index, create, and edit views
│       ├── errors/             # 403 and 404 pages
│       └── welcome.html        # Home page
├── routes/
│   ├── api.go                  # API routes
│   └── web.go                  # Web routes with Authenticate / RedirectIfAuthenticated
├── main.go                     # Entry point (laravel.Run)
└── tests/
    ├── feature/
    │   ├── api_test.go           # 1 test
    │   ├── authorization_test.go # 33 tests for policies, roles, CSRF, rate limiting, rollback, and sessions
    │   └── welcome_test.go       # 2 tests
    └── tests.go                # Test setup (laraveltest.RefreshDatabase)
```

## Quick Start

### Prerequisites

- **Go 1.27+** (`go version`)

### Setup, Migrations, and Seeders

```bash
git clone https://github.com/jure-ve/user-laravel-go-app.git
cd user-laravel-go-app
cp .env.example .env
go run . key:generate
go run . migrate:fresh --seed
```

*(You can also use the global `laravel` CLI instead of `go run .`, for example `laravel migrate:fresh --seed`.)*

### Start the Server

```bash
go run . serve
```

Open **http://127.0.0.1:8000** in your browser.

### Default Credentials (Development / Demo Only)

| Username | Password | Role |
|----------|----------|------|
| `admin` | `admin123` | `admin` |

> **Security warning:** This initial account with a hardcoded password is generated strictly for local testing and demonstration. **Never use default credentials or this seeder in production**; provision the initial administrator account through a secure, controlled setup process.

## Routes & Authorization

The UI hides buttons or disables fields based on role solely for user experience; **every security decision lives on the server** via the `auth.Authenticate` middleware, policy functions in `models/user.go`, and typed forms (`StoreUser` / `UpdateUser`) with server-side validation and authorization.

| Method & Route | Anonymous (Web / JSON) | User (`user`) | Administrator (`admin`) |
|----------------|------------------------|---------------|-------------------------|
| `GET /` | 200 | 200 | 200 |
| `GET /login`, `POST /login` | 200 | 302 to `/users` | 302 to `/users` |
| `POST /logout` | 302 / 401 | ✅ | ✅ |
| `GET /users` | 302 / 401 | ✅ (read-only) | ✅ |
| `GET /users/create`, `POST /users` | 302 / 401 | 403 | ✅ |
| `GET /users/{user}/edit`, `PUT /users/{user}` | 302 / 401 | 403 | ✅ (cannot remove own `admin` role) |
| `DELETE /users/{user}` | 302 / 401 | 403 | ✅ (cannot delete own account) |

Example of direct server verification without going through the web UI:

```bash
curl -i -H "Accept: application/json" http://127.0.0.1:8000/users
# HTTP/1.1 401 Unauthorized
```

## Useful Commands

```bash
# Run all tests (36 tests: api=1, authorization=33, welcome=2)
go test -v ./...

# Run tests with Go's race detector
go test -race ./...

# Static analysis and formatting
go vet ./...
gofmt -l .

# List registered routes
go run . route:list
```

## Resources & Documentation

- [Building a Full-Stack Go App with Laravel for Go](https://juredev.com/en/blog/2026/building-full-stack-go-app-laravel-for-go/) — step-by-step walkthrough building this application (SQLite, sessions, authorization, and `html/template` views).
- [Testing in Laravel for Go: HTTP, Security, Factories, Time Travel, and `-race`](https://juredev.com/en/blog/2026/testing-laravel-for-go-http-security-factories-race/) — practical guide to this repository's `laraveltest` test suite.
- [v0.4.0 Upgrade Note](docs/actualizacion-v0.4.0.md) — summary of changes applied when upgrading from `v0.3.0` to `v0.4.0` (in Spanish).
- [Laravel for Go](https://laravel.com/go) — official framework website.
- [Laravel for Go Documentation](https://laravel.com/go/docs) — official guides and reference.
- [Laravel Documentation](https://laravel.com/docs) — general ecosystem documentation.

## License

MIT License — see [LICENSE.md](LICENSE.md).
