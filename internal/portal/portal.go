// Package portal serves the public developer reference views.
package portal

import (
	"embed"
	"encoding/json"
	"html/template"
	"log"
	"net/http"

	"github.com/asabla/paradise/design"
	"github.com/asabla/paradise/internal/contract"
)

//go:embed static
var assets embed.FS

func page(section, title string) http.HandlerFunc {
	shell := template.Must(template.ParseFS(assets, "static/shell.html", "static/"+section+".html"))
	data := struct{ Section, Title, Version string }{section, title, contract.APIVersion}
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := shell.Execute(w, data); err != nil {
			log.Printf("render portal page: %v", err)
		}
	}
}

// Handler exposes reference data available in the local CLI.
func Handler() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /{$}", http.RedirectHandler("/frameworks", http.StatusFound))
	mux.HandleFunc("GET /frameworks", page("frameworks", "Framework profiles"))
	mux.HandleFunc("GET /contract", page("contract", "Deployment contract"))
	mux.HandleFunc("GET /catalog/frameworks.json", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(contract.Frameworks())
	})
	mux.Handle("GET /design/", http.StripPrefix("/design/", http.FileServerFS(design.Assets)))
	for _, path := range []string{"shell.css", "shell.js"} {
		mux.HandleFunc("GET /static/"+path, func(w http.ResponseWriter, r *http.Request) {
			http.ServeFileFS(w, r, assets, "static/"+path)
		})
	}
	return mux
}
