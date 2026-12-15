package httpapi

import (
	"testing"

	"github.com/Autumn-27/artex/internal/runtime/isolation"
)

func TestWithExecPrivilegeSetsServerField(t *testing.T) {
	s := &Server{}
	p := isolation.ExecPrivilege{Enabled: true, UID: 10001, GID: 10001}
	WithExecPrivilege(p)(s)
	if s.execPriv != p {
		t.Fatalf("execPriv = %+v, want %+v", s.execPriv, p)
	}
}
