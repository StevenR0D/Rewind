package main

import (
	"log"
	"net/http"
	"os"
	"path/filepath"

	"github.com/stevenrodriguez/rewind/internal/proxy"
	"github.com/stevenrodriguez/rewind/internal/store"
	_ "modernc.org/sqlite"
)

func main() {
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
	handler, err := proxy.New("http://127.0.0.1:3000", 50*1024, s)
	if err != nil {
		log.Fatalf("invalid target URL: %v", err)
	}

	log.Println("Rewind proxy listening on http://127.0.0.1:8080 -> http://127.0.0.1:3000")
	if err := http.ListenAndServe("127.0.0.1:8080", handler); err != nil {
		log.Fatalf("server error: %v", err)
	}
}
