package storage

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/LCmaster/freelands/server/internal/logger"
)

const legacyUnverifiedChecksum = "legacy-unverified"

var (
	ErrMigrationChecksumMismatch = errors.New("storage: migration checksum mismatch")
	ErrUnknownMigrationVersion   = errors.New("storage: unknown migration version")
)

//go:embed migrations/*.sql
var embeddedMigrations embed.FS

type migrationFile struct {
	version  int
	name     string
	sql      string
	checksum string
}

type appliedMigration struct {
	version          int
	name             string
	checksum         string
	checksumValid    bool
	legacyUnverified bool
}

func migrate(ctx context.Context, db *sql.DB, d dialect, mfs fs.FS, dir string, now func() time.Time, log *logger.Logger) error {
	if log == nil {
		log = logger.Nop()
	}
	if now == nil {
		now = time.Now
	}

	migrations, err := loadMigrations(mfs, dir)
	if err != nil {
		return err
	}

	const createTableSQL = `CREATE TABLE IF NOT EXISTS schema_migrations (
		version    BIGINT PRIMARY KEY,
		name       TEXT NOT NULL,
		checksum   TEXT NOT NULL,
		applied_at BIGINT NOT NULL
	)`
	if _, err := db.ExecContext(ctx, createTableSQL); err != nil {
		return fmt.Errorf("ensure schema_migrations table: %w", err)
	}

	hasChecksumCol, err := schemaMigrationsHasColumn(ctx, db, "checksum")
	if err != nil {
		return fmt.Errorf("inspect schema_migrations columns: %w", err)
	}

	appliedRows, err := queryAppliedMigrations(ctx, db, hasChecksumCol)
	if err != nil {
		return err
	}

	maxSupportedVersion := 0
	shippedByVersion := make(map[int]migrationFile, len(migrations))
	for _, m := range migrations {
		shippedByVersion[m.version] = m
		if m.version > maxSupportedVersion {
			maxSupportedVersion = m.version
		}
	}

	applied := make(map[int]appliedMigration, len(appliedRows))
	for _, rec := range appliedRows {
		applied[rec.version] = rec
		if rec.version > maxSupportedVersion {
			return fmt.Errorf(
				"%w: database has applied migration version %d (%q), which is newer than the highest version supported by this application (%d); startup cannot safely continue against a schema from a newer application version",
				ErrUnknownMigrationVersion, rec.version, rec.name, maxSupportedVersion,
			)
		}
		m, ok := shippedByVersion[rec.version]
		if !ok {
			return fmt.Errorf(
				"%w: database has applied migration version %d (%q), which is not present in the migrations shipped with this application; startup cannot safely continue",
				ErrUnknownMigrationVersion, rec.version, rec.name,
			)
		}
		if !rec.legacyUnverified {
			if !rec.checksumValid {
				return fmt.Errorf(
					"%w: migration %d (%s) has a NULL checksum (shipped checksum %s); only migrations explicitly marked %q are exempt from checksum verification",
					ErrMigrationChecksumMismatch, m.version, m.name, m.checksum, legacyUnverifiedChecksum,
				)
			}
			if strings.TrimSpace(rec.checksum) == "" {
				return fmt.Errorf(
					"%w: migration %d (%s) has an empty checksum (shipped checksum %s); only migrations explicitly marked %q are exempt from checksum verification",
					ErrMigrationChecksumMismatch, m.version, m.name, m.checksum, legacyUnverifiedChecksum,
				)
			}
			if rec.checksum != m.checksum {
				return fmt.Errorf(
					"%w: migration %d (%s) was modified after being applied (recorded checksum %s, shipped checksum %s); applied migration files must not be modified — add a new migration file instead",
					ErrMigrationChecksumMismatch, m.version, m.name, rec.checksum, m.checksum,
				)
			}
		}
	}

	if !hasChecksumCol {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return fmt.Errorf("begin schema_migrations checksum upgrade: %w", err)
		}
		if _, err := tx.ExecContext(ctx, "ALTER TABLE schema_migrations ADD COLUMN checksum TEXT"); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("upgrade schema_migrations table with checksum column: %w", err)
		}
		if _, err := tx.ExecContext(ctx, d.rebind("UPDATE schema_migrations SET checksum = ?"), legacyUnverifiedChecksum); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("mark legacy migrations as %s: %w", legacyUnverifiedChecksum, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit schema_migrations checksum upgrade: %w", err)
		}
		log.Warn("Upgraded schema_migrations table with checksum column and marked previously applied migrations as legacy-unverified",
			logger.String("driver", d.name()),
			logger.Int("legacy_migrations", len(appliedRows)),
			logger.String("marker", legacyUnverifiedChecksum),
		)
	}
	for _, rec := range appliedRows {
		if rec.legacyUnverified {
			log.Warn("Skipping checksum verification for legacy-unverified migration",
				logger.String("driver", d.name()),
				logger.Int("version", rec.version),
				logger.String("name", rec.name),
			)
		}
	}

	insertStmt := d.rebind("INSERT INTO schema_migrations (version, name, checksum, applied_at) VALUES (?, ?, ?, ?)")
	for _, m := range migrations {
		if _, ok := applied[m.version]; ok {
			continue
		}

		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return fmt.Errorf("begin migration %d (%s): %w", m.version, m.name, err)
		}
		if _, err := tx.ExecContext(ctx, m.sql); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("apply migration %d (%s): %w", m.version, m.name, err)
		}
		if _, err := tx.ExecContext(ctx, insertStmt, m.version, m.name, m.checksum, now().UTC().UnixNano()); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("record migration %d (%s): %w", m.version, m.name, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit migration %d (%s): %w", m.version, m.name, err)
		}

		log.Info("Applied database migration",
			logger.String("driver", d.name()),
			logger.Int("version", m.version),
			logger.String("name", m.name),
			logger.String("checksum", m.checksum),
		)
	}
	return nil
}

