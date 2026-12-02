package headprobe

import (
	"math/rand/v2"
	"net/http"

	"github.com/caddyserver/caddy/v2"
	"github.com/caddyserver/caddy/v2/caddyconfig/caddyfile"
	"github.com/caddyserver/caddy/v2/modules/caddyhttp/reverseproxy"
)

func init() {
	caddy.RegisterModule(Headprobe{})
}

// Headprobe is a load balancing policy for reverse_proxy.
type Headprobe struct{}

func (Headprobe) CaddyModule() caddy.ModuleInfo {
	return caddy.ModuleInfo{
		ID:  "http.reverse_proxy.selection_policies.headprobe",
		New: func() caddy.Module { return new(Headprobe) },
	}
}

// Select picks one available upstream at random.
func (h *Headprobe) Select(pool reverseproxy.UpstreamPool, r *http.Request, w http.ResponseWriter) *reverseproxy.Upstream {
	var avail []*reverseproxy.Upstream
	for _, u := range pool {
		if u.Available() {
			avail = append(avail, u)
		}
	}
	if len(avail) == 0 {
		return nil
	}
	return avail[rand.IntN(len(avail))]
}

// UnmarshalCaddyfile parses `lb_policy headprobe`. No options yet.
func (h *Headprobe) UnmarshalCaddyfile(d *caddyfile.Dispenser) error {
	d.Next() // consume the policy name
	if d.NextArg() {
		return d.ArgErr()
	}
	return nil
}

var (
	_ reverseproxy.Selector = (*Headprobe)(nil)
	_ caddyfile.Unmarshaler = (*Headprobe)(nil)
)
