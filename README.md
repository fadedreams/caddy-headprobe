# caddy-headprobe

A load balancing policy for Caddy's `reverse_proxy`, based on the
"power of two choices" algorithm.

For each request it picks two different servers, looks at how busy each one is
right now, and sends the request to the less busy one. If that server fails,
the request is retried on a server it has not tried yet.

## Features

* Two-choice selection using live in-flight counts, so slow servers get fewer requests
* Weights
* Retries that skip servers the request has already tried
* Uses Caddy's passive health checks (`fail_duration`, `max_fails`)
* Stats and reset through Caddy's admin API

## Installation

```
caddy add-package github.com/fadedreams/caddy-headprobe
```

Or build it yourself:

```
xcaddy build --with github.com/fadedreams/caddy-headprobe
```

## Quick example

```
example.com {
	reverse_proxy 10.0.0.1:8080 10.0.0.2:8080 10.0.0.3:8080 {
		lb_policy headprobe {
			name    main
			weights 3 1 1
		}
		lb_try_duration 2s
		lb_try_interval 10ms
		fail_duration   10s
		max_fails       3
	}
}
```

## Options

| option | default | meaning |
|---|---|---|
| `name` | `default` | name of this balancer in the stats. Balancers need different names |
| `weights` | all 1 | one whole number per upstream, in the order the upstreams are listed |

A server with weight 3 receives more traffic than a server with weight 1, but
under heavy load the policy also favors the less busy server, so the split is
not an exact ratio.

## Retries

Retries are switched on by `lb_try_duration` on `reverse_proxy`. When Caddy asks
for another server, headprobe picks one the request has not tried yet. If every
server has been tried, or none is available, the request fails with the error
Caddy chooses (usually 502).

## Health checks

headprobe does not send probe requests. It skips servers that Caddy marks as
unavailable (set `fail_duration` and `max_fails`). If every server is marked
down, it uses them anyway instead of refusing all requests.

## Stats and reset

```
curl localhost:2019/headprobe/stats
curl -X POST localhost:2019/headprobe/reset
```

`stats` returns, per balancer name and server: weight, in-flight requests,
recent fails, availability and how many times the server was picked. `reset`
clears the pick counters. The admin API listens on localhost by default, keep it
that way.

## Run the tests

```
xcaddy build --with github.com/fadedreams/caddy-headprobe=.
./test/run.sh
```

Needs `python3`, `curl` and `xargs`.

## Author

fadedreams

## License

BSD 2-Clause. See `LICENSE`.
