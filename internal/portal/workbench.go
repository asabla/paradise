package portal

import (
	"errors"
	"io"
	"os"

	"k8s.io/apimachinery/pkg/util/validation"
	strict "sigs.k8s.io/json"
)

// Workbenches advertises only site-configured same-origin runtime gateway routes.
// The gateway, not the project API, obtains the token for the runtime audience.
type Workbenches struct{ projects map[string]map[string]bool }

func OpenWorkbenches(path string) (*Workbenches, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, errors.New("cannot read workbench map")
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, (1<<20)+1))
	if err != nil || len(raw) > 1<<20 {
		return nil, errors.New("invalid workbench map")
	}
	var doc struct {
		Projects map[string][]string `json:"projects"`
	}
	if problems, e := strict.UnmarshalStrict(raw, &doc); e != nil || len(problems) > 0 || doc.Projects == nil {
		return nil, errors.New("invalid workbench map")
	}
	w := &Workbenches{projects: map[string]map[string]bool{}}
	for project, names := range doc.Projects {
		if len(validation.IsDNS1123Label(project)) != 0 {
			return nil, errors.New("invalid workbench project")
		}
		w.projects[project] = map[string]bool{}
		for _, name := range names {
			if len(validation.IsDNS1123Label(name)) != 0 || w.projects[project][name] {
				return nil, errors.New("invalid or duplicate workbench Agent")
			}
			w.projects[project][name] = true
		}
	}
	return w, nil
}
func (w *Workbenches) Path(project, agent string) string {
	if w == nil || !w.projects[project][agent] {
		return ""
	}
	return "/workbench/runtime/" + project + "/" + agent
}
