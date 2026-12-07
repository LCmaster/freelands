package storage

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/LCmaster/freelands/server/internal/logger"
)

//go:embed migrations/*.sql
var embeddedMigrations embed.FS

type migrationFile struct {
	version int
	name    string
	sql     string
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
		applied_at BIGINT NOT NULL
	)`
	if _, err := db.ExecContext(ctx, createTableSQL); err != nil {
		return fmt.Errorf("ensure schema_migrations table: %w", err)
	}

	rows, err := db.QueryContext(ctx, "SELECT version FROM schema_migrations")
	if err != nil {
		return fmt.Errorf("query applied migrations: %w", err)
	}
	applied := make(map[int]bool)
	for rows.Next() {
		var version int
		if err := rows.Scan(&version); err != nil {
			_ = rows.Close()
			return fmt.Errorf("scan migration version: %w", err)
		}
		applied[version] = true
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return fmt.Errorf("iterate applied migrations: %w", err)
	}
	if err := rows.Close(); err != nil {
		return fmt.Errorf("close migration rows: %w", err)
	}

	insertStmt := d.rebind("INSERT INTO schema_migrations (version, name, applied_at) VALUES (?, ?, ?)")
	for _, m := range migrations {
		if applied[m.version] {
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
		if _, err := tx.ExecContext(ctx, insertStmt, m.version, m.name, now().UTC().UnixNano()); err != nil {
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
		)
	}
	return nil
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
			version: version,
			name:    entry.Name(),
			sql:     string(raw),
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
