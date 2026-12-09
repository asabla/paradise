package main

import (
	"errors"
	"flag"
	"fmt"
	"log"
	"log/slog"
	"os"

	agents "github.com/asabla/paradise/api/v1alpha1"
	"github.com/asabla/paradise/internal/controller"
	"github.com/go-logr/logr"
	apps "k8s.io/api/apps/v1"
	core "k8s.io/api/core/v1"
	networking "k8s.io/api/networking/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/validation"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/cache"
	metrics "sigs.k8s.io/controller-runtime/pkg/metrics/server"
)

func run(namespace string, retirement, credentialGrants bool) error {
	if namespace == "" || len(validation.IsDNS1123Label(namespace)) != 0 {
		return errors.New("a valid --namespace is required")
	}
	scheme := runtime.NewScheme()
	for _, register := range []func(*runtime.Scheme) error{agents.AddToScheme, core.AddToScheme, apps.AddToScheme, networking.AddToScheme} {
		if err := register(scheme); err != nil {
			return err
		}
	}
	config, err := ctrl.GetConfig()
	if err != nil {
		return err
	}
	manager, err := ctrl.NewManager(config, ctrl.Options{
		Scheme:                 scheme,
		Cache:                  cache.Options{DefaultNamespaces: map[string]cache.Config{namespace: {}}},
		Metrics:                metrics.Options{BindAddress: "0"},
		HealthProbeBindAddress: "0",
	})
	if err != nil {
		return fmt.Errorf("create manager: %w", err)
	}
	if err := controller.Register(manager, namespace, credentialGrants); err != nil {
		return err
	}
	if retirement {
		if err := controller.RegisterRetirement(manager, namespace); err != nil {
			return err
		}
	}
	return manager.Start(ctrl.SetupSignalHandler())
}

func main() {
	namespace := flag.String("namespace", "", "the single namespace to reconcile")
	retirement := flag.Bool("enable-retirement", false, "process operator-authorized AgentRetirement requests in the watched namespace")
	credentialGrants := flag.Bool("enable-credential-grants", false, "deliver credentials from administrator-owned workload grant policies")
	flag.Parse()
	ctrl.SetLogger(logr.FromSlogHandler(slog.NewJSONHandler(os.Stderr, nil)))
	if err := run(*namespace, *retirement, *credentialGrants); err != nil {
		log.Fatal(err)
	}
}
