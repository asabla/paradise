package portal

import (
	"bytes"
	"errors"
	"html/template"
	"net/http"
	"net/url"
	"strings"

	"github.com/asabla/paradise/internal/contract"
	"github.com/asabla/paradise/internal/identity"
	"github.com/asabla/paradise/internal/project"
	"github.com/google/uuid"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/util/validation"
)

type projectPage struct {
	Projects, CanPublish, CanExplore, CanSessions                             bool
	Section, Title, Project, Agent, Tab, Search, Next, Message, Cursor, Limit string
	Items                                                                     any
	Total, Ready, NotReady, Pending                                           int
	Definition                                                                contract.Manifest
	Observation                                                               project.StatusSnapshot
	ProjectNames                                                              []string
	SessionID, WorkspaceURL, WorkbenchURL, GateReviewURL                      string
	CanPromote, CanCheckpointHistory                                          bool
	Directory                                                                 retainedDirectory
	WorkspaceItems                                                            any
	WorkspaceNext, WorkspaceMessage, HistoryURL                               string
	WorkspaceDirectory                                                        bool
	ShowCheckpoints                                                           bool
	Checkpoints                                                               project.CheckpointPage
	CheckpointMessage, CheckpointNext                                         string
}

var projectTemplate = template.Must(template.ParseFS(assets, "static/shell.html", "static/projects.html", "static/deployment.html", "static/workspace.html", "static/workbench.html", "static/promotion.html", "static/history.html", "static/checkpoints.html"))

