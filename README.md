# Anything Go

Anything Go is a CLI and Model Context Protocol (MCP) server for migrating command-line behavior to Go one command at a time. It runs the original and the Go replacement against the same cases, then checks stdout and stderr byte for byte and compares exit status. A developer or coding agent writes the Go replacement.

## Install

Use Go 1.26 or later. Ensure your Go binary directory (`GOBIN`, or `GOPATH/bin` when unset) is on `PATH`. [Go installation guide](https://go.dev/doc/install)

```sh
go install github.com/fedeclavero/anything-go/cmd/anything-go@v0.1.0
anything-go --version
```

## Try the Python-to-Go demo

The demo needs Go, Python 3, and standard POSIX shell tools. It exercises a Unicode input, a stable nonzero exit, and a Go opt-in that runs without Python. It also verifies rollback to Python and rejects an intentionally divergent Go build.

```sh
git clone https://github.com/fedeclavero/anything-go.git
cd anything-go
./examples/python-to-go/demo.sh
```

The script builds Anything Go and runs the example in a temporary directory. To use an installed binary, run `./examples/python-to-go/demo.sh "$(command -v anything-go)"`.

## Record and check a migration

1. Run `inventory` to identify languages and project markers. Pick one command or subcommand to port.
2. Write `migration.json` in the project root. A version 1 manifest names a `unit` and lists ordered `cases`. Each case has an `id`, optional `stdin` and `timeout_ms`, and a `baseline` and `candidate`. Each side specifies `argv`, optional working directory `dir`, and root-relative files to fingerprint in `inputs`. Commands run via direct argv. For a local binary, use an explicit path such as `./candidate`. [Example manifest](examples/python-to-go/migration.json)
3. Capture the original, write and build the Go replacement at the path specified in the manifest, then capture the candidate and run the checks.
4. After a passing gate, enable the Go replacement with an explicit opt-in and verify rollback to the original.

```sh
cd /path/to/project
anything-go inventory --root .
anything-go capture --root . --side baseline
# Write and build the Go replacement.
anything-go capture --root . --side candidate
anything-go compare --root .
anything-go gate --root .
```

Add `--manifest path/to/migration.json` to `capture`, `compare`, or `gate` to use a different root-relative file. Capture stores evidence in `.anything-go/<unit>/baseline.json` and `.anything-go/<unit>/candidate.json`. Comparison validates the manifest and input fingerprints before reporting case differences. Run `anything-go help <command>` for options.

| Gate exit code | Meaning |
| --- | --- |
| `0` | Valid captures match for every case. |
| `1` | At least one case differs in stdout, stderr, or exit status. |
| `2` | The check failed, for example because evidence is missing or stale. |

**What does a passing gate cover?** It covers the captured stdout and stderr bytes and exit status for the cases in the manifest. Check filesystem, network, and other side effects separately. Each capture runs each selected command twice with the inherited environment and process permissions. Use trusted commands and manifests.

## Connect an MCP client

For a local stdio MCP client, set the command to `anything-go` and the arguments to `["mcp", "--root", "/absolute/path/to/project"]`. The Codex CLI can register the server directly.

```sh
codex mcp add anything-go -- anything-go mcp --root /absolute/path/to/project
```

The server serves one project root and is read-only by default, exposing `inventory`, `compare`, and `gate`. Add `--allow-exec` to the server arguments to enable `capture`, which runs the manifest commands and writes evidence. MCP `gate` returns `ready: false` for a measured difference and reports validation failures as tool errors.

The repository includes an agent skill with the migration workflow and capture limits. [Anything Go skill](skills/anything-go/SKILL.md)

## Inicio rápido en español

Anything Go ayuda a migrar un comando a Go por etapas. Ejecuta el original y su reemplazo con los mismos casos y compara la salida estándar, la salida de error y el código de salida.

Instalá el CLI con [la instrucción de instalación](#install) y probá la [demo de Python a Go](#try-the-python-to-go-demo). Para tu proyecto, definí los casos en `migration.json`, capturá cada implementación y ejecutá `anything-go gate`.

## License and acknowledgments

The original Anything Go code is available under the [MIT License](LICENSE).

- The incremental migration workflow drew inspiration from Rust Anything, released under MIT. [Rust Anything](https://github.com/erkamyaman/rust-anything) · [Upstream license](https://github.com/erkamyaman/rust-anything/blob/main/LICENSE)
- The agent skill references JetBrains’ Modern Go Guidelines, released under Apache-2.0. [Modern Go Guidelines](https://github.com/JetBrains/go-modern-guidelines/tree/155dc7ca10da5e1f6c841503086957b1b37f5815) · [Upstream license](https://raw.githubusercontent.com/JetBrains/go-modern-guidelines/155dc7ca10da5e1f6c841503086957b1b37f5815/LICENSE)
- Go’s official documentation is the reference for language and toolchain behavior. The MCP server uses the official Go SDK. [Go documentation](https://go.dev/doc/) · [Model Context Protocol Go SDK](https://github.com/modelcontextprotocol/go-sdk)
