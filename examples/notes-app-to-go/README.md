# Whole-app migration from Node.js to Go

The original serves a notes website, its browser code, and a stateful API. The port embeds the same browser assets in a standalone Go server. The plan verifies the API and UI separately, followed by a request sequence that loads the page, loads its script, saves a note, and reads it back from the same server.

Run the verification with Go, Node.js, and a POSIX shell.

```sh
./examples/notes-app-to-go/verify.sh
```

The script runs six cases and verifies three conditions.

- Unit matches alone leave the integration gate incomplete.
- The complete Go application matches the original, including its HTML, JavaScript, and the result of saving and reading a Unicode note. The built Go server and CLI run the same sequence in a clean directory with no Node.js on PATH and no original source files.
- A Go build that accepts a note but loses it passes the unit cases and fails integration.

The integration scenario exercises the same HTTP endpoints as the browser. Browser rendering, deployment configuration, and any external database or service would require their own tests.
