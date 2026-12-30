package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"time"
)

func getProducts(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"StatusCode": "200 ok",
	})
}

func getSlow(w http.ResponseWriter, r *http.Request) {
	time.Sleep(150 * time.Millisecond)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"message": "slow response",
	})
}

func getError(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusInternalServerError)

	json.NewEncoder(w).Encode(map[string]any{
		"message": "Error",
	})
}

func bug(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)

	if os.Getenv("BUG_MODE") == "1" {
		json.NewEncoder(w).Encode(
			map[string]any{
				"id":       1,
				"name":     "Go Programming Book",
				"price":    2400,
				"discount": nil})
	} else {
		json.NewEncoder(w).Encode(
			map[string]any{
				"id":          1,
				"name":        "Go Programming Book",
				"price_cents": 2400})
	}
}

func main() {

	http.HandleFunc("/api/products", getProducts)
	http.HandleFunc("/api/slow", getSlow)
	http.HandleFunc("/api/error", getError)
	http.HandleFunc("/api/bug", bug)

	log.Println("Fixture API listening on 127.0.0.1:3000")
	log.Fatal(http.ListenAndServe("127.0.0.1:3000", nil))

}
