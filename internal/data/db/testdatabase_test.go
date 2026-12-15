package db

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// noDatabaseConfigured removes every source of a database for the test: the DSN
// variable, the ARTEX_PG_* parts, and a config.json in the working directory.
func noDatabaseConfigured(t *testing.T) {
	t.Helper()
	for _, name := range []string{"ARTEX_PG_DSN", "ARTEX_PG_HOST", "ARTEX_PG_PORT", "ARTEX_PG_USER",
		"ARTEX_PG_PASSWORD", "ARTEX_PG_DBNAME", "ARTEX_PG_SSLMODE"} {
		t.Setenv(name, "")
	}
	t.Setenv("ARTEX_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	// Open keys the once-per-process schema build on this value.
	prev := suffixedTestDSN
	t.Cleanup(func() { suffixedTestDSN = prev })
}

// With the ARTEX_PG_* parts, the form docker-compose.yml passes to the panel,
// every test package still gets a database of its own: the suffixed
// ARTEX_PG_DSN is assembled from the parts, password percent-encoded.
func TestSuffixTestDatabaseFromEnvParts(t *testing.T) {
	noDatabaseConfigured(t)
	const password = "p@ss w:rd/%"
	t.Setenv("ARTEX_PG_HOST", "postgres")
	t.Setenv("ARTEX_PG_PORT", "5432")
	t.Setenv("ARTEX_PG_USER", "artex")
	t.Setenv("ARTEX_PG_PASSWORD", password)
	t.Setenv("ARTEX_PG_DBNAME", "artex")
	t.Setenv("ARTEX_PG_SSLMODE", "disable")

	SuffixTestDatabase("db")

	got := os.Getenv("ARTEX_PG_DSN")
	u, err := url.Parse(got)
	if err != nil {
		t.Fatalf("ARTEX_PG_DSN = %q: %v", got, err)
	}
	gotPassword, hasPassword := "", false
	if u.User != nil {
		gotPassword, hasPassword = u.User.Password()
	}
	if u.Path != "/artex_db" || u.Host != "postgres:5432" || !hasPassword || gotPassword != password {
		t.Fatalf("ARTEX_PG_DSN = %q, want the artex_db database with the password intact", got)
	}
	dsn, source, err := DSN()
	if err != nil || dsn != got || source != "environment variable ARTEX_PG_DSN" {
		t.Fatalf("DSN() = %q, %q, %v; want the suffixed %q from ARTEX_PG_DSN", dsn, source, err, got)
	}
}

// An explicit ARTEX_PG_DSN keeps precedence over the parts.
func TestSuffixTestDatabasePrefersExplicitDSN(t *testing.T) {
	noDatabaseConfigured(t)
	t.Setenv("ARTEX_PG_DSN", "postgres://u:p@explicit.example/artex")
	t.Setenv("ARTEX_PG_HOST", "ignored.example")

	SuffixTestDatabase("agent")

	if got := os.Getenv("ARTEX_PG_DSN"); got != "postgres://u:p@explicit.example/artex_agent" {
		t.Fatalf("ARTEX_PG_DSN = %q, want the explicit DSN under a suffixed name", got)
	}
}

// A database that comes from config.json, or none at all, is left alone.
func TestSuffixTestDatabaseLeavesOtherSourcesAlone(t *testing.T) {
	noDatabaseConfigured(t)

	SuffixTestDatabase("db")
	if got := os.Getenv("ARTEX_PG_DSN"); got != "" {
		t.Fatalf("no database configured, ARTEX_PG_DSN = %q, want it untouched", got)
	}
	if _, _, err := DSN(); err == nil {
		t.Fatal("DSN() succeeded with no database configured")
	}

	cfg := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(cfg, []byte(`{"database":{"dsn":"postgres://u:p@db.example/artex"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ARTEX_CONFIG", cfg)

	SuffixTestDatabase("db")
	if got := os.Getenv("ARTEX_PG_DSN"); got != "" {
		t.Fatalf("database from %s, ARTEX_PG_DSN = %q, want it untouched", cfg, got)
	}
	dsn, source, err := DSN()
	if err != nil || dsn != "postgres://u:p@db.example/artex" || !strings.HasPrefix(source, "config file") {
		t.Fatalf("DSN() = %q, %q, %v; want the unsuffixed config-file DSN", dsn, source, err)
	}
}