func renderProject(w http.ResponseWriter, status int, data projectPage) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "same-origin")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; object-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
	data.Section, data.Projects = "projects", true
	var body bytes.Buffer
	if err := projectTemplate.Execute(&body, data); err != nil {
		http.Error(w, "Unable to render project data", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(status)
	_, _ = body.WriteTo(w)
}

// WithProjects uses the same authorizer and Kubernetes reader as the JSON API.
func WithProjects(agents project.Agents, verifier *identity.Verifier, publish *Publish, runProject, runDatabase string, workspaces bool, benches *Workbenches, promotionProject string, gateReviews bool, checkpointHistory project.CheckpointHistory) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/", reference(true))
	mux.Handle("GET /projects", verifier.Authenticated(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		page := projectPage{Title: "Open a project"}
		names, err := agents.Policy.AccessibleProjects(r.Context())
		if err != nil {
			projectError(w, page, err)
			return
		}
		page.ProjectNames = names
		if r.URL.Query().Has("project") {
			name := r.URL.Query().Get("project")
			if len(validation.IsDNS1123Label(name)) != 0 {
				page.Message = "Enter a valid project name."
				renderProject(w, 400, page)
				return
			}
			http.Redirect(w, r, "/projects/"+name+"/overview", http.StatusSeeOther)
			return
		}
		renderProject(w, 200, page)
	})))
	pages := http.NewServeMux()
	if publish != nil {
		publish.register(pages, agents)
	}
	list := func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("project")
		data := projectPage{Title: "Project agents", Project: name, Tab: "agents", Search: r.URL.Query().Get("q"), Cursor: r.URL.Query().Get("cursor"), Limit: r.URL.Query().Get("limit")}
		if strings.HasSuffix(r.URL.Path, "/overview") {
			data.Title, data.Tab = "Overview", "overview"
		}
		data.CanExplore = name == runProject
		if data.CanExplore {
			_, err := agents.Policy.Authorize(r.Context(), name, project.Run)
			data.CanExplore = err == nil
		}
		if workspaces || name == checkpointHistory.Project {
			_, err := agents.Policy.Authorize(r.Context(), name, project.Run)
			data.CanSessions = err == nil
		}
		if publish != nil && publish.project == name {
			_, err := agents.Policy.Authorize(r.Context(), name, project.Submit)
			data.CanPublish = err == nil
		}
		result, err := agents.Catalog(r.Context(), name, listQuery(r))
		if err != nil {
			projectError(w, data, err)
			return
		}
		rows := result.Items[:0]
		for _, row := range result.Items {
			data.Total++
			switch row.Readiness() {
			case "Ready":
				data.Ready++
			case "Not ready":
				data.NotReady++
			default:
				data.Pending++
			}
			if strings.Contains(row.Name, strings.ToLower(data.Search)) {
				rows = append(rows, row)
			}
		}
		data.Items, data.Next = rows, nextPage(r, result.Next)
		if data.Tab == "overview" && data.CanExplore {
			dir, _ := readDirectory(w, r, agents.Policy, runDatabase, name, "runs", "", "")
			for i := range dir.Items {
				for _, agent := range rows {
					if agent.UID == dir.Items[i].AgentUID {
						dir.Items[i].AgentName = agent.Name
						break
					}
				}
			}
			data.Directory = recentHistory(dir)
			data.HistoryURL = "/projects/" + name + "/runs"
		}
		renderProject(w, 200, data)
	}
	pages.HandleFunc("GET /projects/{project}/overview", list)
	pages.HandleFunc("GET /projects/{project}/agents", list)
	pages.HandleFunc("GET /projects/{project}/agents/{agent}/{tab}", func(w http.ResponseWriter, r *http.Request) {
		data := projectPage{Project: r.PathValue("project"), Agent: r.PathValue("agent"), Tab: r.PathValue("tab")}
		data.Title = data.Agent
		if data.Project == promotionProject {
			if _, err := agents.Policy.Authorize(r.Context(), data.Project, project.ReviewRelease); err == nil {
				data.CanPromote = true
				if gateReviews {
					data.GateReviewURL = "/workbench/release-review/" + data.Project
				}
			}
		}
		if path := benches.Path(data.Project, data.Agent); path != "" {
			if _, err := agents.Policy.Authorize(r.Context(), data.Project, project.Run); err == nil {
				data.WorkbenchURL = path
				data.CanCheckpointHistory = data.Project == checkpointHistory.Project
			}
		}
		data.CanExplore = data.Project == runProject
		if data.CanExplore {
			_, err := agents.Policy.Authorize(r.Context(), data.Project, project.Run)
			data.CanExplore = err == nil
		}
		if workspaces || data.Project == checkpointHistory.Project {
			_, err := agents.Policy.Authorize(r.Context(), data.Project, project.Run)
			data.CanSessions = err == nil
		}
		switch data.Tab {
		case "test":
			if benches.Path(data.Project, data.Agent) == "" {
				http.NotFound(w, r)
				return
			}
			if _, err := agents.Policy.Authorize(r.Context(), data.Project, project.Run); err != nil {
				projectError(w, data, err)
				return
			}
			if _, err := agents.Definition(r.Context(), data.Project, data.Agent); err != nil {
				projectError(w, data, err)
				return
			}
			if data.CanExplore {
				observation, err := agents.Status(r.Context(), data.Project, data.Agent)
				if err != nil {
					projectError(w, data, err)
					return
				}
				data.Observation = observation
			}
		case "overview":
			data.Tab = "agent-overview"
			definition, err := agents.Definition(r.Context(), data.Project, data.Agent)
			if err != nil {
				projectError(w, data, err)
				return
			}
			observation, err := agents.Status(r.Context(), data.Project, data.Agent)
			if err != nil {
				projectError(w, data, err)
				return
			}
			data.Definition, data.Observation = definition, observation
		case "releases":
			result, err := agents.Releases(r.Context(), data.Project, data.Agent, listQuery(r))
			if err != nil {
				projectError(w, data, err)
				return
			}
			data.Items, data.Next = result.Items, nextPage(r, result.Next)
		case "revisions":
			result, err := agents.Revisions(r.Context(), data.Project, data.Agent, listQuery(r))
			if err != nil {
				projectError(w, data, err)
				return
			}
			data.Items, data.Next = result.Items, nextPage(r, result.Next)
		default:
			http.NotFound(w, r)
			return
		}
		if data.CanExplore && (data.Tab == "test" || data.Tab == "agent-overview") && data.Observation.Preconditions.UID != nil {
			uid := string(*data.Observation.Preconditions.UID)
			dir, _ := readDirectory(w, r, agents.Policy, runDatabase, data.Project, "runs", uid, "")
			data.Directory = recentHistory(dir)
			for i := range data.Directory.Items {
				data.Directory.Items[i].AgentName = data.Agent
			}
			q := url.Values{"agent": []string{uid}}
			data.HistoryURL = "/projects/" + data.Project + "/runs?" + q.Encode()
		}
		renderProject(w, 200, data)
	})
	if workspaces || checkpointHistory.Project != "" {
		pages.HandleFunc("GET /projects/{project}/sessions", func(w http.ResponseWriter, r *http.Request) {
			data := projectPage{Title: "Sessions", Project: r.PathValue("project"), Tab: "sessions"}
			if !workspaces && data.Project != checkpointHistory.Project {
				http.NotFound(w, r)
				return
			}
			if _, err := agents.Policy.Authorize(r.Context(), data.Project, project.Run); err != nil {
				projectError(w, data, err)
				return
			}
			data.CanSessions, data.CanExplore = true, data.Project == runProject
			if r.URL.Query().Has("session") {
				id, err := uuid.Parse(r.URL.Query().Get("session"))
				if err != nil || id == uuid.Nil || id.String() != r.URL.Query().Get("session") {
					data.Message = "Enter a valid session ID."
					renderProject(w, 400, data)
					return
				}
				data.SessionID = id.String()
				if workspaces {
					data.WorkspaceURL = "/v1/projects/" + data.Project + "/workspaces/" + data.SessionID
				}
				if data.Project == checkpointHistory.Project {
					data.ShowCheckpoints = true
					result, err := checkpointHistory.History(r.Context(), data.Project, id, r.URL.Query().Get("checkpointCursor"))
					if errors.Is(err, project.ErrDenied) || project.IsInvalidPage(err) {
						projectError(w, data, err)
						return
					}
					if err != nil {
						data.CheckpointMessage = "Checkpoint history is temporarily unavailable."
					} else {
						data.Checkpoints = result
						if result.Next != "" {
							q := url.Values{"session": {data.SessionID}, "checkpointCursor": {result.Next}}
							data.CheckpointNext = "?" + q.Encode()
						}
					}
				}
			} else {
				status := 200
				if workspaces {
					data.WorkspaceDirectory = true
					q := url.Values{}
					if r.URL.Query().Has("workspaceCursor") {
						q["cursor"] = r.URL.Query()["workspaceCursor"]
					}
					if r.URL.Query().Has("workspaceLimit") {
						q["limit"] = r.URL.Query()["workspaceLimit"]
					}
					result, err := agents.WorkspaceCatalog(r.Context(), data.Project, q.Encode())
					if err != nil {
						if errors.Is(err, project.ErrDenied) {
							projectError(w, data, err)
							return
						}
						data.WorkspaceMessage = "Workspace inventory is unavailable. Known-ID lookup remains available."
						if project.IsInvalidPage(err) {
							data.WorkspaceMessage = "Invalid workspace continuation. Reopen the first page."
							status = 400
						}
					} else {
						data.WorkspaceItems = result.Items
						if result.Next != "" {
							next := url.Values{}
							next.Set("workspaceCursor", result.Next)
							if q.Has("limit") {
								next.Set("workspaceLimit", q.Get("limit"))
							}
							data.WorkspaceNext = "?" + next.Encode()
						}
					}
				}
				if data.Project == runProject && runDatabase != "" {
					dir, dirStatus := readDirectory(w, r, agents.Policy, runDatabase, data.Project, "sessions", "", r.URL.Query().Get("cursor"))
					data.Directory = dir
					if dirStatus == 403 {
						projectError(w, data, project.ErrDenied)
						return
					}
					if status == 200 && dirStatus == 400 {
						status = 400
					}
				}
				renderProject(w, status, data)
				return
			}
			renderProject(w, 200, data)
		})
	}
	mux.Handle("/projects/", verifier.Authenticated(pages))
	return mux
}

