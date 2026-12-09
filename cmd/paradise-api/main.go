package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"time"

	agents "github.com/asabla/paradise/api/v1alpha1"
	"github.com/asabla/paradise/internal/identity"
	"github.com/asabla/paradise/internal/project"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

func main() {
	issuer := flag.String("issuer", "", "trusted Keycloak realm issuer")
	audience := flag.String("audience", "", "required access-token audience")
	listen := flag.String("listen", "127.0.0.1:3100", "HTTP listen address")
	policyFile := flag.String("project-policy", "", "administrator-controlled project assignments file")
	kubeconfig := flag.String("kubeconfig", "", "explicit kubeconfig for project reads (default: in-cluster credentials)")
	flag.Parse()
	verifier, err := identity.Discover(context.Background(), *issuer, *audience)
	if err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("/v1/identity", verifier.Handler())
	if *policyFile != "" {
		handler, err := projectHandler(*issuer, *policyFile, *kubeconfig)
		if err != nil {
			log.Fatal(err)
		}
		mux.Handle("/v1/projects/", verifier.Authenticated(handler))
	}
	server := http.Server{Addr: *listen, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(server.ListenAndServe())
}

func projectHandler(issuer, path, kubeconfig string) (http.Handler, error) {
	policy, err := project.OpenPolicy(path, issuer)
	if err != nil {
		return nil, fmt.Errorf("load project policy: %w", err)
	}
	var config *rest.Config
	if kubeconfig == "" {
		config, err = rest.InClusterConfig()
	} else {
		config, err = clientcmd.BuildConfigFromFlags("", kubeconfig)
	}
	if err != nil {
		return nil, err
	}
	scheme := runtime.NewScheme()
	if err := agents.AddToScheme(scheme); err != nil {
		return nil, err
	}
	reader, err := client.New(config, client.Options{Scheme: scheme})
	if err != nil {
		return nil, err
	}
	return (project.Agents{Policy: policy, Reader: reader}).Handler(), nil
}
