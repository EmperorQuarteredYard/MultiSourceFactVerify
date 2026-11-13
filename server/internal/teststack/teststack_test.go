package teststack

import "testing"

// The compose output is the only thing between a started container and the
// suites connecting to it, and it differs by platform (Windows prints
// 0.0.0.0:PORT, Linux usually 0.0.0.0:PORT too, IPv6 maps print [::]:PORT).
func TestParseHostPort(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want int
		bad  bool
	}{
		{"ipv4 wildcard", "0.0.0.0:14530\n", 14530, false},
		{"loopback", "127.0.0.1:14530", 14530, false},
		{"ipv6", "[::]:14530\n", 14530, false},
		{"two mappings takes first", "0.0.0.0:14530\n[::]:14530\n", 14530, false},
		{"empty", "", 0, true},
		{"no colon", "14530", 0, true},
		{"trailing colon", "0.0.0.0:", 0, true},
		{"not a number", "0.0.0.0:abc", 0, true},
		{"out of range", "0.0.0.0:70000", 0, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := parseHostPort(c.in)
			if c.bad {
				if err == nil {
					t.Fatalf("parseHostPort(%q) = %d, want an error", c.in, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseHostPort(%q): %v", c.in, err)
			}
			if got != c.want {
				t.Errorf("parseHostPort(%q) = %d, want %d", c.in, got, c.want)
			}
		})
	}
}

// Compose project names allow only [a-z0-9_-]; a package path contains
// slashes and the name goes into container, volume and network names.
func TestSanitize(t *testing.T) {
	cases := map[string]string{
		"contracttest":          "contracttest",
		"internal/contracttest": "internal-contracttest",
		"Live_Test":             "live_test",
		"":                      "stack",
		"a b":                   "a-b",
	}
	for in, want := range cases {
		if got := sanitize(in); got != want {
			t.Errorf("sanitize(%q) = %q, want %q", in, got, want)
		}
	}
}

// Two suites must never resolve to the same project, or they share a volume
// and wipe each other's data.
func TestSanitizeKeepsPackagesApart(t *testing.T) {
	a := sanitize("contracttest")
	b := sanitize("livetest")
	if a == b {
		t.Fatalf("contracttest and livetest share project name %q", a)
	}
}

func TestOptionsDefaults(t *testing.T) {
	o := Options{}.withDefaults()
	if o.Database != "msfv_contract" {
		t.Errorf("Database = %q", o.Database)
	}
	// Both suites refuse Redis index 0, so the default must never be 0.
	if o.RedisDB == 0 {
		t.Error("RedisDB default must be non-zero")
	}
	if o.PostgresImage != "pgvector/pgvector:pg17" {
		t.Errorf("PostgresImage = %q: the migrations need pgvector", o.PostgresImage)
	}
	if o.WaitTimeout <= 0 {
		t.Errorf("WaitTimeout = %v", o.WaitTimeout)
	}
}

func TestAddr(t *testing.T) {
	got, err := Addr("postgres://msfv:msfv_pass@127.0.0.1:14530/msfv_contract?sslmode=disable")
	if err != nil {
		t.Fatalf("Addr: %v", err)
	}
	if got != "127.0.0.1:14530" {
		t.Errorf("Addr = %q", got)
	}
}
