package main

import (
	"bufio"
	"flag"
	"fmt"
	"log"
	"net/http"
	"net/netip"
	"os"
	"strings"
	"time"

	"github.com/tiltozavr2545/Eclipse/signaling"
)

func main() {
	listen := flag.String("listen", "127.0.0.1:8080", "local or private IPv4 address and TCP port")
	prompt := flag.Bool("prompt", false, "read the local IPv4 address from standard input")
	flag.Parse()
	if *prompt {
		fmt.Fprint(os.Stderr, "IPv4 этого ПК в тестовой сети: ")
		input := bufio.NewScanner(os.Stdin)
		if !input.Scan() {
			log.Fatal("missing local IPv4")
		}
		*listen = strings.TrimSpace(input.Text()) + ":8080"
	}
	bind, err := netip.ParseAddrPort(*listen)
	if err != nil || bind.Port() == 0 || !bind.Addr().Is4() ||
		(!bind.Addr().IsLoopback() && !bind.Addr().IsPrivate()) {
		log.Fatal("listen address must be loopback or private IPv4 with a nonzero port")
	}

	store, err := signaling.NewStore(15*time.Minute, nil)
	if err != nil {
		log.Fatal(err)
	}
	server := &http.Server{
		Addr:              bind.String(),
		Handler:           signaling.NewHandler(store),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       30 * time.Second,
	}
	log.Printf("Eclipse signaling prototype listening on %s", server.Addr)
	log.Fatal(server.ListenAndServe())
}
