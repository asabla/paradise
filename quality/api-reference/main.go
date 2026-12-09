// Command api-reference renders the endpoint reference from the OpenAPI contract.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"sort"
	"strings"
)

type reference struct {
	Ref string `json:"$ref"`
}
type operation struct {
	Summary    string
	Parameters []reference
	Responses  map[string]struct {
		Ref     string `json:"$ref"`
		Content map[string]struct{ Schema reference }
	}
}
type spec struct {
	Paths      map[string]map[string]operation
	Components struct {
		Parameters map[string]struct{ Name, In, Description string }
		Responses  map[string]struct{ Description string }
	}
}

func keys[V any](m map[string]V) []string {
	k := make([]string, 0, len(m))
	for key := range m {
		k = append(k, key)
	}
	sort.Strings(k)
	return k
}
func render(in io.Reader, out io.Writer) error {
	var d spec
	if err := json.NewDecoder(in).Decode(&d); err != nil {
		return err
	}
	var b strings.Builder
	b.WriteString("# Project API reference\n\nGenerated from the [OpenAPI contract](../api/http/v1/openapi.json). Requests use a Keycloak bearer access token.\n")
	for _, path := range keys(d.Paths) {
		for _, method := range keys(d.Paths[path]) {
			op := d.Paths[path][method]
			fmt.Fprintf(&b, "\n## `%s %s`\n\n%s\n", strings.ToUpper(method), path, op.Summary)
			if len(op.Parameters) > 0 {
				b.WriteString("\n| Parameter | Location | Meaning |\n| --- | --- | --- |\n")
				for _, r := range op.Parameters {
					p, ok := d.Components.Parameters[strings.TrimPrefix(r.Ref, "#/components/parameters/")]
					if !ok {
						return fmt.Errorf("unknown parameter %s", r.Ref)
					}
					fmt.Fprintf(&b, "| `%s` | %s | %s |\n", p.Name, p.In, p.Description)
				}
			}
			b.WriteString("\n| HTTP status | Response |\n| --- | --- |\n")
			for _, code := range keys(op.Responses) {
				r := op.Responses[code]
				if code == "200" {
					body := strings.TrimPrefix(r.Content["application/json"].Schema.Ref, "#/components/schemas/")
					if body == "" {
						return fmt.Errorf("missing success response for %s", path)
					}
					fmt.Fprintf(&b, "| 200 | `%s` |\n", body)
				} else {
					resp, ok := d.Components.Responses[strings.TrimPrefix(r.Ref, "#/components/responses/")]
					if !ok {
						return fmt.Errorf("unknown response %s", r.Ref)
					}
					fmt.Fprintf(&b, "| %s | %s |\n", code, resp.Description)
				}
			}
		}
	}
	_, err := io.WriteString(out, b.String())
	return err
}
func main() {
	if err := render(os.Stdin, os.Stdout); err != nil {
		log.Fatal(err)
	}
}
