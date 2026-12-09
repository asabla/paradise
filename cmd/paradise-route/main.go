// Command paradise-route performs trusted project release and session routing operations.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"log"
	"os"
	"time"

	runtimev1 "github.com/asabla/paradise/api/runtime/v1"
	agents "github.com/asabla/paradise/api/v1alpha1"
	"github.com/asabla/paradise/internal/admission"
	"github.com/asabla/paradise/internal/project"
	"github.com/asabla/paradise/internal/releaseworker"
	"github.com/asabla/paradise/internal/routing"
	"github.com/google/uuid"
	apps "k8s.io/api/apps/v1"
	core "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/tools/clientcmd"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

type options struct {
	context, project, policy, issuer, database, trust, roots, agent, release, worker, session string
	revision                                                                                  int64
}

func validUID(s string) bool {
	u, err := uuid.Parse(s)
	return err == nil && u != uuid.Nil && u.String() == s
}

func findRelease(ctx context.Context, c client.Client, ns, agent, release string) (releaseworker.Target, error) {
	page := client.ListOptions{Namespace: ns, Limit: 100}
	for {
		var records agents.AgentReleaseList
		if err := c.List(ctx, &records, &page); err != nil {
			return releaseworker.Target{}, err
		}
		for _, r := range records.Items {
			if string(r.UID) == release && string(r.Spec.AgentUID) == agent {
				return releaseworker.Target{Client: c, Namespace: ns, Release: r.Name, ReleaseUID: r.UID}, nil
			}
		}
		if records.Continue == "" {
			return releaseworker.Target{}, errors.New("source release unavailable")
		}
		page.Continue = records.Continue
	}
}

func (o options) execute(ctx context.Context, op string) (any, error) {
	if o.context == "" || o.project == "" || o.issuer == "" || !validUID(o.agent) {
		return nil, errors.New("supply a kube context, project, issuer and source Agent UID")
	}
	switch op {
	case "register", "promote", "retire":
		if !validUID(o.release) || !validUID(o.worker) {
			return nil, errors.New("release and worker UIDs required")
		}
		if op == "promote" && o.revision < 0 {
			return nil, errors.New("observed routing revision required")
		}
	case "resolve", "finish":
		if !validUID(o.session) || (op == "finish" && !validUID(o.release)) {
			return nil, errors.New("session and matching release identities required")
		}
	default:
		return nil, errors.New("expected register, promote, resolve, finish or retire")
	}
	p, err := project.OpenPolicy(o.policy, o.issuer)
	if err != nil {
		return nil, err
	}
	ns, err := p.ProvisioningNamespace(o.project)
	if err != nil {
		return nil, err
	}
	db, err := routing.Open(ctx, o.database, o.project)
	if err != nil {
		return nil, err
	}
	defer db.Close(ctx)
	if op == "finish" {
		return map[string]string{"session": o.session}, db.Finish(ctx, o.agent, o.session, o.release)
	}
	if op == "resolve" {
		o.release, o.worker, err = db.Bind(ctx, o.agent, o.session)
		if err != nil {
			return nil, err
		}
	}
	cfg, err := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(clientcmd.NewDefaultClientConfigLoadingRules(), &clientcmd.ConfigOverrides{CurrentContext: o.context}).ClientConfig()
	if err != nil {
		return nil, err
	}
	scheme := runtime.NewScheme()
	for _, add := range []func(*runtime.Scheme) error{agents.AddToScheme, core.AddToScheme, apps.AddToScheme} {
		if err = add(scheme); err != nil {
			return nil, err
		}
	}
	c, err := client.New(cfg, client.Options{Scheme: scheme})
	if err != nil {
		return nil, err
	}
	target, err := findRelease(ctx, c, ns, o.agent, o.release)
	if err != nil {
		return nil, err
	}
	if op == "retire" {
		if err = db.Retire(ctx, o.agent, o.release, o.worker); err != nil {
			return nil, err
		}
		return map[string]string{"retiredReleaseUID": o.release}, target.Remove(ctx, types.UID(o.worker))
	}
	w, err := target.Ready(ctx, types.UID(o.worker))
	if err != nil {
		return nil, err
	}
	if w.ProtocolVersion != runtimev1.ProtocolVersion {
		return nil, errors.New("unsupported release protocol")
	}
	trust := admission.Trust{PolicyFile: o.trust, TrustDirectory: o.roots}
	if _, err = trust.Evidence(ctx, w.Image, w.ProvenanceDigest); err != nil {
		return nil, err
	}
	if op == "register" {
		return w, db.Stage(ctx, o.agent, o.release, o.worker)
	}
	if op == "promote" {
		next, err := db.Promote(ctx, o.agent, o.release, o.worker, o.revision)
		return map[string]any{"releaseUID": o.release, "revision": next}, err
	}
	instances, err := target.Instances(ctx, w)
	if err != nil {
		return nil, err
	}
	first := instances[0]
	pod, container, err := db.Pin(ctx, o.agent, o.session, o.release, string(first.PodUID), first.ContainerID)
	if err != nil {
		return nil, err
	}
	for _, i := range instances {
		if string(i.PodUID) == pod && i.ContainerID == container {
			return struct {
				Worker    releaseworker.Identity `json:"worker"`
				Instance  releaseworker.Instance `json:"instance"`
				Namespace string                 `json:"namespace"`
				Session   string                 `json:"session"`
			}{w, i, ns, o.session}, nil
		}
	}
	return nil, errors.New("bound runtime instance is unavailable; session requires recovery on its original release")
}
func main() {
	var o options
	flag.StringVar(&o.context, "context", "", "trusted kubeconfig context")
	flag.StringVar(&o.project, "project", "", "configured project")
	flag.StringVar(&o.policy, "project-policy", "", "project assignments file")
	flag.StringVar(&o.issuer, "issuer", "", "project policy issuer")
	flag.StringVar(&o.database, "database", "", "project-scoped database connection file")
	flag.StringVar(&o.trust, "artifact-policy", "", "artifact policy file")
	flag.StringVar(&o.roots, "trust-dir", "", "public Notation trust directory")
	flag.StringVar(&o.agent, "agent-uid", "", "source Agent UID")
	flag.StringVar(&o.release, "release-uid", "", "release UID")
	flag.StringVar(&o.worker, "worker-uid", "", "worker UID")
	flag.StringVar(&o.session, "session", "", "session UUID")
	flag.Int64Var(&o.revision, "revision", -1, "expected promotion revision")
	flag.Parse()
	if flag.NArg() != 1 {
		log.Fatal("expected one routing operation")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	r, err := o.execute(ctx, flag.Arg(0))
	if err != nil {
		log.Fatal(err)
	}
	if err = json.NewEncoder(os.Stdout).Encode(r); err != nil {
		log.Fatal(err)
	}
}
