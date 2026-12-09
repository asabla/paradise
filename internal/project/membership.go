package project

import (
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"unicode"
)

// Member is the editable part of a grant at the policy's configured issuer.
type Member struct {
	Subject, Role string
	Approver      bool
}
type Membership struct {
	Namespace string
	Members   []Member
}

func ProjectMembership(raw []byte, issuer, name string) (Membership, error) {
	doc, err := decodePolicy(raw, issuer)
	if err != nil {
		return Membership{}, err
	}
	cfg, ok := doc.Projects[name]
	if !ok {
		return Membership{}, errors.New("unknown project")
	}
	result := Membership{Namespace: cfg.Namespace}
	for _, a := range cfg.Assignments {
		result.Members = append(result.Members, Member{a.Subject, string(a.Role), a.RuntimeApprover})
	}
	sort.Slice(result.Members, func(i, j int) bool { return result.Members[i].Subject < result.Members[j].Subject })
	return result, nil
}

// EditMember preserves every other project and never changes a namespace binding.
func EditMember(raw []byte, issuer, name string, change Member) ([]byte, error) {
	doc, err := decodePolicy(raw, issuer)
	if err != nil {
		return nil, err
	}
	cfg, ok := doc.Projects[name]
	if !ok {
		return nil, errors.New("unknown project")
	}
	if len(change.Subject) > 255 || strings.TrimSpace(change.Subject) != change.Subject || change.Subject == "" || strings.IndexFunc(change.Subject, unicode.IsControl) >= 0 {
		return nil, errors.New("enter a valid identity subject")
	}
	switch change.Role {
	case "remove":
		if change.Approver {
			return nil, errors.New("a removed identity cannot approve runs")
		}
	case "viewer", "developer", "operator":
	default:
		return nil, errors.New("select a listed role")
	}
	found := false
	updated := make([]assignment, 0, len(cfg.Assignments)+1)
	for _, a := range cfg.Assignments {
		if a.Subject == change.Subject {
			found = true
			continue
		}
		updated = append(updated, a)
	}
	if change.Role == "remove" && !found {
		return nil, errors.New("project membership no longer exists")
	}
	if change.Role != "remove" {
		updated = append(updated, assignment{issuer, change.Subject, role(change.Role), change.Approver})
	}
	cfg.Assignments = updated
	doc.Projects[name] = cfg
	body, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, err
	}
	if len(body)+1 > 1<<20 {
		return nil, errors.New("project policy exceeds 1 MiB")
	}
	return append(body, '\n'), nil
}
