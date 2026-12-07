# ADR 005: Shared `database/sql` Storage with Pluggable SQLite Dialect and PostgreSQL Portability

**Status:** Implemented

## Context & Current Behavior

Before persistence was added, [`cmd/server/main.go`](../../server/cmd/server/main.go) wired [`auth.NewInMemory`](../../server/internal/auth/service.go), keeping all accounts and Bearer sessions in memory where they vanished on process restart. Meanwhile, [`internal/auth`](../../server/internal/auth/store.go) already separated persistence behind three small interfaces (`AccountStore`, `TokenStore`, `PasswordHasher`).

In the current implementation:
* [`internal/storage`](../../server/internal/storage/db.go) provides shared, portable ANSI SQL repository implementations (`AccountStore`, `TokenStore`) over standard `database/sql`, parameterized by a small unexported `dialect` interface ([`dialect.go`](../../server/internal/storage/dialect.go)).
* [`sqliteDialect`](../../server/internal/storage/dialect_sqlite.go) uses the pure-Go `modernc.org/sqlite` driver (`MaxOpenConns(1)`, `PRAGMA foreign_keys = ON`, `PRAGMA busy_timeout = 5000`, `PRAGMA journal_mode = WAL`, `PRAGMA synchronous = NORMAL` for file-backed DBs).
* Schema evolution runs via an embedded forward-only transactional SQL migration runner ([`migrate.go`](../../server/internal/storage/migrate.go)) tracking applied files and their SHA-256 content checksums in `schema_migrations` (`checksum TEXT NOT NULL` on fresh databases).
* Before applying pending migrations, startup verifies that every previously applied migration version exists in the binary's shipped migrations (`ErrUnknownMigrationVersion` if a database has a newer unknown version or missing historical version) and matches its recorded SHA-256 checksum (`ErrMigrationChecksumMismatch` if an already-applied migration file was modified, or if a non-legacy checksum is `NULL`, empty, or whitespace-only). Applied SQL migration files are immutable and must never be edited once applied — schema changes require a new numbered migration file.
* For existing databases whose `schema_migrations` table was created without a `checksum` column, startup validates version bounds first, transactionally adds `checksum TEXT` (`ALTER TABLE schema_migrations ADD COLUMN checksum TEXT`) and explicitly marks pre-existing rows with `'legacy-unverified'` (logging a warning rather than fabricating historical checksums), and records/verifies SHA-256 checksums for all subsequent migrations. Only rows explicitly marked `'legacy-unverified'` are exempt from checksum verification.
* [`0001_init_auth.sql`](../../server/internal/storage/migrations/0001_init_auth.sql) creates `accounts` (with `username_normalized UNIQUE`) and `auth_sessions` (keyed by hex-encoded `SHA-256(token)` with `ON DELETE CASCADE` on `account_id`, UTC nanosecond `BIGINT` timestamps). On startup, `storage.Open` prunes expired `auth_sessions` rows alongside existing lazy eviction on lookup.
* [`BcryptHasher`](../../server/internal/auth/password.go) hashes and verifies account passwords with `golang.org/x/crypto/bcrypt` (`bcrypt.DefaultCost`), and both production wiring (`auth.New` with default or `nil` hasher) and [`auth.NewInMemory`](../../server/internal/auth/service.go) default to `BcryptHasher`. `SaltedSHA256Hasher` has been removed so no default auth path weakens password hashing; fast tests can explicitly inject `auth.NewBcryptHasher(bcrypt.MinCost)` or a test-local `PasswordHasher` via `auth.New(...)`. `auth.Service.Register` validates `8` characters minimum and `72` bytes maximum to match bcrypt's input ceiling.
* `cmd/server/main.go` selects `DB_DRIVER` (`sqlite` default, or `memory` outside `production`, which calls `auth.NewInMemory`) and `DB_DSN` (`var/freelands.db` default), opens/migrates storage before starting `App.Run`, and defers `db.Close()` so the database closes strictly after `Network -> Game -> Bus` teardown finishes.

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
* Legacy databases created before `checksum` tracking cannot have their historical SQL contents retroactively verified; those pre-existing `schema_migrations` rows are explicitly marked `'legacy-unverified'` with a startup warning while subsequent migrations (and any `NULL`/empty/whitespace rows) fail `ErrMigrationChecksumMismatch` if altered or cleared.
* Migration checksums detect edits to shipped migration files and version skew recorded in `schema_migrations`, not manual out-of-band DDL edits performed directly against the SQLite/SQL database file.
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
