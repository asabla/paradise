package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/asabla/paradise/internal/admission"
)

func verify(args []string) error {
	f := flag.NewFlagSet("verify", flag.ContinueOnError)
	policy := f.String("policy", "", "administrator-controlled repository policy JSON file")
	store := f.String("trust-dir", "", "Notation public trust directory")
	proof := f.String("provenance-digest", "", "exact signed attachment digest required by a saved release")
	if err := f.Parse(args); err != nil {
		return err
	}
	if *policy == "" || *store == "" || f.NArg() != 1 {
		return errors.New("usage: paradise-admission verify --policy FILE --trust-dir DIR [--provenance-digest DIGEST] IMAGE")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 22*time.Second)
	defer cancel()
	evidence, err := (admission.Trust{PolicyFile: *policy, TrustDirectory: *store}).Evidence(ctx, f.Arg(0), *proof)
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(evidence)
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "verify" {
		if err := verify(os.Args[2:]); err != nil {
			log.Fatal(err)
		}
		return
	}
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
