package main

import (
	"encoding/json"
	"log"
	"math/rand"
	"net/http"
	"os"
	"time"
)

type response struct {
	Message string `json:"message"`
	Path    string `json:"path"`
	Served  int64  `json:"served_at_unix_ms"`
}

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "9000"
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		// simulate variable backend latency so caching/rate limiting effects are visible
		time.Sleep(time.Duration(rand.Intn(50)) * time.Millisecond)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(response{
			Message: "hello from backend",
			Path:    r.URL.Path,
			Served:  time.Now().UnixMilli(),
		})
	})

	log.Printf("dummy backend listening on :%s", port)
	if err := http.ListenAndServe(":"+port, mux); err != nil {
		log.Fatal(err)
	}
}
