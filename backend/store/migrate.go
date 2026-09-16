// Package store is the only package in this app that talks to SQLite. It
// implements the interface declared in backend/domain, which never sees
// anything in here.
package store

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"sort"

	"github.com/Sreenivas-Sadhu-Prabhakara/icslint/db"
)

// migrationName matches NNNN_snake_case_description.sql and captures the
// four-digit version. A file that does not match is an error, not a file to
// skip: a migration the runner silently ignored is a schema change that never
// happened on somebody's machine.
var migrationName = regexp.MustCompile(`^([0-9]{4})_[a-z0-9_]+\.sql$`)

// Migrate applies the migrations that ship inside the binary.
func Migrate(ctx context.Context, sqlDB *sql.DB) ([]string, error) {
	return MigrateFS(ctx, sqlDB, db.Migrations, db.MigrationsDir, db.SchemaMigrationsDDL)
}

// MigrateFS applies every migration in dir that is not already recorded in
// schema_migrations, in ascending filename order, and returns the versions it
// applied.
//
// Three properties this function is built around:
//
//   - One transaction per file. Each migration runs inside a single BEGIN ...
//     COMMIT together with its own INSERT INTO schema_migrations, so a failure
//     rolls the whole file back and the ledger and the schema can never
//     disagree. A half-applied migration is impossible. SQLite is one of the
//     databases where this actually holds for schema changes as well as for
//     rows: a table made inside a rolled-back transaction leaves nothing
//     behind. The SQL files therefore contain no BEGIN or COMMIT of their own.
//   - Idempotent at the runner level. A second call applies nothing and returns
//     an empty slice.
//   - Forward-only. There are no down-migrations. A mistake is corrected by a
//     new numbered file, never by editing or renumbering an applied one.
func MigrateFS(ctx context.Context, sqlDB *sql.DB, fsys fs.FS, dir, ledgerDDL string) ([]string, error) {
	if _, err := sqlDB.ExecContext(ctx, ledgerDDL); err != nil {
		return nil, fmt.Errorf("create schema_migrations: %w", err)
	}

	files, err := migrationFiles(fsys, dir)
	if err != nil {
		return nil, err
	}

	applied, err := appliedVersions(ctx, sqlDB)
	if err != nil {
		return nil, err
	}

	var ran []string
	for _, f := range files {
		if applied[f.version] {
			continue
		}
		sqlText, err := fs.ReadFile(fsys, f.path)
		if err != nil {
			return ran, fmt.Errorf("read migration %s: %w", f.name, err)
		}
		if err := applyMigration(ctx, sqlDB, f.version, string(sqlText)); err != nil {
			return ran, fmt.Errorf("migration %s (%s): %w", f.version, f.name, err)
		}
		ran = append(ran, f.version)
	}
	return ran, nil
}

type migrationFile struct {
	version string
	name    string
	path    string
}

// migrationFiles lists and validates the migrations in dir, sorted by filename.
// Because the version is a zero-padded four-digit prefix stored as text,
// lexical order and numeric order agree.
func migrationFiles(fsys fs.FS, dir string) ([]migrationFile, error) {
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return nil, fmt.Errorf("read migrations directory %q: %w", dir, err)
	}

	seen := make(map[string]string, len(entries))
	out := make([]migrationFile, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		m := migrationName.FindStringSubmatch(e.Name())
		if m == nil {
			return nil, fmt.Errorf("migration %q is not named NNNN_snake_case_description.sql", e.Name())
		}
		if first, dup := seen[m[1]]; dup {
			return nil, fmt.Errorf("migrations %q and %q share version %s", first, e.Name(), m[1])
		}
		seen[m[1]] = e.Name()
		out = append(out, migrationFile{version: m[1], name: e.Name(), path: path.Join(dir, e.Name())})
	}

	sort.Slice(out, func(i, j int) bool { return out[i].name < out[j].name })
	return out, nil
}

func appliedVersions(ctx context.Context, sqlDB *sql.DB) (map[string]bool, error) {
	rows, err := sqlDB.QueryContext(ctx, `SELECT version FROM schema_migrations`)
	if err != nil {
		return nil, fmt.Errorf("read schema_migrations: %w", err)
	}
	defer rows.Close()

	applied := map[string]bool{}
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, fmt.Errorf("scan schema_migrations: %w", err)
		}
		applied[v] = true
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read schema_migrations: %w", err)
	}
	return applied, nil
}

// applyMigration runs one file and records it, in one transaction.
//
// The whole file is handed to one ExecContext with no bind parameters, which
// modernc.org/sqlite executes statement by statement as written, so a migration
// is free to hold as many statements as it needs. The ledger row is written by
// a second, parameterised statement inside the same transaction.
func applyMigration(ctx context.Context, sqlDB *sql.DB, version, sqlText string) error {
	return withTx(ctx, sqlDB, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, sqlText); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO schema_migrations (version, applied_at) VALUES (?, ?)`,
			version, nowTimestamp()); err != nil {
			return fmt.Errorf("record in schema_migrations: %w", err)
		}
		return nil
	})
}
