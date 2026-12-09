<h1 align="center">x</h1>

<p align="center">
  <strong>Small Go libraries I reuse across my own services: a chi router factory, a Redis rate limiter, a SQLite opener, an SMTP client and a few more. Published because my other projects import them.</strong>
</p>

<p align="center">
  <a href="https://github.com/meysam81/x/actions/workflows/ci.yml"><img alt="CI" src="https://img.shields.io/github/actions/workflow/status/meysam81/x/ci.yml?branch=main&label=CI&logo=githubactions&logoColor=white&style=flat-square"></a>
  <a href="LICENSE"><img alt="License" src="https://img.shields.io/github/license/meysam81/x?style=flat-square"></a>
  <a href="https://developer.mend.io/github/meysam81/x"><img alt="Renovate" src="https://img.shields.io/badge/renovate-enabled-1f8b4c?logo=renovatebot&logoColor=white&style=flat-square"></a>
</p>

This is not a framework. It is the code I kept copying between services, pulled into one
repository with defaults I like: for example, [vigil](https://github.com/meysam81/vigil) imports
`chimux` and `ratelimit`. You are welcome to use any of it, but the APIs follow what those
services need. The repository makes no stability promise, so read the changelog of a package
before you upgrade it.

## Packages

Each directory is its own Go module, so you depend on one package without pulling in the
dependencies of the others.

| Package                     | What it does                                                                                                                                                                | Docs                                                              |
| --------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------- |
| [`altcha`](altcha/)         | Proof-of-work challenges for [ALTCHA](https://altcha.org) widgets. Each solved challenge is accepted once, through a store you provide. See its [README](altcha/README.md). | [pkg.go.dev](https://pkg.go.dev/github.com/meysam81/x/altcha)     |
| [`chimux`](chimux/)         | A [chi](https://github.com/go-chi/chi) router with recovery, real-IP and path cleaning on, and optional request logging, Prometheus metrics, `/healthz` and `/readyz`.      | [pkg.go.dev](https://pkg.go.dev/github.com/meysam81/x/chimux)     |
| [`config`](config/)         | Loads configuration from JSON or YAML files and environment variables, on top of [koanf](https://github.com/knadh/koanf).                                                   | [pkg.go.dev](https://pkg.go.dev/github.com/meysam81/x/config)     |
| [`cryptox`](cryptox/)       | Symmetric encryption with AES-256-GCM or ChaCha20-Poly1305, or with a key derived from a password by Argon2id or PBKDF2.                                                    | [pkg.go.dev](https://pkg.go.dev/github.com/meysam81/x/cryptox)    |
| [`downloader`](downloader/) | Downloads a file over HTTP in parallel chunks, resumes when the server allows it, retries with backoff and can check a SHA-256.                                             | [pkg.go.dev](https://pkg.go.dev/github.com/meysam81/x/downloader) |
| [`gin`](gin/)               | A `gin.Engine` with safe defaults (release mode, no trusted proxies, recovery) and optional zerolog request logging.                                                        | [pkg.go.dev](https://pkg.go.dev/github.com/meysam81/x/gin)        |
| [`httputils`](httputils/)   | A `net/http` middleware that logs method, path, status, headers (never `Authorization`) and latency.                                                                        | [pkg.go.dev](https://pkg.go.dev/github.com/meysam81/x/httputils)  |
| [`logging`](logging/)       | A [zerolog](https://github.com/rs/zerolog) console logger with options for level, colours and time format.                                                                  | [pkg.go.dev](https://pkg.go.dev/github.com/meysam81/x/logging)    |
| [`ratelimit`](ratelimit/)   | Redis-backed rate limiting: token bucket, leaky bucket, sliding window and fixed window.                                                                                    | [pkg.go.dev](https://pkg.go.dev/github.com/meysam81/x/ratelimit)  |
| [`smtpclient`](smtpclient/) | An SMTP client with TLS and STARTTLS, PLAIN, LOGIN and CRAM-MD5 auth, retries, and multipart mail with attachments.                                                         | [pkg.go.dev](https://pkg.go.dev/github.com/meysam81/x/smtpclient) |
| [`sqlite`](sqlite/)         | Opens a SQLite `*sql.DB`: mattn/go-sqlite3 with CGO, modernc.org/sqlite without, with WAL and a 5 second busy timeout by default.                                           | [pkg.go.dev](https://pkg.go.dev/github.com/meysam81/x/sqlite)     |
| [`tracing`](tracing/)       | OpenTelemetry tracing with an OTLP HTTP exporter, shut down when your context ends, plus chi middleware.                                                                    | [pkg.go.dev](https://pkg.go.dev/github.com/meysam81/x/tracing)    |

## Use one

Import path and module path are the same, so one `go get` per package:

```sh
go get github.com/meysam81/x/chimux
```

```go
package main

import (
	"log"
	"net/http"

	"github.com/meysam81/x/chimux"
)

func main() {
	r := chimux.NewChi(
		chimux.WithLoggingMiddleware(),
		chimux.WithMetrics(),
		chimux.WithHealthz(),
	)
	r.Get("/", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("hello\n"))
	})
	log.Fatal(http.ListenAndServe("127.0.0.1:8080", r))
}
```

That serves `/`, `/healthz` and Prometheus metrics on `/metrics`, and logs each request.

### Versions

Releases are cut per package by release-please and tagged `<package>-v<version>`, for example
`chimux-v1.15.0`; the [releases page](https://github.com/meysam81/x/releases) lists them. Go only
treats `<package>/v<version>` as a version tag for a module in a subdirectory, so it does not see
these: `go get` and `@latest` resolve to the newest commit on `main` as a pseudo-version. To pin
what a release shipped, ask for its tag as a revision, which Go turns into a pseudo-version:

```sh
go get github.com/meysam81/x/chimux@chimux-v1.15.0
```

Releases up to `v1.13.0` were tagged for the repository as a single module, `github.com/meysam81/x`.
That module still resolves, but the repository root no longer has a `go.mod`, so it gets no new
versions: new work is only in the per-package modules above.

## Contributing and security

Bug reports and fixes are welcome: see [CONTRIBUTING.md](CONTRIBUTING.md). Please report
vulnerabilities privately, as [SECURITY.md](SECURITY.md) describes.

## License

[Apache-2.0](LICENSE).

---

If one of these saved you from writing it again, a [star](https://github.com/meysam81/x) helps
other people find it.
