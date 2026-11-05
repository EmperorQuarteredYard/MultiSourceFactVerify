package contracttest

import "testing"

// dbName gates which database the destructive suites are allowed to wipe. A
// wrong answer here would let a typo in MSFV_CONTRACT_DSN truncate the
// development database, so the URL shape is pinned by a test (13 §13.3).
func TestDBName(t *testing.T) {
	cases := []struct {
		dsn  string
		want string
	}{
		{"postgres://msfv:msfv_pass@127.0.0.1:15432/msfv_contract?sslmode=disable", "msfv_contract"},
		{"postgres://msfv:msfv_pass@127.0.0.1:15432/msfv_contract", "msfv_contract"},
		{"postgresql://user:p%40ss@host:5432/msfv_test?sslmode=require&pool_max_conns=5", "msfv_test"},
		{"host=127.0.0.1 port=5432 user=msfv dbname=msfv_contract sslmode=disable", ""},
		{"", ""},
	}
	for _, c := range cases {
		if got := dbName(c.dsn); got != c.want {
			t.Errorf("dbName(%q) = %q, want %q", c.dsn, got, c.want)
		}
	}
}
