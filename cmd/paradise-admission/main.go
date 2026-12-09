package main

import (
	"crypto/tls"
	"flag"
	"log"
	"net/http"
	"time"

	"github.com/asabla/paradise/internal/admission"
)

func main() {
	listen := flag.String("listen", ":8443", "HTTPS listen address")
	policy := flag.String("policy", "", "administrator-controlled repository policy JSON file")
	store := flag.String("trust-dir", "", "Notation directory containing truststore/x509/ca")
	cert := flag.String("tls-cert", "", "webhook server certificate file")
	key := flag.String("tls-key", "", "webhook TLS private key file")
	flag.Parse()
	if *policy == "" || *store == "" || *cert == "" || *key == "" {
		log.Fatal("policy, trust-dir, tls-cert and tls-key are required")
	}
	server := http.Server{Addr: *listen, Handler: admission.Handler(admission.Trust{PolicyFile: *policy, TrustDirectory: *store}),
		TLSConfig: &tls.Config{MinVersion: tls.VersionTLS12}, ReadTimeout: 8 * time.Second, ReadHeaderTimeout: 4 * time.Second, WriteTimeout: 27 * time.Second, IdleTimeout: 30 * time.Second}
	log.Fatal(server.ListenAndServeTLS(*cert, *key))
}
