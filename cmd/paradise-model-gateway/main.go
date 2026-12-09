package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"time"

	"github.com/asabla/paradise/internal/identity"
	"github.com/asabla/paradise/internal/inference"
	"github.com/asabla/paradise/internal/project"
	core "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

func main() {
	issuer := flag.String("issuer", "", "trusted realm issuer")
	audience := flag.String("audience", "", "required token audience")
	projectName := flag.String("project", "", "authorized project")
	policyFile := flag.String("project-policy", "", "project assignments file")
	model := flag.String("model", "smollm2-local", "approved local model")
	backend := flag.String("backend", "", "local model service origin")
	ns := flag.String("budget-namespace", "", "namespace containing this project's budget")
	kubeconfig := flag.String("kubeconfig", "", "explicit development kubeconfig; defaults to in-cluster credentials")
	listen := flag.String("listen", "127.0.0.1:3101", "HTTP listener")
	reader := flag.String("metrics-subject", "", "OIDC subject permitted to scrape this gateway's aggregate metrics")
	traceDB := flag.String("run-lookup-dsn", "", "private project run lookup login file")
	traceOrigin := flag.String("trace-origin", "", "private HTTPS telemetry ingress")
	traceCA := flag.String("trace-ca", "", "telemetry server CA")
	traceCert := flag.String("reporter-cert", "", "inference reporter certificate")
	traceKey := flag.String("reporter-key", "", "inference reporter key")
	flag.Parse()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	verifier, err := identity.Discover(ctx, *issuer, *audience)
	if err != nil {
		log.Fatal(err)
	}
	policy, err := project.OpenPolicy(*policyFile, *issuer)
	if err != nil {
		log.Fatal(err)
	}
	if _, err = policy.ProvisioningNamespace(*projectName); err != nil {
		log.Fatal(err)
	}
	var cfg *rest.Config
	if *kubeconfig == "" {
		cfg, err = rest.InClusterConfig()
	} else {
		cfg, err = clientcmd.BuildConfigFromFlags("", *kubeconfig)
	}
	if err != nil {
		log.Fatal(err)
	}
	scheme := runtime.NewScheme()
	if err = core.AddToScheme(scheme); err != nil {
		log.Fatal(err)
	}
	c, err := client.New(cfg, client.Options{Scheme: scheme})
	if err != nil {
		log.Fatal(err)
	}
	handler, err := inference.New(*projectName, *model, *backend, policy, inference.Budget{Client: c, Namespace: *ns, Project: *projectName, Model: *model})
	if err != nil {
		log.Fatal(err)
	}
	handler.EnableMetrics(*reader)
	if *traceDB != "" || *traceOrigin != "" || *traceCA != "" || *traceCert != "" || *traceKey != "" {
		if err := handler.EnableRunTraces(*traceDB, *traceOrigin, *traceCA, *traceCert, *traceKey); err != nil {
			log.Fatal(err)
		}
	}
	server := http.Server{Addr: *listen, Handler: verifier.Authenticated(handler), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 100 * time.Second}
	log.Fatal(server.ListenAndServe())
}
