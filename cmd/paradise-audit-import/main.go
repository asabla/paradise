// Command paradise-audit-import consumes an administrator-owned Kubernetes audit log.
package main

import (
	"context"
	"flag"
	"github.com/asabla/paradise/internal/audit"
	"log"
	"os"
	"os/signal"
	"syscall"
)

func main() {
	source := flag.String("source", "", "operator-owned namespace and source configuration")
	dsn := flag.String("audit-dsn-file", "", "append-only audit database configuration")
	flag.Parse()
	if flag.NArg() != 1 {
		log.Fatal("supply one API server audit log file")
	}
	f, err := os.Open(*source)
	if err != nil {
		log.Fatal(err)
	}
	cfg, err := audit.ParseSource(f)
	f.Close()
	if err != nil {
		log.Fatal(err)
	}
	events, err := os.Open(flag.Arg(0))
	if err != nil {
		log.Fatal(err)
	}
	defer events.Close()
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	store, err := audit.Open(ctx, *dsn)
	if err != nil {
		log.Fatal(err)
	}
	defer store.Close()
	if err = store.ImportKubernetes(ctx, cfg, events); err != nil {
		log.Fatal(err)
	}
}
