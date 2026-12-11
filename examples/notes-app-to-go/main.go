// Notes is a standalone Go port of the example website and API.
package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

//go:embed page.html
var page []byte

//go:embed app.js
var script []byte

// The verification script changes this value to simulate losing a saved note.
var persistence = "keep"

type notesApp struct {
	mu    sync.Mutex
	notes []string
}

func main() {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(listener.Addr().(*net.TCPAddr).Port)
	app := &notesApp{notes: make([]string, 0)}
	server := &http.Server{Handler: http.HandlerFunc(app.serve), ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(server.Serve(listener))
}

// Match the original's methods and raw paths, including its 404 behavior.
func (a *notesApp) serve(w http.ResponseWriter, r *http.Request) {
	path, _, _ := strings.Cut(r.RequestURI, "?")
	switch {
	case r.Method == http.MethodGet && path == "/":
		respond(w, http.StatusOK, "text/html; charset=utf-8", page)
	case r.Method == http.MethodGet && path == "/app.js":
		respond(w, http.StatusOK, "text/javascript; charset=utf-8", script)
	case r.Method == http.MethodGet && path == "/api/notes":
		a.list(w)
	case r.Method == http.MethodPost && path == "/api/notes":
		a.create(w, r)
	default:
		respond(w, http.StatusNotFound, "text/plain; charset=utf-8", []byte("not found\n"))
	}
}

func (a *notesApp) list(w http.ResponseWriter) {
	a.mu.Lock()
	notes := slices.Clone(a.notes)
	a.mu.Unlock()
	sendJSON(w, http.StatusOK, notes)
}

func (a *notesApp) create(w http.ResponseWriter, r *http.Request) {
	const maxNote = 160
	note, err := io.ReadAll(io.LimitReader(r.Body, maxNote+1))
	if err != nil || len(note) == 0 || len(note) > maxNote || !utf8.Valid(note) {
		sendJSON(w, http.StatusBadRequest, map[string]string{"error": "Expected a UTF-8 note of 1 to 160 bytes."})
		return
	}
	if persistence == "keep" {
		a.mu.Lock()
		a.notes = append(a.notes, string(note))
		a.mu.Unlock()
	}
	sendJSON(w, http.StatusCreated, map[string]string{"note": string(note)})
}

func sendJSON(w http.ResponseWriter, code int, value any) {
	var body bytes.Buffer
	encoder := json.NewEncoder(&body)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		http.Error(w, "could not encode result", http.StatusInternalServerError)
		return
	}
	respond(w, code, "application/json", body.Bytes())
}

func respond(w http.ResponseWriter, code int, contentType string, body []byte) {
	w.Header().Set("Content-Type", contentType)
	w.WriteHeader(code)
	_, _ = w.Write(body)
}
