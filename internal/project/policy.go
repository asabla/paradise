// Package project enforces the project and operation boundary for authenticated services.
package project

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"

	"github.com/asabla/paradise/internal/identity"
	"k8s.io/apimachinery/pkg/util/validation"
	strictjson "sigs.k8s.io/json"
)

type Operation string

const (
	ReviewRelease  Operation = "release.review"
	ApproveRun     Operation = "run.approve"
	ReadDefinition Operation = "agent.read"
	ReadStatus     Operation = "agent.status.read"
	Submit         Operation = "agent.submit"
	Update         Operation = "agent.update"
	Run            Operation = "agent.run"
	Stop           Operation = "agent.stop"
	Delete         Operation = "agent.delete"
	Rollback       Operation = "agent.rollback"
)

type role string

const (
	viewer    role = "viewer"
	developer role = "developer"
	operator  role = "operator"
)

func (r role) allows(op Operation) bool {
	switch op {
	case ReadDefinition, ReadStatus:
		return r == viewer || r == developer || r == operator
	case Submit, Update, Run:
		return r == developer || r == operator
	case Stop, Delete, Rollback, ReviewRelease:
		return r == operator
	default:
		return false
	}
}

var ErrDenied = errors.New("project operation denied")

type assignment struct {
	Issuer          string `json:"issuer"`
	Subject         string `json:"subject"`
	Role            role   `json:"role"`
	RuntimeApprover bool   `json:"runtimeApprover,omitempty"`
}
type projectConfig struct {
	Namespace   string       `json:"namespace"`
	Assignments []assignment `json:"assignments"`
}
type document struct {
	Projects map[string]projectConfig `json:"projects"`
}

type Policy struct{ path, issuer string }

// OpenPolicy validates the administrator's initial configuration. Authorization
// reopens it for each decision so an atomic replacement immediately revokes grants.
func OpenPolicy(path, issuer string) (*Policy, error) {
	p := &Policy{path, issuer}
	_, err := p.read()
	if err != nil {
		return nil, err
	}
	return p, nil
}

func (p *Policy) read() (document, error) {
	var d document
	f, err := os.Open(p.path)
	if err != nil {
		return d, err
	}
	defer f.Close()
	const limit = 1 << 20
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return d, err
	}
	return decodePolicy(data, p.issuer)
}

func decodePolicy(data []byte, issuer string) (document, error) {
	var d document
	if len(data) > 1<<20 {
		return d, errors.New("project policy exceeds 1 MiB")
	}
	problems, err := strictjson.UnmarshalStrict(data, &d)
	if err != nil {
		return d, err
	}
	if len(problems) > 0 {
		return d, errors.Join(problems...)
	}
	if d.Projects == nil {
		return d, errors.New("projects map is required")
	}
	used := make(map[string]bool)
	for name, cfg := range d.Projects {
		if len(validation.IsDNS1123Label(name)) != 0 || len(validation.IsDNS1123Label(cfg.Namespace)) != 0 || used[cfg.Namespace] {
			return d, fmt.Errorf("invalid project or non-unique namespace for %q", name)
		}
		used[cfg.Namespace] = true
		subjects := make(map[string]bool)
		for _, a := range cfg.Assignments {
			if a.Issuer != issuer || a.Subject == "" || subjects[a.Subject] || (a.Role != viewer && a.Role != developer && a.Role != operator) {
				return d, fmt.Errorf("invalid or duplicate assignment in project %q", name)
			}
			subjects[a.Subject] = true
		}
	}
	return d, nil
}

// Authorize derives the storage namespace from trusted configuration and the
// verified request context. No caller-supplied tenant headers are consulted.
func (p *Policy) Authorize(ctx context.Context, project string, op Operation) (string, error) {
	principal, ok := identity.Caller(ctx)
	if !ok {
		return "", ErrDenied
	}
	d, err := p.read()
	if err != nil {
		return "", err
	}
	cfg := d.Projects[project]
	for _, a := range cfg.Assignments {
		if a.permits(principal, op) {
			return cfg.Namespace, nil
		}
	}
	return "", ErrDenied
}

func (a assignment) permits(principal identity.Principal, op Operation) bool {
	return a.Issuer == principal.Issuer && a.Subject == principal.Subject && (a.Role.allows(op) || op == ApproveRun && a.RuntimeApprover)
}

// AccessibleProjects returns only project names for which the verified caller
// has the existing definition-read grant. It returns no namespaces or other
// memberships, and is not a cached authorization decision for later reads.
func (p *Policy) AccessibleProjects(ctx context.Context) ([]string, error) {
	principal, ok := identity.Caller(ctx)
	if !ok {
		return nil, ErrDenied
	}
	d, err := p.read()
	if err != nil {
		return nil, err
	}
	names := []string{}
	for name, cfg := range d.Projects {
		for _, a := range cfg.Assignments {
			if a.permits(principal, ReadDefinition) {
				names = append(names, name)
				break
			}
		}
	}
	sort.Strings(names)
	return names, nil
}

// ProvisioningNamespace resolves the project for an administrator provisioning
// infrastructure. Request handlers must use Authorize with a verified caller.
func (p *Policy) ProvisioningNamespace(name string) (string, error) {
	doc, err := p.read()
	if err != nil {
		return "", err
	}
	cfg, ok := doc.Projects[name]
	if !ok {
		return "", fmt.Errorf("unknown project %q", name)
	}
	return cfg.Namespace, nil
}
