---
name: anything-go
description: Migrate a bounded command-line behavior to Go using anything-go evidence, comparison, and a reversible rollout. Use for projects adopting the anything-go CLI or MCP server.
---

# anything-go migration

Choose a small, observable behavior seam. Preserve argv, stdin bytes, stdout, stderr, exit status, working directory, and relevant side effects. Identify representative success, failure, Unicode, and boundary cases. Compare behavior before changing the active implementation. A passing gate covers only the recorded cases, not all inputs or side effects.

Use the project’s Go version from `go.mod` or `go.work` and its existing conventions. Consult [JetBrains Modern Go Guidelines at commit 155dc7ca](https://github.com/JetBrains/go-modern-guidelines/tree/155dc7ca10da5e1f6c841503086957b1b37f5815) for version-specific idioms, and verify language or tooling details against the [Go documentation](https://go.dev/doc/). Record toolchain and runtime versions alongside results; evidence does not fingerprint them automatically.

## Workflow

1. Run `anything-go inventory --root PROJECT` for orientation; inspect relevant code and choose a unit. Inventory has built-in exclusions and bounded traversal, not project ignore rules.
2. Create `migration.json` in the root (or select a root-relative manifest with `--manifest`). Version 1 contains `version`, `unit`, and ordered `cases`; each case has an `id`, optional literal `stdin` and `timeout_ms`, and `baseline` and `candidate` objects with `argv`, optional `dir`, and root-relative `inputs`. Commands use direct argv. Use `./candidate` for a local executable. A bare name is resolved on PATH. Fingerprint source, fixtures, and other important files explicitly. The selected side's explicit local executable is fingerprinted automatically.
3. Run `anything-go capture --root PROJECT --manifest migration.json --side baseline`, build the Go candidate, then capture `--side candidate`. Each case executes twice. Run trusted manifests because commands inherit environment and filesystem permissions and may have side effects.
4. Run `anything-go compare --root PROJECT --manifest migration.json`, then `anything-go gate --root PROJECT --manifest migration.json`. Gate exit 0 means measured cases match, 1 means a measured difference, and 2 means an error such as missing or stale evidence. Fix discrepancies and recapture as needed. Treat errors as failed checks.
5. After a passing gate, implement an explicit opt-in at the actual behavior seam, retain the legacy default, and verify activation and rollback. Test the Go artifact in the target environment without legacy runtime or files when independent deployment is a goal. Do not infer production readiness solely from this local comparison.

For an end-to-end synthetic example, run `examples/python-to-go/demo.sh` from the repository. It uses a temporary project and deliberately rejects a divergent build.

## MCP

Start `anything-go mcp --root PROJECT` over stdio. The `inventory`, `compare`, and `gate` tools operate on that configured root. The server exposes `capture` only with `--allow-exec`. Use a trusted manifest and provide `side` as `baseline` or `candidate`. The optional `manifest` argument is root-relative and defaults to `migration.json`. MCP gate returns a comparison with `ready`. A false value is a difference. Tool errors indicate failed validation. See the [MCP tools specification](https://modelcontextprotocol.io/specification/2025-06-18/server/tools).

## Evidence and limits

Evidence validates the exact manifest and declared input hashes, and compares stdout and stderr bytes and exit codes, including stable nonzero exits. It does not establish equivalence of side effects, environment, PATH, runtime provenance, permissions, undeclared files, or child descendants. Captures execute commands twice. Child descendants may survive cancellation. Use an isolated environment for commands with effects.

The manifest is at most 1 MiB and contains 1–64 cases. Default timeout is 5 seconds, with 1–60,000 ms allowed per case. Streams are limited to 64 KiB each per run. Each side can fingerprint up to 256 files, 64 MiB per file and 256 MiB total. Saved evidence is limited to 16 MiB. Inventory examines at most 20,000 entries, descends 32 levels, and reports at most 256 markers. Treat truncation and unobserved behavior as limits on conclusions.
