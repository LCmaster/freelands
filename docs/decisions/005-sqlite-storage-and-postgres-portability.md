# ADR 005: Shared `database/sql` Storage with Pluggable SQLite Dialect and PostgreSQL Portability

**Status:** Implemented

## Context & Current Behavior

Before persistence was added, [`cmd/server/main.go`](../../server/cmd/server/main.go) wired [`auth.NewInMemory`](../../server/internal/auth/service.go), keeping all accounts and Bearer sessions in memory where they vanished on process restart. Meanwhile, [`internal/auth`](../../server/internal/auth/store.go) already separated persistence behind three small interfaces (`AccountStore`, `TokenStore`, `PasswordHasher`).

In the current implementation:
* [`internal/storage`](../../server/internal/storage/db.go) provides shared, portable ANSI SQL repository implementations (`AccountStore`, `TokenStore`) over standard `database/sql`, parameterized by a small unexported `dialect` interface ([`dialect.go`](../../server/internal/storage/dialect.go)).
* [`sqliteDialect`](../../server/internal/storage/dialect_sqlite.go) uses the pure-Go `modernc.org/sqlite` driver (`MaxOpenConns(1)`, `PRAGMA foreign_keys = ON`, `PRAGMA busy_timeout = 5000`, `PRAGMA journal_mode = WAL`, `PRAGMA synchronous = NORMAL` for file-backed DBs).
* Schema evolution runs via an embedded forward-only transactional SQL migration runner ([`migrate.go`](../../server/internal/storage/migrate.go)) tracking applied files in `schema_migrations`.
* [`0001_init_auth.sql`](../../server/internal/storage/migrations/0001_init_auth.sql) creates `accounts` (with `username_normalized UNIQUE`) and `auth_sessions` (keyed by hex-encoded `SHA-256(token)` with `ON DELETE CASCADE` on `account_id`, UTC nanosecond `BIGINT` timestamps). On startup, `storage.Open` prunes expired `auth_sessions` rows alongside existing lazy eviction on lookup.
* [`BcryptHasher`](../../server/internal/auth/password.go) hashes and verifies account passwords with `golang.org/x/crypto/bcrypt`, and `auth.Service.Register` validates `8` characters minimum and `72` bytes maximum to match bcrypt's input ceiling.
* `cmd/server/main.go` selects `DB_DRIVER` (`sqlite` default, or `memory` outside `production`) and `DB_DSN` (`var/freelands.db` default), opens/migrates storage before starting `App.Run`, and defers `db.Close()` so the database closes strictly after `Network -> Game -> Bus` teardown finishes.

## Constraint / Problem Addressed

* Accounts and active login sessions needed to survive server restarts without changing domain packages (`internal/auth`, `internal/game`) or adding heavy ORM/codegen machinery.
* Future gameplay repositories (characters, attributes, skills, inventory) should be authored once without rewriting every repository when migrating from SQLite to PostgreSQL later.

## Decision

Keep domain packages free of SQL dependencies behind consumer-defined store interfaces, implement shared portable ANSI SQL repositories in `internal/storage` over stdlib `database/sql` + a tiny `dialect` adapter (`open`, `rebind`, `isUniqueViolation`, `isForeignKeyViolation`), and own database open/migrate/close lifecycle in `cmd/server/main.go`.

## Alternatives Considered

* **Per-backend repository packages (`internal/storage/sqlite` vs. `internal/storage/postgres`):** Rejected because every future repository (`characters`, `attributes`, `skills`, etc.) would need duplicate SQL implementations rewritten during the PostgreSQL transition.
* **ORM (GORM / Ent) or `sqlc`:** Rejected for now to avoid reflection quirks (GORM zero-value updates, CGO default SQLite driver) or extra code-generation toolchains (`Ent` / `sqlc`), while keeping full explicit control over SQLite vs. PostgreSQL transactions.
* **CGO `github.com/mattn/go-sqlite3`:** Rejected in favor of pure-Go `modernc.org/sqlite` so builds and `go test -race` require no C compiler toolchain.

## Consequences & Trade-offs

* **Positive:** Adding PostgreSQL later only requires adding one ~50-line `dialect_postgres.go` (using `rebindDollar` and mapping SQLSTATE `23505` / `23503`) and wiring `DB_DRIVER=postgres`, with zero changes to `auth`, `auth_store.go`, or future shared repositories. Password hashes use bcrypt, and leaked DB files do not expose plaintext Bearer tokens (`token_hash`).
* **Trade-off / Cost:** Shared SQL queries and migrations must remain portable ANSI SQL (`BIGINT` Unix nanoseconds instead of `datetime()`, `INSERT ... ON CONFLICT (...) DO UPDATE` instead of SQLite-only `INSERT OR REPLACE`). SQLite serializes writes through `MaxOpenConns(1)`, which fits single-server dev/early deployment but expects PostgreSQL when scaling write concurrency or multi-process setups.

## Limitations Developers Should Understand

* Changing `maxPasswordBytes` to `72` rejects passwords longer than `72` UTF-8 bytes (`ErrInvalidPassword`).
* PostgreSQL (`dialect_postgres.go`) is not wired yet (`storage.Open` returns `ErrUnsupportedDriver` for unknown drivers until a PostgreSQL dialect is added).
* If an individual future query genuinely requires a PostgreSQL-only feature, it can branch cleanly inside that store method without splitting the entire storage package.

## Related Code

* [`server/internal/storage/db.go`](../../server/internal/storage/db.go)
* [`server/internal/storage/dialect.go`](../../server/internal/storage/dialect.go)
* [`server/internal/storage/dialect_sqlite.go`](../../server/internal/storage/dialect_sqlite.go)
* [`server/internal/storage/migrate.go`](../../server/internal/storage/migrate.go)
* [`server/internal/storage/auth_store.go`](../../server/internal/storage/auth_store.go)
* [`server/internal/auth/password.go`](../../server/internal/auth/password.go)
* [`server/cmd/server/main.go`](../../server/cmd/server/main.go)
