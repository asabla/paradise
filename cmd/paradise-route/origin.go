package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/asabla/paradise/internal/identity"
	"github.com/asabla/paradise/internal/project"
	"github.com/asabla/paradise/internal/releaseworker"
	"github.com/asabla/paradise/internal/runproof"
	"io"
	coreclient "k8s.io/client-go/kubernetes/typed/core/v1"
	"k8s.io/client-go/rest"
	"net/http"
	"os"
	strict "sigs.k8s.io/json"
	"strings"
)

func smallFile(path string, limit int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, errors.New("unable to open required private file")
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || len(b) == 0 || int64(len(b)) > limit {
		return nil, errors.New("invalid private file size")
	}
	return b, nil
}
func (o options) owner(ctx context.Context, p *project.Policy) (context.Context, runproof.Receipt, error) {
	var receipt runproof.Receipt
	b, err := smallFile(o.receipt, 4096)
	if err != nil {
		return ctx, receipt, err
	}
	issues, err := strict.UnmarshalStrict(b, &receipt)
	if err != nil || len(issues) > 0 || !receipt.Valid() {
		return ctx, receipt, errors.New("invalid runtime origin receipt")
	}
	token, err := smallFile(o.callerToken, 32<<10)
	if err != nil {
		return ctx, receipt, err
	}
	verifier, err := identity.Discover(ctx, o.issuer, o.audience)
	if err != nil {
		return ctx, receipt, err
	}
	verified, err := verifier.BearerContext(ctx, strings.TrimSpace(string(token)))
	if err != nil {
		return ctx, receipt, err
	}
	if _, err = p.Authorize(verified, o.project, project.Run); err != nil {
		return ctx, receipt, err
	}
	return verified, receipt, nil
}
func verifyOrigin(ctx context.Context, cfg *rest.Config, ns, projectName string, port int, instance releaseworker.Instance, receipt runproof.Receipt, observationHash string) error {
	caller, ok := identity.Caller(ctx)
	if !ok {
		return errors.New("verified run owner required")
	}
	httpClient, err := rest.HTTPClientFor(cfg)
	if err != nil {
		return err
	}
	httpClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	k, err := coreclient.NewForConfigAndClient(cfg, httpClient)
	if err != nil {
		return err
	}
	challenge := runproof.Challenge{Project: projectName, Run: receipt.Run, Nonce: runproof.Random(), ObservationHash: observationHash}
	data, _ := json.Marshal(challenge)
	// The Kubernetes API forwards a nonce and any content-free interval digest. It never receives the owner's token or receipt key.
	body, err := k.RESTClient().Post().Namespace(ns).Resource("pods").Name(fmt.Sprintf("%s:%d", instance.PodName, port)).SubResource("proxy").Suffix("runtime", "v1", "origin-challenge").SetHeader("Content-Type", "application/json").Body(data).Stream(ctx)
	if err != nil {
		return errors.New("runtime origin endpoint unavailable")
	}
	defer body.Close()
	b, err := io.ReadAll(io.LimitReader(body, 1025))
	if err != nil || len(b) > 1024 {
		return errors.New("invalid runtime origin answer")
	}
	var answer runproof.Answer
	issues, err := strict.UnmarshalStrict(b, &answer)
	if err != nil || len(issues) != 0 || !receipt.Verify(challenge, caller.Issuer, caller.Subject, answer) {
		return errors.New("runtime origin or owner did not match")
	}
	return nil
}
