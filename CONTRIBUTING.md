# Contributing

The GitHub repository is a read-only mirror of `main`, and only maintainers can open pull requests. Report a bug or propose a change in an issue.

Thank you for your help. Bug reports with a small page that shows the problem are the most useful. For a difference from shadcn, give the component, the browser, and the shadcn page that shows the correct behavior.

## Scope until 1.0

Before 1.0 the kit takes no new styles and no new components. Changes fix bugs, close shadcn differences, make files smaller, improve the docs, or make the markup stable. Open an issue first for a change that breaks existing markup (a slot, attribute, value, event, or export), with the reason and the upgrade steps.

## Setup

- [Go](https://go.dev) (the version in `go.mod`). The server and the generator use only the Go standard library and esbuild (Go API). No Node.js, npm, or pnpm is necessary.
- [uv](https://docs.astral.sh/uv/) for the browser tests (Playwright):

  ```sh
  uv run --no-project --with playwright playwright install chromium firefox webkit
  ```

- The Tailwind CSS CLI for the generator. Only the Nova style `kit/clanker-ui.css` is in git: `go run ./tools/gen build` (network) writes the other styles and `kit/dist/`, and the server and `go test` need them. Use the exact version of `tailwindVersion` in `tools/gen/main.go`: download `tailwindcss-<os>-<arch>` of that version from the [Tailwind CSS releases](https://github.com/tailwindlabs/tailwindcss/releases), and pass `-tailwind PATH` to the generator or put it on `PATH` as `tailwindcss`. Homebrew gives only the newest version.

## Run and test

```sh
go run ./tools/gen build
ADDR=127.0.0.1:8110 go run ./server
go vet ./... && go test ./...
uv run --no-project --with playwright python -I test/run.py --base-url http://127.0.0.1:8110 --only g1 -k select --themes light --jobs 3 --out out/run
uv run --no-project --with playwright python -I tools/behavior gate --quick --base-url http://127.0.0.1:8110 --out out/gate
```

- The dev server serves the demo at `/demo` and the docs at `/docs`. It reads the files from disk in the current directory (`-dir` or `DIR` sets another one), so a change shows without a restart. It also serves the behavior fixtures.
- Without filters, `test/run.py` runs every check in Chromium, Firefox, and WebKit, in light and dark, at 1280 and 390 px. That takes about 5 hours (about half with `--jobs 3`). Use `--only <module>`, `-k <regex>`, `--engines`, `--themes`, and `--widths` for a smaller run, for example `--engines chromium --themes light --widths 1280 --only foundation,docs`. `--list` prints the names of the checks. `--jobs 3` runs the 3 engines in parallel.
- On Linux, run `--engines chromium,firefox`. CI runs WebKit on macOS, and the behavior references are recorded on macOS.
- For a fix in one component, run the tests of that component in all 3 engines. For a change in shared code, also run `foundation` and the group of the component.

## Rules

- Never edit `kit/clanker-ui.css` or `kit/dist/` by hand. The component CSS comes from `tools/gen` and the kit layer `tools/gen/kit.css`. After each change of a kit file, run `go run ./tools/gen dist`; `go test` fails when `kit/dist/` is old.
- No comments in code, except the first-line license comment of each kit file.
- The security rules in [README.md](README.md#security-rules) apply to all kit, demo, and docs code: no `innerHTML`, no `eval`, no inline scripts or styles. `go test` checks them.
- Each fix has a check that fails when only that fix is removed.
- A difference from shadcn needs a reason. Match the live behavior of <https://ui.shadcn.com>, or add a narrow `allowed` entry with a short, true reason to the behavior scenario.
- Commits use [Conventional Commits](https://www.conventionalcommits.org) (`fix(select): ...`) and must be signed (`git commit -S`; GitHub must show "Verified").
- A change lands on `main` only when the generator, `go vet`, `go test`, and the secret scan pass; GitHub runs the full browser matrix on `main` every night.

The full reference for the generator, the parity tool, the behavior gate, the test runner, and the docs server is in [DEVELOPMENT.md](DEVELOPMENT.md).

## License

By contributing, you agree that your contribution is distributed under the MIT License of this project (see [LICENSE](LICENSE)).
