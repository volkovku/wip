// Package store owns the server's SQLite database.
package store

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/adrg/xdg"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/database"
	_ "modernc.org/sqlite"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Open returns a migrated database for the server owner. The caller must close it.
func Open(ctx context.Context) (*sql.DB, error) {
	return OpenIn(ctx, xdg.DataHome)
}

// OpenIn opens the server store below an explicit absolute data directory.
// The caller must close the returned database.
func OpenIn(ctx context.Context, dataHome string) (*sql.DB, error) {
	if !filepath.IsAbs(dataHome) {
		return nil, fmt.Errorf("expected an absolute data directory, got %q", dataHome)
	}
	dir := filepath.Join(dataHome, "wip")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, fmt.Errorf("create data directory: %w", err)
	}
	info, err := os.Stat(dir)
	if err != nil {
		return nil, err
	}
	if info.Mode().Perm()&0077 != 0 {
		return nil, fmt.Errorf("data directory %q must be private", dir)
	}

	// Apply connection-local settings to every connection the pool opens.
	uri := url.URL{Scheme: "file", Path: filepath.ToSlash(filepath.Join(dir, "wip.db"))}
	uri.RawQuery = "_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=recursive_triggers(1)&_txlock=immediate"
	db, err := sql.Open("sqlite", uri.String())
	if err != nil {
		return nil, err
	}
	if err := initialize(ctx, db); err != nil {
		db.Close()
		return nil, fmt.Errorf("initialize store: %w", err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE command_invocations SET outcome='interrupted',
		finished_at=max(started_at,?), duration_ms=NULL, response_bytes=NULL
		WHERE outcome='running'`, time.Now().UnixMicro()); err != nil {
		db.Close()
		return nil, fmt.Errorf("recover invocations: %w", err)
	}
	return db, nil
}

func initialize(ctx context.Context, db *sql.DB) error {
	files, err := fs.Sub(migrations, "migrations")
	if err != nil {
		return err
	}
	history, err := database.NewStore(database.DialectSQLite3, goose.DefaultTablename)
	if err != nil {
		return err
	}
	provider, err := goose.NewProvider(goose.DialectCustom, db, files, goose.WithStore(history), goose.WithDisableGlobalRegistry(true))
	if err != nil {
		return err
	}
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()

	// The server holds exclusive startup ownership. Check compatibility before
	// changing the persistent journal mode, which SQLite forbids inside a transaction.
	sources := provider.ListSources()
	records, err := historyCount(ctx, conn, history, sources)
	if err != nil {
		return err
	}
	if records > 0 {
		if err := validateSchema(ctx, conn, history, files, sources[:records-1]); err != nil {
			return err
		}
		sources = sources[records-1:]
	}
	var mode string
	if err := conn.QueryRowContext(ctx, "PRAGMA journal_mode = WAL").Scan(&mode); err != nil {
		return err
	}
	if mode != "wal" {
		return fmt.Errorf("expected WAL, got %q", mode)
	}
	if len(sources) == 0 {
		return nil
	}

	// Goose's Up commits each migration separately. Use its ordered sources
	// and version store inside one transaction for the entire pending batch.
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if records == 0 {
		if err := history.CreateVersionTable(ctx, tx); err != nil {
			return err
		}
		if err := history.Insert(ctx, tx, database.InsertRequest{Version: 0}); err != nil {
			return err
		}
	}
	for _, source := range sources {
		if err := applySQL(ctx, tx, files, source); err != nil {
			return err
		}
		if err := history.Insert(ctx, tx, database.InsertRequest{Version: source.Version}); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Count version records including Goose's initial zero. A database with no
// records is eligible for initialization only when its schema is empty.
func historyCount(ctx context.Context, conn *sql.Conn, history database.Store, sources []*goose.Source) (int, error) {
	var objects, versions int
	err := conn.QueryRowContext(ctx, `SELECT count(*), count(*) FILTER (WHERE name = 'goose_db_version' AND type = 'table')
 FROM sqlite_schema WHERE name NOT GLOB 'sqlite_*'`).Scan(&objects, &versions)
	if err != nil || objects == 0 {
		return 0, err
	}
	if versions == 0 {
		return 0, fmt.Errorf("database has no Goose history")
	}
	records, err := history.ListMigrations(ctx, conn)
	if err != nil {
		return 0, err
	}
	slices.Reverse(records)
	if len(records) == 0 || !records[0].IsApplied || records[0].Version != 0 {
		return 0, fmt.Errorf("invalid Goose history")
	}
	for i, record := range records[1:] {
		if i >= len(sources) || !record.IsApplied || record.Version != sources[i].Version {
			return 0, fmt.Errorf("incompatible database version %d", record.Version)
		}
	}

	return len(records), nil
}

func applySQL(ctx context.Context, db database.DBTxConn, files fs.FS, source *goose.Source) error {
	sqlFile, err := fs.ReadFile(files, source.Path)
	if err != nil {
		return err
	}
	if _, err := db.ExecContext(ctx, string(sqlFile)); err != nil {
		return fmt.Errorf("apply %s: %w", source.Path, err)
	}
	return nil
}

// Let SQLite produce the expected definitions from the applied scripts. Compare
// only required objects so an unrelated trigger cannot mask an upgrade failure.
func validateSchema(ctx context.Context, conn *sql.Conn, history database.Store, files fs.FS, applied []*goose.Source) error {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		return err
	}
	defer db.Close()
	reference, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer reference.Close()
	if err := history.CreateVersionTable(ctx, reference); err != nil {
		return err
	}
	for _, source := range applied {
		if err := applySQL(ctx, reference, files, source); err != nil {
			return err
		}
	}

	rows, err := reference.QueryContext(ctx, "SELECT type, name, sql FROM sqlite_schema WHERE sql IS NOT NULL")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var kind, name, expected string
		if err := rows.Scan(&kind, &name, &expected); err != nil {
			return err
		}
		var matches bool
		err := conn.QueryRowContext(ctx, `SELECT EXISTS (
			SELECT 1 FROM sqlite_schema WHERE type = ? AND name = ? AND sql = ?
		)`, kind, name, expected).Scan(&matches)
		if err != nil {
			return err
		}
		if !matches {
			return fmt.Errorf("incompatible schema for %s %q", kind, name)
		}
	}
	return rows.Err()
}