func listQuery(r *http.Request) string {
	q := r.URL.Query()
	q.Del("q")
	return q.Encode()
}
func nextPage(r *http.Request, cursor string) string {
	if cursor == "" {
		return ""
	}
	q := r.URL.Query()
	q.Set("cursor", cursor)
	return "?" + q.Encode()
}
func projectError(w http.ResponseWriter, p projectPage, err error) {
	status := http.StatusServiceUnavailable
	switch {
	case errors.Is(err, project.ErrDenied):
		status = http.StatusForbidden
		p.Message = "Your account does not have access to this project."
	case apierrors.IsNotFound(err):
		status = http.StatusNotFound
		p.Message = "This agent could not be found."
	case apierrors.IsGone(err) || apierrors.IsResourceExpired(err):
		status = http.StatusGone
		p.Message = "This page has expired. Reopen the agent list."
	case project.IsInvalidPage(err):
		status = http.StatusBadRequest
		p.Message = "The page request is invalid. Reopen the agent list."
	default:
		p.Message = "Project data is temporarily unavailable."
	}
	renderProject(w, status, p)
}

// The overview is a preview of the same authorized directory, not a project-wide
// count or implied runtime success.
func recentHistory(dir retainedDirectory) retainedDirectory {
	if len(dir.Items) > 5 {
		dir.Items = dir.Items[:5]
	}
	return dir
}