func schemaMigrationsHasColumn(ctx context.Context, db *sql.DB, column string) (bool, error) {
	rows, err := db.QueryContext(ctx, "SELECT * FROM schema_migrations WHERE 1=0")
	if err != nil {
		return false, err
	}
	cols, colErr := rows.Columns()
	closeErr := rows.Close()
	if colErr != nil {
		return false, colErr
	}
	if closeErr != nil {
		return false, closeErr
	}
	for _, col := range cols {
		if strings.EqualFold(col, column) {
			return true, nil
		}
	}
	return false, nil
}

func queryAppliedMigrations(ctx context.Context, db *sql.DB, hasChecksumCol bool) ([]appliedMigration, error) {
	query := "SELECT version, name FROM schema_migrations ORDER BY version ASC"
	if hasChecksumCol {
		query = "SELECT version, name, checksum FROM schema_migrations ORDER BY version ASC"
	}
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("query applied migrations: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var applied []appliedMigration
	for rows.Next() {
		var rec appliedMigration
		if hasChecksumCol {
			var checksum sql.NullString
			if err := rows.Scan(&rec.version, &rec.name, &checksum); err != nil {
				return nil, fmt.Errorf("scan applied migration: %w", err)
			}
			rec.checksumValid = checksum.Valid
			rec.checksum = checksum.String
			rec.legacyUnverified = checksum.Valid && checksum.String == legacyUnverifiedChecksum
		} else {
			if err := rows.Scan(&rec.version, &rec.name); err != nil {
				return nil, fmt.Errorf("scan legacy applied migration: %w", err)
			}
			rec.legacyUnverified = true
		}
		applied = append(applied, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate applied migrations: %w", err)
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("close migration rows: %w", err)
	}
	return applied, nil
}

func checksumBytes(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func loadMigrations(mfs fs.FS, dir string) ([]migrationFile, error) {
	entries, err := fs.ReadDir(mfs, dir)
	if err != nil {
		return nil, fmt.Errorf("read migrations directory %q: %w", dir, err)
	}

	seenVersions := make(map[int]string)
	var files []migrationFile
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		version, err := parseMigrationVersion(entry.Name())
		if err != nil {
			return nil, err
		}
		if prev, dup := seenVersions[version]; dup {
			return nil, fmt.Errorf("duplicate migration version %d (%q and %q)", version, prev, entry.Name())
		}
		seenVersions[version] = entry.Name()

		raw, err := fs.ReadFile(mfs, path.Join(dir, entry.Name()))
		if err != nil {
			return nil, fmt.Errorf("read migration %q: %w", entry.Name(), err)
		}
		files = append(files, migrationFile{
			version:  version,
			name:     entry.Name(),
			sql:      string(raw),
			checksum: checksumBytes(raw),
		})
	}

	sort.Slice(files, func(i, j int) bool {
		return files[i].version < files[j].version
	})
	return files, nil
}

func parseMigrationVersion(filename string) (int, error) {
	prefix, rest, ok := strings.Cut(strings.TrimSuffix(filename, ".sql"), "_")
	if !ok || prefix == "" || rest == "" {
		return 0, fmt.Errorf("invalid migration filename %q: expected NNNN_description.sql", filename)
	}
	version, err := strconv.Atoi(prefix)
	if err != nil || version <= 0 {
		return 0, fmt.Errorf("invalid migration version in %q: version must be > 0", filename)
	}
	return version, nil
}
