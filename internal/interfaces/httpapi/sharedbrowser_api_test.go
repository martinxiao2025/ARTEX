package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Autumn-27/artex/internal/runtime/sharedbrowser"
)

// TestSharedBrowserOptInDefaultOff verifies that the shared browser is off by
// default unless explicitly enabled.
func TestSharedBrowserOptInDefaultOff(t *testing.T) {
	s := &Server{}
	if s.sharedBrowserOn || s.browser != nil {
		t.Fatalf("shared browser must default to off")
	}
	w := httptest.NewRecorder()
	s.browserStatus(w, httptest.NewRequest(http.MethodGet, "/api/browser/status", nil))
	if w.Code != 200 {
		t.Fatalf("status HTTP %d", w.Code)
	}
	var st sharedbrowser.Status
	if err := json.Unmarshal(w.Body.Bytes(), &st); err != nil || st.Enabled || st.Running {
		t.Fatalf("unexpected default status: %+v err=%v", st, err)
	}
	w2 := httptest.NewRecorder()
	s.browserStart(w2, httptest.NewRequest(http.MethodPost, "/api/browser/start", nil))
	if w2.Code != 409 || !strings.Contains(w2.Body.String(), "opt-in") {
		t.Fatalf("disabled start: code=%d body=%s", w2.Code, w2.Body.String())
	}
}
