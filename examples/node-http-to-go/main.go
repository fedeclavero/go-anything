package main

import (
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"time"
)

var allowedMethod = http.MethodPost

func main() {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(listener.Addr().(*net.TCPAddr).Port)

	server := &http.Server{
		Handler:           http.HandlerFunc(echo),
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Fatal(server.Serve(listener))
}

func echo(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.URL.EscapedPath() != "/echo":
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, "not found\n")
	case r.Method != http.MethodPost:
		w.Header().Set("Content-Type", "text/plain")
		w.Header().Set("Allow", allowedMethod)
		w.WriteHeader(http.StatusMethodNotAllowed)
		_, _ = io.WriteString(w, "method not allowed\n")
	default:
		w.Header().Set("Content-Type", "application/octet-stream")
		if _, err := io.Copy(w, r.Body); err != nil {
			panic(http.ErrAbortHandler)
		}
	}
}
