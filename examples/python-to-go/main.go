package main

import (
	"fmt"
	"io"
	"os"
)

// prefix is changed only when building the deliberately divergent example.
var prefix string

func main() {
	if len(os.Args) > 1 && os.Args[1] == "fail" {
		fmt.Fprintln(os.Stderr, "invalid request")
		os.Exit(3)
	}
	fmt.Fprint(os.Stdout, prefix, "message: ")
	if _, err := io.Copy(os.Stdout, os.Stdin); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
