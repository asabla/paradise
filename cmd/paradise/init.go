package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/asabla/paradise/examples"
	"github.com/asabla/paradise/internal/contract"
)

// Profile names are the Agent CRD values. The two BYOC workflows use custom.
var starterProfiles = map[string]string{
	"claude-agent-sdk":  "claude-agent-sdk",
	"crewai":            "custom",
	"custom":            "custom",
	"deep-agents":       "deep-agents",
	"eve":               "eve",
	"google-adk":        "google-adk",
	"langgraph":         "langgraph",
	"llamaindex":        "custom",
	"microsoft-dotnet":  "microsoft-agent-framework",
	"microsoft-python":  "microsoft-agent-framework",
	"openai-python":     "openai-agents",
	"openai-typescript": "openai-agents",
	"pydantic":          "pydantic-ai",
	"vercel":            "ai-sdk",
}

func initAgent(args []string, out io.Writer) error {
	flags := flag.NewFlagSet("init", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	framework := flags.String("framework", "", "starter framework")
	name := flags.String("name", "", "Agent name")
	hostImage := flags.String("host-image", "", "immutable trusted framework host image for the Claude worker")
	image := flags.String("image", "", "optional immutable image reference")
	if err := flags.Parse(args); err != nil {
		return err
	}
	profile, ok := starterProfiles[*framework]
	if !ok || !contract.ValidName(*name) || flags.NArg() != 1 {
		return fmt.Errorf("usage: paradise init --framework %s --name AGENT [--image DIGEST_REF] NEW_DIRECTORY", strings.Join(slices.Sorted(maps.Keys(starterProfiles)), "|"))
	}
	if *image != "" && !contract.ValidImage(*image) {
		return errors.New("image must include its registry, repository and digest")
	}
	if *hostImage != "" && (*framework != "claude-agent-sdk" || !contract.ValidImage(*hostImage)) {
		return errors.New("--host-image requires the Claude starter and a digest-pinned framework host")
	}
	files := map[string]string{}
	add := func(dir string, names ...string) {
		for _, file := range names {
			files[file] = path.Join(dir, file)
		}
	}
	src := "framework-workers"
	switch *framework {
	case "eve":
		dir := path.Join(src, "eve")
		add(dir, "Dockerfile", "start.mjs", "package.json", "package-lock.json")
		if err := fs.WalkDir(examples.Starters, path.Join(dir, "agent"), func(source string, entry fs.DirEntry, err error) error {
			if err == nil && !entry.IsDir() {
				files[strings.TrimPrefix(source, dir+"/")] = source
			}
			return err
		}); err != nil {
			return err
		}
	case "claude-agent-sdk":
		add(path.Join(src, "claude"), "Dockerfile", "application.mjs", "worker.mjs", "package.json", "package-lock.json")
	case "custom":
		add("reference-agent", "main.go", "health_test.go", "Dockerfile", "capabilities.json")
	case "microsoft-dotnet":
		add(src, "capabilities.json", ".dockerignore")
		files["Dockerfile"] = path.Join(src, *framework, "Dockerfile")
		for _, file := range []string{"Worker.csproj", "packages.lock.json", "Program.cs", "ProjectModel.cs"} {
			rel := path.Join(*framework, file)
			files[rel] = path.Join(src, rel)
		}
	case "vercel", "openai-typescript":
		add(src, "capabilities.json", ".dockerignore", "node-host.ts", "model-gateway.ts")
		files["Dockerfile"] = path.Join(src, "vercel", "Dockerfile")
		for _, file := range []string{"application.ts", "package.json", "package-lock.json"} {
			rel := path.Join(*framework, file)
			files[rel] = path.Join(src, rel)
		}
	default:
		add(src, "capabilities.json", ".dockerignore", "Dockerfile", "worker.py", "start.py", "model_gateway.py")
		for _, file := range []string{"application.py", "requirements.in", "requirements.txt"} {
			rel := path.Join(*framework, file)
			files[rel] = path.Join(src, rel)
		}
	}
	manifest := contract.Manifest{APIVersion: contract.APIVersion, Kind: "Agent",
		Metadata: contract.Metadata{Name: *name},
		Spec: contract.Spec{Framework: profile, Image: *image, Replicas: 1, Port: 8081,
			Resources: contract.Resources{CPUMillicores: 500, MemoryMiB: 1024}}}
	if *framework == "custom" {
		manifest.Spec.Port = 8080
	}
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	dest := flags.Arg(0)
	if err := os.Mkdir(dest, 0755); err != nil {
		return fmt.Errorf("create new project directory: %w", err)
	}
	// The directory was exclusively created. Remove only files created by init
	// on a partial failure, leaving any unrelated entries intact.
	created := []string{dest}
	done := false
	defer func() {
		if !done {
			for i := len(created) - 1; i >= 0; i-- {
				_ = os.Remove(created[i])
			}
		}
	}()
	write := func(name string, content []byte) error {
		p := filepath.Join(dest, filepath.FromSlash(name))
		dir := dest
		for _, segment := range strings.Split(path.Dir(name), "/") {
			if segment == "." {
				continue
			}
			dir = filepath.Join(dir, segment)
			if err := os.Mkdir(dir, 0755); err == nil {
				created = append(created, dir)
			} else if !errors.Is(err, os.ErrExist) {
				return err
			} else if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
				return fmt.Errorf("invalid starter directory %s", dir)
			}
		}
		file, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
		if err != nil {
			return err
		}
		created = append(created, p)
		_, err = file.Write(content)
		return errors.Join(err, file.Close())
	}
	for name, source := range files {
		content, err := examples.Starters.ReadFile(source)
		if err != nil {
			return err
		}
		if err := write(name, content); err != nil {
			return err
		}
	}
	if *framework == "custom" {
		if err := write("go.mod", []byte("module example.invalid/agents/"+*name+"\n\ngo 1.27.5\n")); err != nil {
			return err
		}
	}
	manifestName := "agent.json"
	data = append(data, '\n')
	if *framework == "claude-agent-sdk" || *framework == "eve" {
		manifestName = "deployment.yaml"
		templateDir := *framework
		if templateDir == "claude-agent-sdk" {
			templateDir = "claude"
		}
		template, err := examples.Starters.ReadFile(path.Join(src, templateDir, "workload.yaml.tmpl"))
		if err != nil {
			return err
		}
		data = []byte(strings.NewReplacer("WORKLOAD_NAME", *name, "WORKER_IMAGE", *image, "HOST_IMAGE", *hostImage).Replace(string(template)))
	}
	if err := write(manifestName, data); err != nil {
		return err
	}
	done = true
	return writeJSON(out, map[string]string{"directory": dest, "framework": *framework, "manifest": filepath.Join(dest, manifestName)})
}
