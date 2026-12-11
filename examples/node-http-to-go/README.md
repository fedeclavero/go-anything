# Verify a Node.js HTTP service port to Go

Run `./examples/node-http-to-go/verify.sh` from the repository root with Go, Node.js with built-in `fetch`, and a POSIX shell. The script builds Go Anything and verifies the migration in a temporary project.

The original and replacement expose an echo route. Each capture starts the appropriate server on a free loopback port and sends a real HTTP request through the same probe. The probe records the status code, `Content-Type`, `Allow`, and exact response bytes (encoded as Base64). It exits with a failure if the server cannot start or the request fails. The manifest requires the probe to exit with status 0 while retaining HTTP errors such as 404 and 405 as observations.

For your own service, adapt the startup and request logic in [probe.mjs](probe.mjs) and change the cases in [migration.json](migration.json) to exercise your real contract. Include the probe, each implementation's source and build inputs, and any fixtures in the relevant `inputs` lists. This example explicitly lists the Go binary because the probe launches it indirectly.
