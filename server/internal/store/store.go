// Package store provides PostgreSQL access and the migration runner.
package store

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"sort"
	"strings"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// DB wraps the sql handle shared by all repositories.
//
// Queries are written with `?` placeholders (the shape the codebase was written
// in) and rebound to PostgreSQL's `$n` form on the way to the driver. That keeps
// the 120-odd call sites free of positional numbering, which is easy to break
// when a condition is appended at runtime. See rebind.
type DB struct{ db *sql.DB }

// Open connects to PostgreSQL and verifies the connection.
func Open(ctx context.Context, dsn string) (*DB, error) {
	h, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, err
	}
	h.SetMaxOpenConns(25)
	h.SetMaxIdleConns(10)
	h.SetConnMaxLifetime(30 * time.Minute)
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := h.PingContext(ctx); err != nil {
		_ = h.Close()
		return nil, fmt.Errorf("postgres ping: %w", err)
	}
	return &DB{db: h}, nil
}

// Close releases the pool.
func (d *DB) Close() error { return d.db.Close() }

// PingContext checks the connection without rebinding.
func (d *DB) PingContext(ctx context.Context) error { return d.db.PingContext(ctx) }

// ExecContext runs a statement with rebinding.
func (d *DB) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	return d.db.ExecContext(ctx, rebind(query), args...)
}

// QueryContext runs a query with rebinding.
func (d *DB) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	return d.db.QueryContext(ctx, rebind(query), args...)
}

// QueryRowContext runs a single-row query with rebinding.
func (d *DB) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	return d.db.QueryRowContext(ctx, rebind(query), args...)
}

// BeginTx starts a transaction whose statements are rebound the same way.
func (d *DB) BeginTx(ctx context.Context, opts *sql.TxOptions) (*Tx, error) {
	tx, err := d.db.BeginTx(ctx, opts)
	if err != nil {
		return nil, err
	}
	return &Tx{tx: tx}, nil
}

// Tx is the rebinding counterpart of sql.Tx.
type Tx struct{ tx *sql.Tx }

// ExecContext runs a statement with rebinding.
func (t *Tx) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	return t.tx.ExecContext(ctx, rebind(query), args...)
}

// QueryContext runs a query with rebinding.
func (t *Tx) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	return t.tx.QueryContext(ctx, rebind(query), args...)
}

// QueryRowContext runs a single-row query with rebinding.
func (t *Tx) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	return t.tx.QueryRowContext(ctx, rebind(query), args...)
}

// Commit commits the transaction.
func (t *Tx) Commit() error { return t.tx.Commit() }

// Rollback aborts the transaction. Calling it after Commit is a no-op error,
// which every caller already ignores via defer.
func (t *Tx) Rollback() error { return t.tx.Rollback() }

