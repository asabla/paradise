package portal

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/asabla/paradise/internal/contract"
	"github.com/asabla/paradise/internal/identity"
	"github.com/asabla/paradise/internal/project"
)

// Publish uses the same authorized project handler as an API client. The review
// key is shared by replicas and never sent to the browser.
type Publish struct {
	project, origin string
	key             []byte
	handler         http.Handler
}

func OpenPublish(p, origin, keyFile string, h http.Handler) (*Publish, error) {
	u, err := url.Parse(origin)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "https" && !(u.Scheme == "http" && net.ParseIP(u.Hostname()).IsLoopback())) {
		return nil, errors.New("configure a public HTTPS portal origin or a loopback development origin")
	}
	key, err := os.ReadFile(keyFile)
	if err != nil || len(key) != 32 {
		return nil, errors.New("portal review key must contain 32 random bytes")
	}
	return &Publish{p, origin, key, h}, nil
}

type deploymentInput struct {
	Name, Framework, Image, Replicas, CPU, Memory, Port string
}
type publishForm struct {
	deploymentInput
	Frameworks           map[string]string
	Error, Ticket, Proof string
}
type reviewed struct {
	Project  string
	Caller   identity.Principal
	Manifest contract.Manifest
	Proof    string
	Expires  int64
}

func (p *Publish) sign(v reviewed) string {
	raw, _ := json.Marshal(v)
	hash := hmac.New(sha256.New, p.key)
	hash.Write(raw)
	return base64.RawURLEncoding.EncodeToString(raw) + "." + hex.EncodeToString(hash.Sum(nil))
}
func (p *Publish) verify(ticket string, caller identity.Principal) (reviewed, bool) {
	var v reviewed
	data, mac, ok := strings.Cut(ticket, ".")
	if !ok {
		return v, false
	}
	raw, err := base64.RawURLEncoding.DecodeString(data)
	if err != nil {
		return v, false
	}
	given, err := hex.DecodeString(mac)
	if err != nil {
		return v, false
	}
	hash := hmac.New(sha256.New, p.key)
	hash.Write(raw)
	if !hmac.Equal(hash.Sum(nil), given) || json.Unmarshal(raw, &v) != nil || v.Caller != caller || v.Project != p.project || v.Expires <= time.Now().Unix() {
		return reviewed{}, false
	}
	return v, true
}

func (f deploymentInput) manifest() (contract.Manifest, error) {
	m := contract.Manifest{APIVersion: contract.APIVersion, Kind: "Agent", Metadata: contract.Metadata{Name: f.Name}, Spec: contract.Spec{Framework: f.Framework, Image: f.Image}}
	for _, n := range []struct {
		input string
		out   *int
	}{{f.Replicas, &m.Spec.Replicas}, {f.CPU, &m.Spec.Resources.CPUMillicores}, {f.Memory, &m.Spec.Resources.MemoryMiB}, {f.Port, &m.Spec.Port}} {
		v, err := strconv.Atoi(n.input)
		if err != nil {
			return m, errors.New("enter whole numbers for replicas, CPU, memory and port")
		}
		*n.out = v
	}
	return m, m.Validate()
}

// The project API writes a small fixed JSON receipt. Capture it locally without
// exchanging a bearer token or selecting a network destination from form data.
type receiptWriter struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (w *receiptWriter) Header() http.Header  { return w.header }
func (w *receiptWriter) WriteHeader(code int) { w.status = code }
func (w *receiptWriter) Write(b []byte) (int, error) {
	if w.body.Len()+len(b) > 8192 {
		return 0, io.ErrShortBuffer
	}
	return w.body.Write(b)
}

type deploymentReceipt struct{ Code, ProvenanceDigest, UID string }

