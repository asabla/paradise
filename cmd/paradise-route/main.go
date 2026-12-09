// Command paradise-route performs trusted project release and session routing operations.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	telemetry "github.com/asabla/paradise/api/telemetry/v1"
	"log"
	"os"
	strict "sigs.k8s.io/json"
	"time"

	runtimev1 "github.com/asabla/paradise/api/runtime/v1"
	agents "github.com/asabla/paradise/api/v1alpha1"
	"github.com/asabla/paradise/internal/admission"
	"github.com/asabla/paradise/internal/identity"
	"github.com/asabla/paradise/internal/project"
	"github.com/asabla/paradise/internal/releaseworker"
	"github.com/asabla/paradise/internal/routing"
	"github.com/asabla/paradise/internal/runproof"
	"github.com/google/uuid"
	apps "k8s.io/api/apps/v1"
	core "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/tools/clientcmd"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"slices"
)

type options struct {
	observationFile                                                                           string
	receipt, callerToken, audience                                                            string
	gateDecision                                                                              string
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
	case "register-run":
		if o.audience == "" || o.callerToken == "" || o.receipt == "" {
			return nil, errors.New("run registration requires distinct owner token, audience and receipt files")
		}
	case "resolve", "finish":
		if !validUID(o.session) || (op == "finish" && !validUID(o.release)) {
			return nil, errors.New("session and matching release identities required")
		}
	default:
		return nil, errors.New("expected register, promote, resolve, register-run, finish or retire")
	}
	p, err := project.OpenPolicy(o.policy, o.issuer)
	if err != nil {
		return nil, err
	}
	var observed *telemetry.Observation
	var observationHash string
	if o.observationFile != "" {
		if op != "register-run" {
			return nil, errors.New("an observation requires register-run")
		}
		data, e := smallFile(o.observationFile, 8192)
		if e != nil {
			return nil, e
		}
		observed = new(telemetry.Observation)
		if issues, e := strict.UnmarshalStrict(data, observed); e != nil || len(issues) > 0 {
			return nil, errors.New("invalid runtime observation")
		}
		observationHash = observed.Digest()
	}
	var receipt runproof.Receipt
	if op == "register-run" {
		ctx, receipt, err = o.owner(ctx, p)
		if err != nil {
			return nil, err
		}
		o.session = receipt.Session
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
	var pod, container string
	if op == "register-run" {
		o.release, o.worker, pod, container, err = db.ActivePin(ctx, o.agent, o.session)
		if err != nil {
			return nil, errors.New("active pinned route required")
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
		var next int64
		if o.gateDecision != "" {
			if !validUID(o.gateDecision) {
				return nil, errors.New("invalid gate decision UID")
			}
			next, err = db.PromoteGated(ctx, o.agent, o.release, o.worker, o.revision, w.Image, w.ProvenanceDigest, o.gateDecision)
		} else {
			next, err = db.Promote(ctx, o.agent, o.release, o.worker, o.revision)
		}
		return map[string]any{"releaseUID": o.release, "revision": next}, err
	}
	instances, err := target.Instances(ctx, w)
	if err != nil {
		return nil, err
	}
	first := instances[0]
	if op != "register-run" {
		pod, container, err = db.Pin(ctx, o.agent, o.session, o.release, string(first.PodUID), first.ContainerID)
		if err != nil {
			return nil, err
		}
	}
	for _, i := range instances {
		if string(i.PodUID) == pod && i.ContainerID == container {
			if op == "register-run" {
				if err := verifyOrigin(ctx, cfg, ns, o.project, w.Port, i, receipt, observationHash); err != nil {
					return nil, err
				}
				stillReady, err := target.Ready(ctx, w.WorkerUID)
				if err != nil || stillReady != w {
					return nil, errors.New("release changed during origin verification")
				}
				live, err := target.Instances(ctx, stillReady)
				if err != nil || !slices.Contains(live, i) {
					return nil, errors.New("runtime changed during origin verification")
				}
				if _, err := p.Authorize(ctx, o.project, project.Run); err != nil {
					return nil, err
				}
				if !identity.ValidUntil(ctx).After(time.Now()) {
					return nil, errors.New("caller token expired during verification")
				}
				caller, _ := identity.Caller(ctx)
				result := map[string]any{"run": receipt.Run, "session": receipt.Session}
				if observed != nil {
					result["observation"] = observed
				}
				return result, db.RecordRun(ctx, o.agent, o.session, pod, container, receipt.Run, caller)
			}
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
	flag.StringVar(&o.observationFile, "observation-file", "", "optional runtime-issued terminal interval to verify")
	flag.StringVar(&o.receipt, "origin-receipt-file", "", "private runtime-issued run receipt")
	flag.StringVar(&o.callerToken, "caller-token-file", "", "run owner's access token for this dispatcher")
	flag.StringVar(&o.audience, "audience", "", "dispatcher's required access-token audience")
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
	flag.StringVar(&o.gateDecision, "gate-decision", "", "release gate decision UUID")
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
