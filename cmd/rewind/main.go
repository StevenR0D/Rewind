package main

import (
	"log"
	"net/http"

	"github.com/stevenrodriguez/rewind/internal/proxy"
)

func main() {
	handler, err := proxy.New("http://127.0.0.1:3000")
	if err != nil {
		log.Fatalf("invalid target URL: %v", err)
	}

	log.Println("Rewind proxy listening on http://127.0.0.1:8080 -> http://127.0.0.1:3000")
	if err := http.ListenAndServe("127.0.0.1:8080", handler); err != nil {
		log.Fatalf("server error: %v", err)
	}
}
