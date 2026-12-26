// Command paradise-eval-job operates only on dedicated offline evaluation namespaces.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"log"
	"os"
	"time"

	evaluation "github.com/asabla/paradise/api/evaluation/v1"
	"github.com/asabla/paradise/internal/admission"
	"github.com/asabla/paradise/internal/evaljob"
	batch "k8s.io/api/batch/v1"
	core "k8s.io/api/core/v1"
	networking "k8s.io/api/networking/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/tools/clientcmd"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

func run() error {
	var cfg evaljob.Config
	contextName := flag.String("context", "", "explicit Kubernetes context")
	flag.StringVar(&cfg.Namespace, "namespace", "", "operator-owned isolated evaluation namespace")
	flag.StringVar(&cfg.Observer, "observer-image", "", "pinned trusted Paradise observer image")
	flag.StringVar(&cfg.Proof, "provenance-digest", "", "approved candidate build provenance digest")
	policy := flag.String("artifact-policy", "", "artifact admission policy")
	roots := flag.String("trust-dir", "", "Notation public trust directory")
	path := flag.String("bundle", "", "versioned local bundle")
	parallel := flag.Int("parallelism", 1, "maximum concurrent Pods")
	retries := flag.Int("retries", 1, "maximum infrastructure retries per case")
	flag.DurationVar(&cfg.Deadline, "deadline", 10*time.Minute, "deadline for the entire Job")
	flag.DurationVar(&cfg.CaseTimeout, "case-timeout", 30*time.Second, "maximum time to invoke one case")
	name := flag.String("job", "", "observed Job name")
	uid := flag.String("uid", "", "observed Job UID")
	var gate gateOptions
	flag.BoolVar(&gate.caseComparisons, "gate-case-comparisons", false, "record case comparisons with the decision (requires gate comparison migration)")
	flag.StringVar(&gate.database, "gate-database", "", "project evaluator login file to record gate decisions")
	flag.StringVar(&gate.project, "project", "", "gate project")
	flag.StringVar(&gate.agent, "agent-uid", "", "gate source Agent UID")
	flag.StringVar(&gate.release, "release-uid", "", "gate release UID")
	flag.StringVar(&gate.worker, "worker-uid", "", "gate worker UID")
	flag.Int64Var(&gate.revision, "revision", -1, "observed release routing revision")
	flag.StringVar(&gate.policy, "gate-policy", "", "operator-owned release gate policy")
	flag.StringVar(&gate.baselinePath, "baseline-bundle", "", "baseline evaluation bundle")
	flag.StringVar(&gate.baselineJob, "baseline-job", "", "observed baseline Job name")
	flag.StringVar(&gate.baselineUID, "baseline-uid", "", "observed baseline Job UID")
	flag.Parse()
	if gate.caseComparisons && (gate.database == "" || flag.Arg(0) != "gate") {
		return errors.New("case comparisons require gate recording and --gate-database")
	}
	if flag.NArg() != 1 || *contextName == "" || cfg.Namespace == "" {
		return errors.New("supply context, namespace and submit, results, gate or cancel")
	}
	conn, err := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(clientcmd.NewDefaultClientConfigLoadingRules(), &clientcmd.ConfigOverrides{CurrentContext: *contextName}).ClientConfig()
	if err != nil {
		return err
	}
	scheme := runtime.NewScheme()
	for _, add := range []func(*runtime.Scheme) error{core.AddToScheme, batch.AddToScheme, networking.AddToScheme} {
		if err = add(scheme); err != nil {
			return err
		}
	}
	c, err := client.New(conn, client.Options{Scheme: scheme})
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	key := client.ObjectKey{Namespace: cfg.Namespace, Name: *name}
	op := flag.Arg(0)
	if op == "cancel" {
		return evaljob.Cancel(ctx, c, key, *uid)
	}
	f, err := os.Open(*path)
	if err != nil {
		return err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, (16<<20)+1))
	if err != nil {
		return err
	}
	if op == "gate" {
		r, err := checkGate(ctx, c, gate, key, *uid, data, admission.Trust{PolicyFile: *policy, TrustDirectory: *roots})
		if err != nil {
			return err
		}
		return outputGate(r)
	}
	if op == "results" {
		r, err := evaljob.Results(ctx, c, key, *uid, cfg.Observer, data)
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(r)
	}
	if op != "submit" || *parallel < 1 || *parallel > 32 || *retries < 0 || *retries > 3 {
		return errors.New("invalid submit command or limits")
	}
	cfg.Parallelism = int32(*parallel)
	cfg.Retries = int32(*retries)
	receipt, err := evaluation.Inspect(bytes.NewReader(data))
	if err != nil {
		return err
	}
	if err = evaljob.VerifyIsolation(ctx, c, cfg.Namespace); err != nil {
		return err
	}
	proof, err := (admission.Trust{PolicyFile: *policy, TrustDirectory: *roots}).Evidence(ctx, receipt.Candidate, cfg.Proof)
	if err != nil {
		return err
	}
	job, err := cfg.Job(receipt, proof)
	if err != nil {
		return err
	}
	if err = c.Create(ctx, job); err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(map[string]string{"job": job.Name, "uid": string(job.UID), "bundleDigest": receipt.BundleDigest})
}
func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
