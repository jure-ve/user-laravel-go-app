# User Laravel Go App

**Español** | [English](README.en.md)

Aplicación web full-stack construida únicamente con **Laravel for Go** (`go.laravel.com v0.4.0`, en beta), que implementa autenticación basada en cookies de sesión, CRUD de usuarios sobre SQLite en Go puro, validación tipada, transacciones atómicas y autorización real en el servidor mediante funciones de política.

> **Nota sobre la versión:** `go.laravel.com v0.4.0` se encuentra actualmente en **beta** y requiere **Go 1.27 o superior**.

## Características

- **Autenticación con sesión** — Login por `username` y `logout` mediante `auth.Attempt` con `Session.Regenerate()` (rotación del identificador de sesión y token CSRF), cookies `HttpOnly` / `SameSite=Lax` (`Secure` automático con `https://`), contraseñas hasheadas con bcrypt y rate limiting con *Token Bucket* sobre contador combinado por par `(usuario, IP)`.
- **CRUD de Usuarios y validación tipada** — Listar, crear, editar y eliminar usuarios con protección CSRF (`403 Forbidden` con cabecera `X-CSRF-Error: token-mismatch` ante peticiones sin token válido), method spoofing (`PUT` / `DELETE`), mínimo de **12 caracteres** vía `Options.Password` / `rule.Password` al crear o actualizar contraseñas (manteniendo el login compatible con cuentas existentes) y prevención de *mass assignment* mediante structs separados (`StoreUser` / `UpdateUser`) y `r.ValidateInto`.
- **Autorización con Políticas (`auth.Ability`)** — Matriz de permisos por rol (`admin` y `user`) verificada en el servidor mediante funciones puras en `models/user.go` y `auth.Authorize` antes de cada acción.
- **SQLite en Go puro y transacciones atómicas** — Driver `go.laravel.com/db/sqlite` (`modernc.org/sqlite`, sin `cgo`), migraciones *forward-only* compiladas en el binario (`migrations.All`, incluyendo `sessions`, `cache` y `cache_locks`), seeder idempotente (`model.FirstOrCreate`) y eliminación de usuarios + limpieza de sesiones dentro de `db.Transaction`.
- **Vistas `html/template` + CSS estático** — HTML renderizado en el servidor (`//go:embed views`) usando `{{user}}`, `{{route}}`, `{{can}}`, `{{csrfField}}` y `{{methodField}}`, sin frameworks de JavaScript adicionales.
- **Tests HTTP de integración y detección de carreras** — 36 pruebas con `laraveltest` (`api_test.go`=1, `authorization_test.go`=33, `welcome_test.go`=2) y verificación con `go test -race` cubriendo autorización, validación, CSRF, rate limiting, rollback transaccional, rotación de sesión y renderizado de vistas.

## Estructura del Proyecto

```text
├── bootstrap/
│   └── app.go                  # Opciones principales, Auth, ViewFuncs, driver SQLite y registro de migraciones/seeders
├── database/
│   ├── factories/
│   │   └── user.go             # Factory de User y estado Admin para tests
│   ├── migrations/
│   │   ├── 0001_01_01_000000_create_users_table.go
│   │   ├── 0001_01_01_000001_create_cache_table.go
│   │   ├── 0001_01_01_000002_create_jobs_table.go
│   │   └── migrations.go       # Registro explícito de migraciones (migrations.All)
│   ├── schema/
│   │   └── schema.go           # Dumps de esquema
│   └── seeders/
│       └── seeders.go          # Seeder idempotente de demostración (admin por defecto)
├── handlers/
│   ├── sessions/sessions.go    # Login y logout con auth.Attempt y rate limiting
│   ├── users/users.go          # CRUD resource-oriented de usuarios (StoreUser, UpdateUser, Destroy)
│   └── welcome/welcome.go      # Handler de la página de inicio
├── models/
│   └── user.go                 # UserRole, User, CurrentUser y políticas (auth.Ability)
├── public/
│   └── css/
│       └── app.css             # Hoja de estilos (tema oscuro)
├── resources/
│   ├── resources.go            # Embebido de plantillas (//go:embed views)
│   └── views/
│       ├── layouts/app.html    # Layout base y barra de navegación
│       ├── auth/login.html     # Formulario de inicio de sesión
│       ├── users/              # Vistas index, create y edit
│       ├── errors/             # Páginas 403 y 404
│       └── welcome.html        # Página de inicio
├── routes/
│   ├── api.go                  # Rutas API
│   └── web.go                  # Rutas web con Authenticate / RedirectIfAuthenticated
├── main.go                     # Punto de entrada (laravel.Run)
└── tests/
    ├── feature/
    │   ├── api_test.go           # 1 test
    │   ├── authorization_test.go # 33 tests de políticas, roles, CSRF, rate limiting, rollback y sesiones
    │   └── welcome_test.go       # 2 tests
    └── tests.go                # Configuración de tests (laraveltest.RefreshDatabase)
```

