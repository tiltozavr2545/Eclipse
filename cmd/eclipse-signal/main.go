package main

import (
	"log"
	"net/http"
	"time"

	"github.com/tiltozavr2545/Eclipse/signaling"
)

func main() {
	store, err := signaling.NewStore(15*time.Minute, nil)
	if err != nil {
		log.Fatal(err)
	}
	server := &http.Server{
		Addr:              "127.0.0.1:8080",
		Handler:           signaling.NewHandler(store),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       30 * time.Second,
	}
	log.Printf("Eclipse signaling prototype listening on %s", server.Addr)
	log.Fatal(server.ListenAndServe())
}