// rebind rewrites `?` placeholders to `$1`, `$2`, … skipping anything inside
// string literals, quoted identifiers, and comments. A literal `?` in SQL (for
// example inside a LIKE pattern) is therefore safe, and so is an appended
// condition built at runtime.
func rebind(query string) string {
	if !strings.ContainsRune(query, '?') {
		return query
	}
	var b strings.Builder
	b.Grow(len(query) + 8)
	n := 0
	for i := 0; i < len(query); i++ {
		c := query[i]
		switch c {
		case '\'':
			j := skipQuoted(query, i, '\'')
			b.WriteString(query[i:j])
			i = j - 1
		case '"':
			j := skipQuoted(query, i, '"')
			b.WriteString(query[i:j])
			i = j - 1
		case '-':
			if i+1 < len(query) && query[i+1] == '-' {
				j := strings.IndexByte(query[i:], '\n')
				if j < 0 {
					b.WriteString(query[i:])
					i = len(query)
				} else {
					b.WriteString(query[i : i+j+1])
					i += j
				}
			} else {
				b.WriteByte(c)
			}
		case '/':
			if i+1 < len(query) && query[i+1] == '*' {
				j := strings.Index(query[i+2:], "*/")
				if j < 0 {
					b.WriteString(query[i:])
					i = len(query)
				} else {
					b.WriteString(query[i : i+2+j+2])
					i += 2 + j + 1
				}
			} else {
				b.WriteByte(c)
			}
		case '?':
			n++
			b.WriteByte('$')
			b.WriteString(itoa(n))
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

// skipQuoted returns the index just past the closing quote of a literal that
// starts at start. Doubled quotes inside are part of the literal.
func skipQuoted(s string, start int, quote byte) int {
	for i := start + 1; i < len(s); i++ {
		if s[i] != quote {
			continue
		}
		if i+1 < len(s) && s[i+1] == quote {
			i++
			continue
		}
		return i + 1
	}
	return len(s)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [12]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

// Migrate applies every *.sql in fsys in lexical order. Idempotent: applied
// versions are recorded in schema_migrations and skipped on re-run.
func (d *DB) Migrate(ctx context.Context, fsys fs.FS) ([]string, error) {
	if _, err := d.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version    text        NOT NULL PRIMARY KEY,
		applied_at timestamptz NOT NULL DEFAULT now()
	)`); err != nil {
		return nil, err
	}
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".sql") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)

	var applied []string
	for _, name := range names {
		var exists int
		if err := d.QueryRowContext(ctx, `SELECT COUNT(1) FROM schema_migrations WHERE version = ?`, name).Scan(&exists); err != nil {
			return applied, err
		}
		if exists > 0 {
			continue
		}
		body, err := fs.ReadFile(fsys, name)
		if err != nil {
			return applied, err
		}
		for _, stmt := range SplitStatements(string(body)) {
			if _, err := d.ExecContext(ctx, stmt); err != nil {
				return applied, fmt.Errorf("migration %s: %w", name, err)
			}
		}
		if _, err := d.ExecContext(ctx, `INSERT INTO schema_migrations (version) VALUES (?)`, name); err != nil {
			return applied, err
		}
		applied = append(applied, name)
	}
	return applied, nil
}

// SplitStatements splits a SQL file on line-final semicolons, dropping comment
// lines and keeping semicolons that sit inside dollar-quoted blocks intact.
//
// PostgreSQL function bodies use `$$ … ; … $$`, so a naive line-end splitter
// would cut a trigger function in half. Comments are only recognised at the
// start of a line, so a `--` inside a string literal is not mistaken for one.
func SplitStatements(body string) []string {
	var out []string
	var cur strings.Builder
	var dollarTag string // non-empty while inside a $tag$ … $tag$ block
	for _, line := range strings.Split(body, "\n") {
		trimmed := strings.TrimSpace(line)
		if dollarTag == "" && (trimmed == "" || strings.HasPrefix(trimmed, "--")) {
			continue
		}
		cur.WriteString(line)
		cur.WriteString("\n")
		dollarTag = scanDollarTag(trimmed, dollarTag)
		if dollarTag != "" {
			continue
		}
		if strings.HasSuffix(trimmed, ";") {
			stmt := strings.TrimSuffix(strings.TrimSpace(cur.String()), ";")
			if stmt != "" {
				out = append(out, stmt)
			}
			cur.Reset()
		}
	}
	if rest := strings.TrimSpace(cur.String()); rest != "" {
		out = append(out, rest)
	}
	return out
}

// scanDollarTag toggles the dollar-quote state when a line opens or closes a
// $tag$ block. The tag must be $ followed by an optional identifier and another
// $, so a bare price like "$5" is not treated as a quote.
func scanDollarTag(line, current string) string {
	for i := 0; i < len(line); i++ {
		if line[i] != '$' {
			continue
		}
		j := i + 1
		for j < len(line) && (line[j] == '_' || line[j] >= 'a' && line[j] <= 'z' ||
			line[j] >= 'A' && line[j] <= 'Z' || line[j] >= '0' && line[j] <= '9') {
			j++
		}
		if j >= len(line) || line[j] != '$' {
			continue
		}
		tag := line[i : j+1]
		if current == "" {
			current = tag
		} else if current == tag {
			current = ""
		}
		i = j
	}
	return current
}
