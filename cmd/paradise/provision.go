package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/asabla/paradise/internal/project"
	"github.com/asabla/paradise/internal/provision"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"
)

func provisionProject(args []string, out io.Writer) error {
	flags := flag.NewFlagSet("provision-project", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	policyFile := flags.String("project-policy", "", "administrator-controlled project mapping")
	issuer := flags.String("issuer", "", "trusted identity issuer for the policy")
	name := flags.String("project", "", "project to provision")
	quota := flags.String("quota", "", "JSON map of Kubernetes hard limits")
	kubeconfig := flags.String("kubeconfig", "", "administrator kubeconfig")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *policyFile == "" || *issuer == "" || *name == "" || *quota == "" || flags.NArg() != 0 {
		return errors.New("usage: paradise provision-project --project NAME --project-policy FILE --issuer URL --quota FILE [--kubeconfig FILE]")
	}
	p, err := project.OpenPolicy(*policyFile, *issuer)
	if err != nil {
		return err
	}
	namespace, err := p.ProvisioningNamespace(*name)
	if err != nil {
		return err
	}
	f, err := os.Open(*quota)
	if err != nil {
		return err
	}
	defer f.Close()
	hard, err := provision.ReadQuota(f)
	if err != nil {
		return err
	}
	rules := clientcmd.NewDefaultClientConfigLoadingRules()
	if *kubeconfig != "" {
		rules.ExplicitPath = *kubeconfig
	}
	cfg, err := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(rules, &clientcmd.ConfigOverrides{}).ClientConfig()
	if err != nil {
		return err
	}
	k, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 9*time.Minute)
	defer cancel()
	if err = provision.Project(ctx, k, *name, namespace, hard); err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "Provisioned project %s in namespace %s\n", *name, namespace)
	return err
}
