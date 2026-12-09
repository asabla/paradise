package main

import (
	"errors"
	"flag"
	"github.com/go-logr/logr"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	agents "github.com/asabla/paradise/api/v1alpha1"
	"github.com/asabla/paradise/internal/contract"
	"github.com/asabla/paradise/internal/project"
	"github.com/asabla/paradise/internal/sandbox"
	core "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/validation"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/cache"
	metrics "sigs.k8s.io/controller-runtime/pkg/metrics/server"
)

func run() error {
	p := flag.String("project", "", "project served by this worker")
	policy := flag.String("project-policy", "", "project assignments file")
	issuer := flag.String("issuer", "", "project identity issuer")
	var n sandbox.Native
	flag.StringVar(&n.Binary, "openshell", "", "absolute pinned native CLI path")
	flag.StringVar(&n.Gateway, "gateway", "", "provisioned mutual-TLS profile")
	flag.StringVar(&n.Workspace, "workspace", "", "OpenShell workspace namespace")
	flag.StringVar(&n.Image, "image", "", "operator-approved pinned OCI workload")
	flag.DurationVar(&n.MaxLifetime, "max-lifetime", 0, "maximum workspace lifetime before automatic stop")
	flag.Parse()
	if !filepath.IsAbs(n.Binary) || len(validation.IsDNS1123Label(n.Gateway)) != 0 || len(validation.IsDNS1123Label(n.Workspace)) != 0 || !contract.ValidImage(n.Image) || n.MaxLifetime < time.Second || n.MaxLifetime > 30*24*time.Hour {
		return errors.New("invalid native worker configuration")
	}
	pol, err := project.OpenPolicy(*policy, *issuer)
	if err != nil {
		return err
	}
	ns, err := pol.ProvisioningNamespace(*p)
	if err != nil {
		return err
	}
	cfg, err := ctrl.GetConfig()
	if err != nil {
		return err
	}
	scheme := runtime.NewScheme()
	if err = agents.AddToScheme(scheme); err != nil {
		return err
	}
	if err = core.AddToScheme(scheme); err != nil {
		return err
	}
	manager, err := ctrl.NewManager(cfg, ctrl.Options{Scheme: scheme, Cache: cache.Options{DefaultNamespaces: map[string]cache.Config{ns: {}}}, Metrics: metrics.Options{BindAddress: "0"}, HealthProbeBindAddress: "0", LeaderElection: true, LeaderElectionNamespace: ns, LeaderElectionID: "paradise-sandbox-worker"})
	if err != nil {
		return err
	}
	c := sandbox.Controller{Client: manager.GetClient(), Reader: manager.GetAPIReader(), Native: n, Project: *p, Namespace: ns}
	if err = ctrl.NewControllerManagedBy(manager).For(&agents.AgentWorkspace{}).Complete(c); err != nil {
		return err
	}
	return manager.Start(ctrl.SetupSignalHandler())
}
func main() {
	ctrl.SetLogger(logr.FromSlogHandler(slog.NewJSONHandler(os.Stderr, nil)))
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
