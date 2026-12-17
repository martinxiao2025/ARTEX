package server

import (
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Autumn-27/artex/db"
	"github.com/Autumn-27/artex/sandbox"
)

// TestSandboxEgressFromCodeSources: the hosts of a task's Git code sources
// are part of the task sandbox's egress grant, so the fetch reaches them
// through the task proxy. An address written as one is granted as itself.
func TestSandboxEgressFromCodeSources(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("ARTEX_PG_DSN"))
	if dsn == "" {
		t.Skip("ARTEX_PG_DSN not set")
	}
	pg, err := db.Open(dsn)
	if err != nil {
		db.SkipPGUnavailable(t, err)
	}
	t.Cleanup(func() { _ = pg.Close() })

	suffix := strconv.FormatInt(time.Now().UnixNano(), 36)
	task, err := pg.CreateTask("code-source-egress-"+suffix, "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pg.DeleteTask(task.ID) })
	specs := []db.CodeSourceSpec{}
	for _, raw := range []string{"git@gitlab-" + suffix + ".corp.example:group/shop.git", "https://github.com/org/shop-web.git", "git@10.20.30.50:org/other.git"} {
		spec, err := db.CodeSourceInput{URL: raw}.Normalize()
		if err != nil {
			t.Fatal(err)
		}
		specs = append(specs, spec)
	}
	if _, err := pg.InsertCodeSources(t.Context(), task.ID, specs); err != nil {
		t.Fatal(err)
	}

	// Before any scope row exists the code hosts alone are the grant.
	info := taskSandboxRunInfo(pg, t.TempDir(), strconv.FormatInt(task.ID, 10))
	for _, want := range []string{"gitlab-" + suffix + ".corp.example", "github.com"} {
		if !scopeHas(info.ScopeDomains, want) {
			t.Errorf("%s missing from ScopeDomains=%v", want, info.ScopeDomains)
		}
	}
	if !scopeHas(info.ScopeCIDRs, "10.20.30.50/32") {
		t.Errorf("the address of a code host missing from ScopeCIDRs=%v", info.ScopeCIDRs)
	}

	// The proxy answers for that address and nothing beside it.
	pol, err := sandbox.NewEgressPolicy(info.TaskID, info.ScopeDomains, info.ScopeCIDRs, nil)
	if err != nil {
		t.Fatalf("NewEgressPolicy: %v", err)
	}
	if err := pol.CheckURL(t.Context(), "http://10.20.30.50/"); err != nil {
		t.Fatalf("the code host's address was refused: %v", err)
	}
	if err := pol.CheckURL(t.Context(), "http://10.20.30.51/"); err == nil {
		t.Fatal("an address beside the code host was accepted")
	}
}
