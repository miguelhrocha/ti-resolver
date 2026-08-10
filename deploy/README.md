# Running and deploying

Operational notes only. The game rules and how to use the resolver are in the
[main README](../README.md).

## Run

```sh
go run .
```

Open <http://localhost:8080>. Set `PORT` to use another port.

| Variable | Purpose |
| --- | --- |
| `PORT` | Listening port. Defaults to `8080`. |
| `TI_ICON_DIR` | Optional directory of your own faction and unit artwork. See the main README. |
| `TLS_CERT`, `TLS_KEY` | Optional PEM paths. Set both to serve HTTPS directly. Leave unset behind a proxy. |
| `HTTP_REDIRECT_ADDR` | Optional, only with direct TLS. For example `:80`, to redirect plain HTTP to HTTPS. |

## Deploying

The binary embeds every template, stylesheet, and icon, so a deployment is one static
file with no runtime assets and no database.

### HTTPS

The app is scheme agnostic: it sets no cookies, issues no redirects, and builds no
absolute URLs. **On any platform that terminates TLS for you, there is nothing to
change.** It serves plain HTTP on `$PORT` and reads `X-Forwarded-Proto` to decide
whether to send HSTS.

#### Railway

Railway already provisions and renews certificates for both `*.up.railway.app` and any
custom domain, so **HTTPS needs no configuration at all**. Connect the repository and
Railway builds it with Railpack, which detects Go on its own. There is no build file to
add: Railway injects `PORT`, which the server already honours, and the app binds all
interfaces.

`railway.json` only configures the deploy, not the build, so it applies whichever
builder you use:

- the health check points at `/healthz`, a cheap endpoint that does not render the
  whole page on every poll;
- `SIGTERM` drains in-flight requests before exit, so a redeploy does not cut off a
  battle that is mid-resolution.

Do **not** set `TLS_CERT` or `TLS_KEY` on Railway. TLS is terminated at Railway's edge
and the container must speak plain HTTP; the server reads `X-Forwarded-Proto` to decide
whether to send HSTS.

> A `Dockerfile` in the repository **root** always takes priority on Railway and cannot
> be overridden from `railway.json`. That is why the optional one lives in
> `deploy/Dockerfile`, where it cannot hijack the Railpack build. Move it to the root
> only if you deliberately want container builds.

#### Containers

The optional `deploy/Dockerfile` pins the Go toolchain and produces an ~18 MB
`distroless/static` image running as a non-root user. Build it from the repository
root:

```sh
docker build -f deploy/Dockerfile -t ti-resolver .
docker run -p 8080:8080 ti-resolver
```

#### Serving TLS directly

Only needed when this binary is itself exposed to the internet, for example on a VPS
with no reverse proxy:

```sh
TLS_CERT=/etc/ti/fullchain.pem TLS_KEY=/etc/ti/privkey.pem \
  PORT=443 HTTP_REDIRECT_ADDR=:80 ./ti-resolver
```

There is no built-in ACME client, which keeps the module dependency free. For automatic
certificates, put Caddy in front and keep the app on plain HTTP.

### Security headers

Every response carries a strict `Content-Security-Policy` (`default-src 'none'`, no
`unsafe-inline`, no `unsafe-eval`), plus `X-Content-Type-Options`, `Referrer-Policy`,
and `Cross-Origin-Opener-Policy`. `Strict-Transport-Security` is sent only when the
request actually arrived over TLS, directly or through a proxy, because browsers ignore
it on plain HTTP anyway.

The policy is verified in a real browser, not just asserted. Two things are
load-bearing and should not be changed casually:

- htmx is vendored into `static/vendor/` and served from this origin, and the app's own
  behaviour lives in `static/app.js`, so `script-src` is `'self'` with no CDN and no
  `'unsafe-eval'`. That also means no visitor address is disclosed to a third party and
  the site keeps working when unpkg is unreachable or blocked. Refresh the vendored
  copy with `scripts/update-vendor.sh`.
- `<meta name="htmx-config">` stops htmx injecting its own `<style>` element, which
  `style-src 'self'` would otherwise block, and adds `{"code":"[45]..","swap":true}` so
  rejected battles are actually displayed. htmx refuses to swap 4xx responses by
  default, which would leave the resolve button looking simply broken.

`//go:embed all:static` is likewise load-bearing: without the `all:` prefix, Go silently
omits any asset whose name starts with an underscore or a dot, and the deployed page can
lose behaviour while all tests still pass.

