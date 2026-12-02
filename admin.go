package headprobe

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/caddyserver/caddy/v2"
)

func init() {
	caddy.RegisterModule(Admin{})
}

// Admin adds /headprobe/stats and /headprobe/reset to Caddy's admin API.
type Admin struct{}

func (Admin) CaddyModule() caddy.ModuleInfo {
	return caddy.ModuleInfo{
		ID:  "admin.api.headprobe",
		New: func() caddy.Module { return new(Admin) },
	}
}

func (Admin) Routes() []caddy.AdminRoute {
	return []caddy.AdminRoute{
		{Pattern: "/headprobe/stats", Handler: caddy.AdminHandlerFunc(handleStats)},
		{Pattern: "/headprobe/reset", Handler: caddy.AdminHandlerFunc(handleReset)},
	}
}

func handleStats(w http.ResponseWriter, r *http.Request) error {
	if r.Method != http.MethodGet {
		return caddy.APIError{HTTPStatus: http.StatusMethodNotAllowed, Err: fmt.Errorf("use GET")}
	}
	registryMu.Lock()
	out := map[string][]ServerStats{}
	for name, h := range registry {
		out[name] = h.Stats()
	}
	registryMu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	return json.NewEncoder(w).Encode(out)
}

func handleReset(w http.ResponseWriter, r *http.Request) error {
	if r.Method != http.MethodPost {
		return caddy.APIError{HTTPStatus: http.StatusMethodNotAllowed, Err: fmt.Errorf("use POST")}
	}
	registryMu.Lock()
	for _, h := range registry {
		h.Reset()
	}
	registryMu.Unlock()
	_, err := w.Write([]byte("ok\n"))
	return err
}

var _ caddy.AdminRouter = Admin{}
