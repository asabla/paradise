package main

import (
	"flag"
	"log"
	"net/http"
	"time"

	"github.com/asabla/paradise/internal/portal"
)

func main() {
	listen := flag.String("listen", "127.0.0.1:3000", "HTTP listen address")
	flag.Parse()
	server := &http.Server{Addr: *listen, Handler: portal.Handler(), ReadHeaderTimeout: 5 * time.Second}
	log.Printf("Paradise portal listening on %s", *listen)
	log.Fatal(server.ListenAndServe())
}
