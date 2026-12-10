package portal

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	agents "github.com/asabla/paradise/api/v1alpha1"
	"html/template"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/asabla/paradise/internal/audit"
	"github.com/asabla/paradise/internal/identity"
	"github.com/asabla/paradise/internal/project"
	"github.com/google/uuid"
	core "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/util/validation"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// Settings is served only by the explicitly configured administrator process.
type Settings struct {
	Issuer, Project, Namespace, ConfigMap, AdminSubjectFile, ReaderFile, Origin string
	Client                                                                      client.Client
	Audit                                                                       *audit.Store
	key                                                                         [32]byte
}
type settingsChange struct {
	Project, UID, Version, Admin, RequestID, Expected string
	Expires                                           int64
	Member                                            project.Member
}
type settingsPage struct {
	Title, Section, Project, Namespace, Issuer, Model, ModelBudget, Message, Notice, Ticket string
	Projects, CanExplore                                                                    bool
	Tab                                                                                     string
	Members                                                                                 []project.Member
	Sandbox                                                                                 string
	Change                                                                                  *project.Member
	Audit                                                                                   audit.Summary
}

var settingsTemplate = template.Must(template.ParseFS(assets, "static/shell.html", "static/settings.html"))

func (s *Settings) Init() error {
	u, err := url.Parse(s.Origin)
	if err != nil || u.Host == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || !(u.Scheme == "https" || u.Scheme == "http" && net.ParseIP(u.Hostname()).IsLoopback()) {
		return errors.New("configure the exact HTTPS administrator origin or local loopback origin")
	}
	for _, label := range []string{s.Project, s.Namespace, s.ConfigMap} {
		if len(validation.IsDNS1123Label(label)) != 0 {
			return errors.New("invalid settings project or resource binding")
		}
	}
	if s.Issuer == "" || s.ReaderFile == "" || s.AdminSubjectFile == "" || s.Client == nil || s.Audit == nil {
		return errors.New("configure verified identity, admin subject, Kubernetes and separate audit connections")
	}
	_, err = rand.Read(s.key[:])
	return err
}
func (s *Settings) sign(c settingsChange) string {
	raw, _ := json.Marshal(c)
	mac := hmac.New(sha256.New, s.key[:])
	mac.Write(raw)
	return base64.RawURLEncoding.EncodeToString(raw) + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
func (s *Settings) verify(ticket, admin string) (settingsChange, bool) {
	var c settingsChange
	a, b, ok := strings.Cut(ticket, ".")
	if !ok {
		return c, false
	}
	raw, e1 := base64.RawURLEncoding.DecodeString(a)
	sig, e2 := base64.RawURLEncoding.DecodeString(b)
	mac := hmac.New(sha256.New, s.key[:])
	mac.Write(raw)
	if e1 != nil || e2 != nil || !hmac.Equal(sig, mac.Sum(nil)) || json.Unmarshal(raw, &c) != nil {
		return c, false
	}
	return c, c.Project == s.Project && c.Admin == admin && time.Now().Unix() < c.Expires
}
func (s *Settings) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	page := settingsPage{Title: "Project settings", Section: "settings", Project: s.Project, Issuer: s.Issuer}
	render := func(status int, msg string) {
		page.Message = msg
		var buf bytes.Buffer
		if err := settingsTemplate.Execute(&buf, page); err != nil {
			http.Error(w, "Unable to render settings", 500)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; object-src 'none'; base-uri 'none'; form-action 'self'")
		w.WriteHeader(status)
		_, _ = buf.WriteTo(w)
	}
	actor, ok := identity.Caller(ctx)
	allowed, err := os.ReadFile(s.AdminSubjectFile)
	if !ok || err != nil || actor.Issuer != s.Issuer || actor.Subject == "" || actor.Subject != strings.TrimSpace(string(allowed)) || r.PathValue("project") != s.Project {
		render(403, "Administrator access to this project is required.")
		return
	}
	var cm core.ConfigMap
	if err = s.Client.Get(ctx, client.ObjectKey{Namespace: s.Namespace, Name: s.ConfigMap}, &cm); err != nil {
		render(503, "The policy source is unavailable.")
		return
	}
	raw := []byte(cm.Data["projects.json"])
	membership, err := project.ProjectMembership(raw, s.Issuer, s.Project)
	if err != nil {
		render(503, "The project policy is unavailable.")
		return
	}
	page.Namespace = membership.Namespace
	page.Members = membership.Members
	if r.Method == http.MethodPost {
		if r.Header.Get("Origin") != s.Origin || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			render(403, "Open the form from this settings page.")
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
		if r.ParseForm() != nil {
			render(400, "The settings form is invalid.")
			return
		}
		var c settingsChange
		switch r.PostForm.Get("action") {
		case "review":
			c = settingsChange{Project: s.Project, UID: string(cm.UID), Version: cm.ResourceVersion, Admin: actor.Subject, RequestID: uuid.NewString(), Expires: time.Now().Add(5 * time.Minute).Unix(), Member: project.Member{Subject: r.PostForm.Get("subject"), Role: r.PostForm.Get("role"), Approver: r.PostForm.Get("approver") == "yes"}}
			updated, editErr := project.EditMember(raw, s.Issuer, s.Project, c.Member)
			if editErr != nil {
				render(400, "Check the identity, role and approval grant.")
				return
			}
			hash := sha256.Sum256(updated)
			c.Expected = hex.EncodeToString(hash[:])
			page.Change = &c.Member
			page.Ticket = s.sign(c)
			render(200, "")
			return
		case "apply":
			c, ok = s.verify(r.PostForm.Get("ticket"), actor.Subject)
			if !ok || r.PostForm.Get("confirm") != c.Member.Subject {
				render(409, "Reopen the review and confirm the exact identity.")
				return
			}
		default:
			render(400, "Select a listed settings action.")
			return
		}
		op := "membership.set"
		if c.Member.Role == "remove" {
			op = "membership.remove"
		}
		target := audit.Target{Project: s.Project, Agent: c.Member.Subject, UID: c.UID, ResourceVersion: c.Version, RequestID: c.RequestID}
		if err = s.Audit.RecordAction(ctx, op, target, "received"); err != nil {
			render(503, "The audit store is unavailable.")
			return
		}
		result := "accepted"
		status := 200
		if string(cm.UID) != c.UID || cm.ResourceVersion != c.Version {
			hash := sha256.Sum256(raw)
			if cm.Annotations["agents.paradise.dev/membership-request"] != c.RequestID || string(cm.UID) != c.UID || hex.EncodeToString(hash[:]) != c.Expected {
				result = "conflict"
				status = 409
			}
		} else {
			updated, e := project.EditMember(raw, s.Issuer, s.Project, c.Member)
			if e != nil {
				result = "conflict"
				status = 409
			} else {
				cm.Data["projects.json"] = string(updated)
				if cm.Annotations == nil {
					cm.Annotations = map[string]string{}
				}
				cm.Annotations["agents.paradise.dev/membership-request"] = c.RequestID
				err = s.Client.Update(ctx, &cm)
				if apierrors.IsConflict(err) {
					result = "conflict"
					status = 409
				} else if err != nil {
					result = "unavailable"
					status = 503
				}
			}
		}
		if err = s.Audit.RecordAction(ctx, op, target, result); err != nil {
			render(503, "The final audit result is unavailable. Refresh the policy before retrying.")
			return
		}
		if status != 200 {
			render(status, "The policy changed or is unavailable. Refresh and review it again.")
			return
		}
		http.Redirect(w, r, r.URL.Path, http.StatusSeeOther)
		return
	}
	page.Audit, err = audit.SettingsSummary(ctx, s.ReaderFile, s.Project)
	if err != nil {
		render(503, "Project audit history is unavailable.")
		return
	}
	var budget core.ConfigMap
	err = s.Client.Get(ctx, client.ObjectKey{Namespace: membership.Namespace, Name: "paradise-model-budget"}, &budget)
	if err == nil && budget.Data["project"] == s.Project && len(validation.IsDNS1123Label(budget.Data["model"])) == 0 {
		n, e := strconv.ParseUint(budget.Data["dailyOutputTokens"], 10, 63)
		if e == nil {
			page.Model = budget.Data["model"]
			page.ModelBudget = strconv.FormatUint(n, 10)
		}
	}
	var workspaces agents.AgentWorkspaceList
	if err = s.Client.List(ctx, &workspaces, client.InNamespace(membership.Namespace), client.Limit(101)); err == nil {
		running, stopped, pending := 0, 0, 0
		for _, ws := range workspaces.Items {
			if ws.Spec.Owner.Project != s.Project {
				continue
			}
			switch {
			case ws.Generation != ws.Status.ObservedGeneration:
				pending++
			case ws.Status.Phase == "Running":
				running++
			case ws.Status.Phase == "Stopped":
				stopped++
			case ws.Status.Phase == "Retired":
			default:
				pending++
			}
		}
		page.Sandbox = fmt.Sprintf("OpenShell has %d running workspaces, %d stopped and %d pending or unavailable.", running, stopped, pending)
		if workspaces.Continue != "" {
			page.Sandbox += " Counts cover the first 101 records."
		}
	} else {
		page.Sandbox = "Workspace status is unavailable."
	}
	render(200, "")
}
