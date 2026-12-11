# Go Anything

![Go Anything. Migrate code to Go with a coding agent and verify the result.](docs/assets/cover.webp)

Go Anything, formerly Anything Go, is an open-source CLI, MCP server, and coding agent skill for migrating code to Go. Port a function, library, command, or service from any source language with behavior you can exercise. Your agent writes the port and Go Anything compares the original and the Go replacement on the same cases.

[Project site](https://fedeclavero.github.io/go-anything/) · [Migration workflow](https://fedeclavero.github.io/go-anything/workflow/) · [Reproducible tests](https://fedeclavero.github.io/go-anything/verification/) · [Español](https://fedeclavero.github.io/go-anything/es/)

## Use with an agent

Install a Go toolchain that meets the minimum in [go.mod](go.mod), then install the CLI. Put your Go binary directory (`GOBIN` or, when unset, `GOPATH/bin`) on `PATH`. [Go installation guide](https://go.dev/doc/install)

```sh
go install github.com/fedeclavero/go-anything/cmd/go-anything@v0.2.0
go-anything --version
```

Open your codebase with a coding agent that can read and edit files and run commands. Give it a request like this, or share the [migration skill](skills/go-anything/SKILL.md) directly.

> Read `go-anything skill` and follow it to migrate the requested part of this project to Go. Capture the original behavior before writing the port. Run the Go tests and the Go Anything gate, then report which cases you verified.

**Before porting, check the documentation for your target version.** Go and its libraries evolve. We recommend [installing Context7 MCP](https://context7.com/docs/installation) in your agent to retrieve current, version-specific documentation and examples. Context7 is optional. If it's unavailable, continue with the [official Go documentation](https://go.dev/doc/). For idioms and review guidance, see the Go project's [Code Review Comments](https://go.dev/wiki/CodeReviewComments).

## Verify a migration

1. Run `inventory` and pick an observable unit. For a CLI, use its commands directly. For functions, libraries, services, and jobs, build small test drivers that exercise the same contract and emit stable results. For HTTP, that could include status, selected headers, and response bytes.
2. Write a version 1 `migration.json` in the project root with a `unit` and ordered `cases`. Each case has an `id`, optional UTF-8 `stdin`, `timeout_ms`, and `expected_exit_code`, and a `baseline` and `candidate`. Each side has a direct `argv` array, an optional working directory `dir` relative to the root, and root-relative `inputs` to fingerprint. Use paths such as `./candidate` for local executables. Bare names are resolved on `PATH`. [CLI manifest](examples/python-to-go/migration.json) · [HTTP manifest](examples/node-http-to-go/migration.json)
3. Capture the original, write and build the Go replacement, then capture the candidate and run the checks. Set `expected_exit_code` to 0 for test drivers that use nonzero exit codes to signal test setup or transport errors. Drivers can report application-level failures in their output.
4. Test deployment and any side effects you depend on. For a phased rollout, verify that switching to Go and switching back both work. For a standalone migration, test the packaged Go app in the target environment without the original runtime.

```sh
go-anything inventory --root .
go-anything capture --root . --side baseline
# Write, test, and build the Go replacement.
go-anything capture --root . --side candidate
go-anything compare --root .
go-anything gate --root .
```

Pass `--manifest path/to/migration.json` to `capture`, `compare`, or `gate` to select another manifest under the project root. Evidence is stored in `.anything-go/<unit>/` so existing captures can still be used after upgrading from Anything Go v0.1.0. Each capture executes the selected commands twice with the caller's permissions and environment. Use trusted manifests.

| Gate exit code | Meaning |
| --- | --- |
| `0` | Every recorded case matches in stdout, stderr, and exit status. |
| `1` | At least one recorded case differs. |
| `2` | Validation failed, for example because evidence is missing or stale. |

A passing gate covers the cases and observations you recorded. Include contract-relevant side effects in the drivers or verify them in separate tests.

## Run the checked examples

Clone [the repository](https://github.com/fedeclavero/go-anything) and run these scripts from its root. Both examples use temporary directories and fail if the gate accepts an intentionally divergent build.

| Example | Run | Checks |
| --- | --- | --- |
| [Python CLI to Go](examples/python-to-go) | `./examples/python-to-go/demo.sh` | Stdout, stderr, stable nonzero exit, opt-in, rollback, and standalone Go binary. Requires Go, Python 3, and POSIX shell tools. |
| [Node.js HTTP service to Go](examples/node-http-to-go) | `./examples/node-http-to-go/verify.sh` | Requests over loopback, status, headers, binary response bytes, and probe failure handling. Requires Go, Node.js with built-in `fetch`, and POSIX shell tools. |

## Connect an MCP client

For a local stdio client, use `go-anything` as the command and `["mcp", "--root", "/absolute/path/to/project"]` as its arguments. For Codex CLI:

```sh
codex mcp add go-anything -- go-anything mcp --root /absolute/path/to/project
```

The server serves the guide at `go-anything://workflow/skill` and offers read-only `inventory`, `compare`, and `gate` tools. Add `--allow-exec` to enable `capture`. MCP gate returns `ready: false` for a measured difference and a tool error for failed validation.

## Inicio rápido en español

Instalá la CLI con el comando de arriba y abrí tu proyecto con tu agente de código. Podés pedirle:

> Leé la guía con `go-anything skill`. Usá Go Anything para migrar **[parte del proyecto]** a Go. Capturá el comportamiento original, implementá el reemplazo, corré las pruebas y verificá la comparación con `go-anything gate`.

Go y sus bibliotecas cambian. Te recomendamos [instalar Context7 MCP](https://context7.com/docs/installation) para que tu agente consulte documentación y ejemplos de la versión que usás. Si no podés o preferís omitirlo, seguí con la [documentación oficial de Go](https://go.dev/doc/).

## License and acknowledgments

Go Anything is available under the [MIT License](LICENSE). The incremental migration workflow was inspired by [Rust Anything](https://github.com/erkamyaman/rust-anything). The MCP server uses the [official Go SDK](https://github.com/modelcontextprotocol/go-sdk).

The workshop graphics adapt the Go Gopher designed by Renee French. [Artwork credits and prompts](docs/assets/ARTWORK.md).
