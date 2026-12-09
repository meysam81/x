# Contributing

Thanks for looking. This is a personal repository with one maintainer, so a little coordination
saves both of us time.

- **Bugs:** open an issue with what you did, what you expected and what happened. A fix is welcome
  as a pull request.
- **Features:** open an issue first. These libraries follow what my own services need, so not every
  idea fits, and it is better to find out before you write the code.
- **Security:** never in a public issue. See [SECURITY.md](SECURITY.md).

## Layout

Every top-level directory is a separate Go module with its own `go.mod`, `go.sum` and
`CHANGELOG.md`. There is no `go.work` and no root `go.mod`, so run Go commands inside the package
directory:

```sh
cd ratelimit
go build ./...
go test ./...
```

`compose.yml` starts a Redis on `localhost:6379`, which the `ratelimit` tests connect to.

CI discovers every `go.mod` one level down and, for each, runs golangci-lint, `go build ./...` and
`go test ./...`. Keep `go.mod` files tidy: `just go-mod-tidy` runs `go mod tidy` in each module.
The `flake.nix` dev shell provides Node.js and gcc.

## Pull requests

- Keep a pull request to one change, with tests for what it changes.
- Run `pre-commit run --all-files` before you push: it is the hook set CI runs.
- Write commit messages as [Conventional Commits](https://www.conventionalcommits.org)
  (`fix: ...`, `feat: ...`). release-please reads them to choose each package's next version and to
  write its `CHANGELOG.md`; do not edit versions or changelogs by hand.

## License

By contributing you agree that your contribution is licensed under the
[Apache License 2.0](LICENSE), the license of this project.
