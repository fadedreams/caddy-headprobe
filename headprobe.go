// Package headprobe is a "power of two choices" load balancing policy for
// Caddy's reverse_proxy. For each request it draws two different upstreams and
// sends the request to the less busy one.
package headprobe

import (
	"fmt"
	"math/rand/v2"
	"net/http"
	"strconv"
	"sync"
	"sync/atomic"

	"github.com/caddyserver/caddy/v2"
	"github.com/caddyserver/caddy/v2/caddyconfig/caddyfile"
	"github.com/caddyserver/caddy/v2/modules/caddyhttp"
	"github.com/caddyserver/caddy/v2/modules/caddyhttp/reverseproxy"
)

func init() {
	caddy.RegisterModule(new(Headprobe))
}

// Headprobe is a "power of two choices" load balancing policy for reverse_proxy.
type Headprobe struct {
	// Name identifies this balancer in the stats. Balancers need different names.
	Name string `json:"name,omitempty"`
	// Weights are matched to the upstreams in the order they are listed.
	Weights []int `json:"weights,omitempty"`

	varKey string
	pool   atomic.Pointer[reverseproxy.UpstreamPool]
	picks  sync.Map // dial address -> *atomic.Int64
}

var (
	registryMu sync.Mutex
	registry   = map[string]*Headprobe{}
)

func (*Headprobe) CaddyModule() caddy.ModuleInfo {
	return caddy.ModuleInfo{
		ID:  "http.reverse_proxy.selection_policies.headprobe",
		New: func() caddy.Module { return new(Headprobe) },
	}
}

func (h *Headprobe) Provision(ctx caddy.Context) error {
	if h.Name == "" {
		h.Name = "default"
	}
	for _, w := range h.Weights {
		if w < 1 {
			return fmt.Errorf("headprobe: weight must be at least 1, got %d", w)
		}
	}
	h.varKey = "headprobe." + h.Name + ".tried"
	registryMu.Lock()
	registry[h.Name] = h
	registryMu.Unlock()
	return nil
}

func (h *Headprobe) Cleanup() error {
	registryMu.Lock()
	defer registryMu.Unlock()
	if registry[h.Name] == h {
		delete(registry, h.Name)
	}
	return nil
}

type candidate struct {
	u      *reverseproxy.Upstream
	weight int
}

func (h *Headprobe) weight(i int) int {
	if i < len(h.Weights) {
		return h.Weights[i]
	}
	return 1
}

func pickWeighted(c []candidate) int {
	total := 0
	for _, x := range c {
		total += x.weight
	}
	n := rand.IntN(total)
	for i, x := range c {
		if n < x.weight {
			return i
		}
		n -= x.weight
	}
	return len(c) - 1
}

// triedSet returns the set of upstreams this request has already been sent to.
func (h *Headprobe) triedSet(r *http.Request) map[string]bool {
	if m, ok := caddyhttp.GetVar(r.Context(), h.varKey).(map[string]bool); ok {
		return m
	}
	m := map[string]bool{}
	caddyhttp.SetVar(r.Context(), h.varKey, m)
	return m
}

// Select draws two different upstreams (weighted random) that this request has
// not tried yet, and returns the one with less load per unit of weight.
func (h *Headprobe) Select(pool reverseproxy.UpstreamPool, r *http.Request, w http.ResponseWriter) *reverseproxy.Upstream {
	h.pool.Store(&pool)
	tried := h.triedSet(r)

	var up, down []candidate
	anyAvailable := false
	for i, u := range pool {
		ok := u.Available()
		if ok {
			anyAvailable = true
		}
		if tried[u.Dial] {
			continue
		}
		c := candidate{u, h.weight(i)}
		if ok {
			up = append(up, c)
		} else {
			down = append(down, c)
		}
	}
	cands := up
	if len(cands) == 0 && !anyAvailable {
		cands = down // every server is marked down: use them anyway
	}
	if len(cands) == 0 {
		return nil
	}

	first := pickWeighted(cands)
	chosen := cands[first]
	if len(cands) > 1 {
		rest := make([]candidate, 0, len(cands)-1)
		rest = append(rest, cands[:first]...)
		rest = append(rest, cands[first+1:]...)
		second := rest[pickWeighted(rest)]
		// in-flight / weight, compared by cross multiplication
		if second.u.NumRequests()*chosen.weight < chosen.u.NumRequests()*second.weight {
			chosen = second
		}
	}

	tried[chosen.u.Dial] = true
	v, _ := h.picks.LoadOrStore(chosen.u.Dial, new(atomic.Int64))
	v.(*atomic.Int64).Add(1)
	return chosen.u
}

// ServerStats is one upstream in a stats snapshot.
type ServerStats struct {
	Dial      string `json:"dial"`
	Weight    int    `json:"weight"`
	Inflight  int    `json:"inflight"`
	Fails     int    `json:"fails"`
	Available bool   `json:"available"`
	Picks     int64  `json:"picks"`
}

// Stats returns a snapshot of the last pool this balancer saw.
func (h *Headprobe) Stats() []ServerStats {
	p := h.pool.Load()
	out := []ServerStats{}
	if p == nil {
		return out
	}
	for i, u := range *p {
		var picks int64
		if v, ok := h.picks.Load(u.Dial); ok {
			picks = v.(*atomic.Int64).Load()
		}
		out = append(out, ServerStats{
			Dial:      u.Dial,
			Weight:    h.weight(i),
			Inflight:  u.NumRequests(),
			Fails:     u.Fails(),
			Available: u.Available(),
			Picks:     picks,
		})
	}
	return out
}

// Reset clears the pick counters.
func (h *Headprobe) Reset() {
	h.picks.Range(func(k, _ any) bool {
		h.picks.Delete(k)
		return true
	})
}

// UnmarshalCaddyfile parses:
//
//	lb_policy headprobe {
//	    name    main
//	    weights 3 1 1
//	}
func (h *Headprobe) UnmarshalCaddyfile(d *caddyfile.Dispenser) error {
	d.Next() // consume the policy name
	if d.NextArg() {
		return d.ArgErr()
	}
	for d.NextBlock(0) {
		switch d.Val() {
		case "name":
			if !d.NextArg() {
				return d.ArgErr()
			}
			h.Name = d.Val()
			if d.NextArg() {
				return d.ArgErr()
			}
		case "weights":
			args := d.RemainingArgs()
			if len(args) == 0 {
				return d.ArgErr()
			}
			for _, a := range args {
				n, err := strconv.Atoi(a)
				if err != nil || n < 1 {
					return d.Errf("weight must be a whole number of at least 1: %s", a)
				}
				h.Weights = append(h.Weights, n)
			}
		default:
			return d.Errf("unknown option: %s", d.Val())
		}
	}
	return nil
}

var (
	_ reverseproxy.Selector = (*Headprobe)(nil)
	_ caddy.Provisioner     = (*Headprobe)(nil)
	_ caddy.CleanerUpper    = (*Headprobe)(nil)
	_ caddyfile.Unmarshaler = (*Headprobe)(nil)
)
