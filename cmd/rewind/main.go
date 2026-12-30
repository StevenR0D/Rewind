package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"github.com/stevenrodriguez/rewind/internal/cli"
	"github.com/stevenrodriguez/rewind/internal/proxy"
	"github.com/stevenrodriguez/rewind/internal/store"
	_ "modernc.org/sqlite"
)

func main() {
	// "pin" and "test" run once and exit, so they are handled before the server.
	if len(os.Args) >= 2 {
		switch os.Args[1] {
		case "pin":
			os.Exit(cli.Pin(os.Args[2:]))
		case "test":
			os.Exit(cli.Test(os.Args[2:]))
		}
	}

	// os.Args[0] is the program name, so the command is os.Args[1].
	// Check the length first: reading os.Args[1] when it doesn't exist panics.
	if len(os.Args) < 2 || os.Args[1] != "start" {
		fmt.Fprintln(os.Stderr, "usage: rewind start [--target URL] [--max-bytes N]")
		fmt.Fprintln(os.Stderr, "       rewind pin --suite NAME CAPTURE_ID")
		fmt.Fprintln(os.Stderr, "       rewind test --suite NAME [--target URL] [--concurrency N]")
		fmt.Fprintln(os.Stderr, "example: rewind start --target http://127.0.0.1:3000 --max-bytes 51200")
		os.Exit(2)
	}

	fs := flag.NewFlagSet("start", flag.ExitOnError)
	target := fs.String("target", "http://127.0.0.1:3000",
		"backend URL to forward requests to")
	maxBytes := fs.Int("max-bytes", 32*1024,
		"maximum number of bytes to capture from request and response bodies")

	// Skip the program name and "start"; everything after that is flags.
	fs.Parse(os.Args[2:])

	homeDir, err := os.UserHomeDir()
	if err != nil {
		log.Fatal(err)
	}
	dbPath := filepath.Join(homeDir, ".rewind", "rewind.db")
	s, err := store.Open(dbPath)
	if err != nil {
		log.Fatal(err)
	}
	defer s.Close()

	handler, err := proxy.New(*target, *maxBytes, s)
	if err != nil {
		log.Fatalf("invalid target URL: %v", err)
	}

	log.Println("Rewind proxy listening on http://127.0.0.1:8080 -> " + *target)
	if err := http.ListenAndServe("127.0.0.1:8080", handler); err != nil {
		log.Fatalf("server error: %v", err)
	}
}
