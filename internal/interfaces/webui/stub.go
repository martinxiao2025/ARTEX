//go:build !embedui

package webui

import "net/http"

// Handler is the no-embed stub (default build). The frontend is NOT bundled
// into this binary — run it separately with `cd web && npm run dev` during
// development. Build the bundled single-binary with:
//
//	cd web && npm run build:static       # produces web/out
//	cp -r web/out internal/interfaces/webui/dist    # (or use the build script)
//	go build -tags embedui ./cmd/artex
func Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "Frontend is not embedded in this binary (use next dev for development; build with -tags embedui for release)", http.StatusNotFound)
	})
}
