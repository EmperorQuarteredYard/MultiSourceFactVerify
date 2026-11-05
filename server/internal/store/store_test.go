package store

import "testing"

// rebind rewrites `?` to `$n`. Every query in this package is written with `?`
// and several are assembled at runtime by appending conditions, so a wrong
// rewrite silently binds arguments to the wrong positions.
func TestRebind(t *testing.T) {
	cases := []struct {
		name  string
		in    string
		want  string
	}{
		{"no placeholders", `SELECT COUNT(1) FROM users`, `SELECT COUNT(1) FROM users`},
		{"simple", `SELECT id FROM users WHERE email = ? AND status = ?`, `SELECT id FROM users WHERE email = $1 AND status = $2`},
		{"ten plus", `SELECT ? FROM t WHERE a = ? AND b = ? AND c = ? AND d = ? AND e = ? AND f = ? AND g = ? AND h = ? AND i = ? AND j = ?`,
			`SELECT $1 FROM t WHERE a = $2 AND b = $3 AND c = $4 AND d = $5 AND e = $6 AND f = $7 AND g = $8 AND h = $9 AND i = $10 AND j = $11`},
		{"question inside literal", `SELECT id FROM t WHERE note = 'why?' AND id = ?`, `SELECT id FROM t WHERE note = 'why?' AND id = $1`},
		{"escaped quote inside literal", `SELECT 'it''s ?' , ?`, `SELECT 'it''s ?' , $1`},
		{"question inside identifier", `SELECT "weird?col" FROM t WHERE x = ?`, `SELECT "weird?col" FROM t WHERE x = $1`},
		{"line comment", "SELECT 1 -- what?\nFROM t WHERE x = ?", "SELECT 1 -- what?\nFROM t WHERE x = $1"},
		{"block comment", `SELECT 1 /* ? */ FROM t WHERE x = ?`, `SELECT 1 /* ? */ FROM t WHERE x = $1`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := rebind(c.in); got != c.want {
				t.Errorf("rebind()\n got: %s\nwant: %s", got, c.want)
			}
		})
	}
}

// SplitStatements must not cut a PostgreSQL function body at the semicolons
// inside its $$ block, and must not drop a line that merely contains `--`
// inside a string. Both are new failure modes that MySQL migrations did not
// have (13 §13.4).
func TestSplitStatements(t *testing.T) {
	body := `-- header comment
CREATE TABLE IF NOT EXISTS t (id int);

CREATE OR REPLACE FUNCTION f() RETURNS trigger AS $$
BEGIN
  NEW.updated_at = now();
  RETURN NEW;
END;
$$ LANGUAGE plpgsql;

INSERT INTO t VALUES (1);

CREATE TRIGGER trg BEFORE UPDATE ON t
  FOR EACH ROW EXECUTE FUNCTION f()
`
	got := SplitStatements(body)
	want := 4
	if len(got) != want {
		t.Fatalf("got %d statements, want %d: %#v", len(got), want, got)
	}
	if got[1] != "CREATE OR REPLACE FUNCTION f() RETURNS trigger AS $$\nBEGIN\n  NEW.updated_at = now();\n  RETURN NEW;\nEND;\n$$ LANGUAGE plpgsql" {
		t.Errorf("function body was split: %q", got[1])
	}
	if got[3] != "CREATE TRIGGER trg BEFORE UPDATE ON t\n  FOR EACH ROW EXECUTE FUNCTION f()" {
		t.Errorf("last statement missing its trailing semicolon handling: %q", got[3])
	}
}

func TestSplitStatementsKeepsDoubleDashInsideLiteral(t *testing.T) {
	got := SplitStatements("INSERT INTO t VALUES ('a -- b');\n")
	if len(got) != 1 || got[0] != "INSERT INTO t VALUES ('a -- b')" {
		t.Fatalf("got %#v", got)
	}
}

func TestSplitStatementsTracksDollarTag(t *testing.T) {
	if tag := scanDollarTag("SELECT $$ body", ""); tag != "$$" {
		t.Fatalf("opening tag = %q", tag)
	}
	if tag := scanDollarTag("END; $$ LANGUAGE plpgsql;", "$$"); tag != "" {
		t.Fatalf("closing tag = %q", tag)
	}
	if tag := scanDollarTag("SELECT $body$ x", ""); tag != "$body$" {
		t.Fatalf("named tag = %q", tag)
	}
	// A bare price is not a dollar quote.
	if tag := scanDollarTag("price = $5", ""); tag != "" {
		t.Fatalf("bare $5 treated as tag: %q", tag)
	}
}