func (p *Publish) submit(r *http.Request, m contract.Manifest, preview bool, proof string) (deploymentReceipt, int) {
	raw, _ := json.Marshal(m)
	path := "/v1/projects/" + p.project + "/agents/" + m.Metadata.Name + "/deployment"
	if preview {
		path += "?dryRun=true"
	}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodPut, path, bytes.NewReader(raw))
	if err != nil {
		return deploymentReceipt{}, 500
	}
	req.Header.Set("If-None-Match", "*")
	req.Header.Set("Content-Type", "application/json")
	if proof != "" {
		req.Header.Set("X-Paradise-Expected-Provenance", proof)
	}
	w := receiptWriter{header: http.Header{}, status: 200}
	p.handler.ServeHTTP(&w, req)
	var out deploymentReceipt
	if json.Unmarshal(w.body.Bytes(), &out) != nil {
		return out, 503
	}
	return out, w.status
}

func (p *Publish) register(mux *http.ServeMux, agents project.Agents) {
	const route = "/projects/{project}/new"
	show := func(w http.ResponseWriter, r *http.Request) {
		page := projectPage{Title: "Deploy an Agent", Project: r.PathValue("project"), Tab: "new"}
		if page.Project != p.project {
			projectError(w, page, project.ErrDenied)
			return
		}
		if _, err := agents.Policy.Authorize(r.Context(), p.project, project.Submit); err != nil {
			projectError(w, page, err)
			return
		}
		f := publishForm{deploymentInput: deploymentInput{Framework: "custom", Replicas: "1", CPU: "500", Memory: "512", Port: "8080"}, Frameworks: contract.Frameworks()}
		render := func(status int) { page.Items = f; renderProject(w, status, page) }
		if r.Method == "GET" {
			render(200)
			return
		}
		if r.Header.Get("Origin") != p.origin || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			f.Error = "Open this form from the project portal and try again."
			render(403)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
		if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/x-www-form-urlencoded") || r.ParseForm() != nil {
			f.Error = "The submitted form could not be read."
			render(400)
			return
		}
		caller, _ := identity.Caller(r.Context())
		val := r.PostForm.Get
		if val("action") == "publish" {
			review, ok := p.verify(val("ticket"), caller)
			if !ok {
				f.Error = "This review expired or changed. Preview the deployment again."
				render(409)
				return
			}
			m := review.Manifest
			f.deploymentInput = deploymentInput{m.Metadata.Name, m.Spec.Framework, m.Spec.Image, strconv.Itoa(m.Spec.Replicas), strconv.Itoa(m.Spec.Resources.CPUMillicores), strconv.Itoa(m.Spec.Resources.MemoryMiB), strconv.Itoa(m.Spec.Port)}
			out, status := p.submit(r, review.Manifest, false, review.Proof)
			if status != 200 || out.Code != "applied" || out.UID == "" {
				if status == 200 {
					status = 502
				}
				f.Error = deploymentError(status)
				render(status)
				return
			}
			page.Title = "Deployment submitted"
			page.Tab = "submitted"
			page.Agent = review.Manifest.Metadata.Name
			render(200)
			return
		}
		if val("action") != "preview" {
			f.Error = "Choose Preview deployment to review this request."
			render(400)
			return
		}
		f.deploymentInput = deploymentInput{val("name"), val("framework"), val("image"), val("replicas"), val("cpu"), val("memory"), val("port")}
		manifest, err := f.manifest()
		if err != nil {
			f.Error = err.Error()
			render(400)
			return
		}
		out, status := p.submit(r, manifest, true, "")
		if status != 200 || out.Code != "validated" || out.ProvenanceDigest == "" {
			if status == 200 {
				status = 502
			}
			f.Error = deploymentError(status)
			render(status)
			return
		}
		f.Ticket = p.sign(reviewed{p.project, caller, manifest, out.ProvenanceDigest, time.Now().Add(10 * time.Minute).Unix()})
		f.Proof = out.ProvenanceDigest
		page.Title = "Review deployment"
		page.Tab = "review"
		render(200)
	}
	mux.HandleFunc("GET "+route, show)
	mux.HandleFunc("POST "+route, show)
}
func deploymentError(status int) string {
	switch status {
	case 403:
		return "Your project access changed. Check your role before trying again."
	case 409:
		return "The Agent name or its artifact evidence changed. Check the project and preview again."
	case 422:
		return "Artifact verification or admission failed. Check the signed image digest and the project policy."
	default:
		return "The deployment service could not confirm this request. Check the project before retrying."
	}
}
