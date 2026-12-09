// Command paradise-release-worker stages a service worker or checks its observed Kubernetes readiness.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"log"
	"os"
	"time"

	agents "github.com/asabla/paradise/api/v1alpha1"
	"github.com/asabla/paradise/internal/releaseworker"
	apps "k8s.io/api/apps/v1"
	core "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/tools/clientcmd"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

func run() error {
	ctxName := flag.String("context", "", "explicit operator kubeconfig context")
	ns := flag.String("namespace", "", "project namespace")
	release := flag.String("release", "", "immutable release name")
	uid := flag.String("release-uid", "", "expected immutable release UID")
	worker := flag.String("worker-uid", "", "expected staged worker UID")
	flag.Parse()
	if *ctxName == "" || *ns == "" || *release == "" || *uid == "" || flag.NArg() != 1 {
		return errors.New("specify context, namespace, release, release UID and stage or ready")
	}
	config, err := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(clientcmd.NewDefaultClientConfigLoadingRules(), &clientcmd.ConfigOverrides{CurrentContext: *ctxName}).ClientConfig()
	if err != nil {
		return err
	}
	scheme := runtime.NewScheme()
	if err := agents.AddToScheme(scheme); err != nil {
		return err
	}
	for _, add := range []func(*runtime.Scheme) error{apps.AddToScheme, core.AddToScheme} {
		if err = add(scheme); err != nil {
			return err
		}
	}
	c, err := client.New(config, client.Options{Scheme: scheme})
	if err != nil {
		return err
	}
	target := releaseworker.Target{Client: c, Namespace: *ns, Release: *release, ReleaseUID: types.UID(*uid)}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	var id releaseworker.Identity
	switch flag.Arg(0) {
	case "stage":
		if *worker != "" {
			return errors.New("stage requires a fresh worker")
		}
		id, err = target.Stage(ctx)
	case "instances":
		id, err = target.Ready(ctx, types.UID(*worker))
		if err != nil {
			return err
		}
		instances, err := target.Instances(ctx, id)
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(instances)
	case "ready":
		id, err = target.Ready(ctx, types.UID(*worker))
	default:
		return errors.New("expected stage, ready or instances")
	}
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(id)
}
func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