## Inicio Rápido

### Prerrequisitos

- **Go 1.27+** (`go version`)

### Preparar entorno, migraciones y seeders

```bash
git clone https://github.com/jure-ve/user-laravel-go-app.git
cd user-laravel-go-app
cp .env.example .env
go run . key:generate
go run . migrate:fresh --seed
```

*(También puedes usar el CLI global `laravel` en lugar de `go run .`, por ejemplo `laravel migrate:fresh --seed`.)*

### Iniciar el servidor

```bash
go run . serve
```

Abre **http://127.0.0.1:8000** en tu navegador.

### Credenciales por Defecto (Solo Desarrollo / Demostración)

| Usuario | Contraseña | Rol |
|---------|------------|-----|
| `admin` | `admin123` | `admin` |

> **Advertencia de seguridad:** Esta cuenta inicial con contraseña fija se genera únicamente para pruebas locales y demostración. **Nunca utilices credenciales predeterminadas ni este seeder en producción**; aprovisiona la cuenta administrativa inicial mediante un proceso seguro y controlado.

## Rutas y Autorización

La UI oculta botones o deshabilita campos según el rol únicamente por experiencia de usuario; **toda decisión de seguridad vive en el servidor** mediante el middleware `auth.Authenticate`, las políticas en `models/user.go` y los formularios tipados (`StoreUser` / `UpdateUser`) con validación y autorización en el servidor.

| Método y Ruta | Anónimo (Web / JSON) | Usuario (`user`) | Administrador (`admin`) |
|---------------|----------------------|------------------|-------------------------|
| `GET /` | 200 | 200 | 200 |
| `GET /login`, `POST /login` | 200 | 302 a `/users` | 302 a `/users` |
| `POST /logout` | 302 / 401 | ✅ | ✅ |
| `GET /users` | 302 / 401 | ✅ (solo lectura) | ✅ |
| `GET /users/create`, `POST /users` | 302 / 401 | 403 | ✅ |
| `GET /users/{user}/edit`, `PUT /users/{user}` | 302 / 401 | 403 | ✅ (no puede quitarse su propio rol `admin`) |
| `DELETE /users/{user}` | 302 / 401 | 403 | ✅ (no puede eliminarse a sí mismo) |

Ejemplo de verificación directa contra el servidor sin pasar por la interfaz web:

```bash
curl -i -H "Accept: application/json" http://127.0.0.1:8000/users
# HTTP/1.1 401 Unauthorized
```

## Comandos Útiles

```bash
# Ejecutar todos los tests (36 pruebas: api=1, authorization=33, welcome=2)
go test -v ./...

# Ejecutar tests con detector de condiciones de carrera
go test -race ./...

# Análisis estático y formato
go vet ./...
gofmt -l .

# Listar rutas registradas
go run . route:list
```

## Recursos y Documentación

- [Construyendo una aplicación Full-Stack en Go con Laravel for Go](https://juredev.com/blog/2026/12/construyendo-aplicacion-full-stack-laravel-go/) — recorrido paso a paso construyendo esta aplicación (SQLite, sesiones, autorización y vistas `html/template`).
- [Testing en Laravel for Go: HTTP, seguridad, factories, time travel y `-race`](https://juredev.com/blog/2026/12/testing-laravel-go-http-seguridad-factories-time-travel/) — guía práctica sobre la suite de pruebas de este repositorio con `laraveltest`.
- [Nota de actualización a v0.4.0](docs/actualizacion-v0.4.0.md) — resumen de cambios aplicados al migrar de `v0.3.0` a `v0.4.0`.
- [Laravel for Go](https://laravel.com/go) — página oficial del framework.
- [Documentación de Laravel for Go](https://laravel.com/go/docs) — guías y referencia oficial.
- [Documentación de Laravel](https://laravel.com/docs) — documentación general del ecosistema.

## Licencia

MIT License — ver [LICENSE.md](LICENSE.md).
