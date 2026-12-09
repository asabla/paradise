package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"time"

	"github.com/asabla/paradise/internal/identity"
)

func main() {
	issuer := flag.String("issuer", "", "trusted Keycloak realm issuer")
	audience := flag.String("audience", "", "required access-token audience")
	listen := flag.String("listen", "127.0.0.1:3100", "HTTP listen address")
	flag.Parse()
	verifier, err := identity.Discover(context.Background(), *issuer, *audience)
	if err != nil {
		log.Fatal(err)
	}
	server := http.Server{Addr: *listen, Handler: verifier.Handler(), ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(server.ListenAndServe())
}
