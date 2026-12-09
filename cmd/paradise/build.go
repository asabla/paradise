package main

import (
	"errors"
	"flag"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/asabla/paradise/internal/devclient"
)

var imageID = regexp.MustCompile("^sha256:[0-9a-f]{64}$")

// Build from the developer's explicitly selected local Docker context. The
// builder's diagnostics go to stderr, leaving a single receipt on stdout.
func buildAgent(args []string, out io.Writer) error {
	flags := flag.NewFlagSet("build", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	framework := flags.String("framework", "", "starter framework")
	receiptFile := flags.String("receipt", "", "new JSON file for the local build result")
	tag := flags.String("tag", "", "local image name and tag")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if _, ok := starterProfiles[*framework]; !ok || flags.NArg() != 1 || *tag == "" || strings.HasPrefix(*tag, "-") || strings.ContainsAny(*tag, " \t\r\n@") {
		return errors.New("usage: paradise build --framework FRAMEWORK --tag IMAGE:TAG DIRECTORY")
	}
	directory, err := filepath.Abs(flags.Arg(0))
	if err != nil {
		return err
	}
	stat, err := os.Stat(filepath.Join(directory, "Dockerfile"))
	if err != nil || !stat.Mode().IsRegular() {
		return errors.New("the selected build directory must contain a Dockerfile")
	}
	tmp, err := os.MkdirTemp("", "paradise-build-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	receipt := filepath.Join(tmp, "image-id")
	params := []string{"build", "--iidfile", receipt, "--tag", *tag, "--build-arg", "FRAMEWORK=" + *framework}
	switch *framework {
	case "openai-python", "pydantic":
		params = append(params, "--build-arg", "PYTHON_BASE=python:3.15-slim-bookworm@sha256:703fe652e2a2e47adbeaad9e7513221004a80f013c7c2e01a5ddccf2854c43cc")
	case "microsoft-python", "google-adk", "langgraph", "deep-agents":
		params = append(params, "--build-arg", "PYTHON_BASE=python:3.15.2-slim-trixie@sha256:08a4c22c92b79ec821a7ad49768480039ee5b7accac3955228e75366e30abc8e")
	}
	var receiptOutput *os.File
	if *receiptFile != "" {
		// Reserve the requested name before running Docker. Never replace a
		// developer file or follow a destination symlink.
		receiptOutput, err = os.OpenFile(*receiptFile, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		defer receiptOutput.Close()
	}
	record := func(status, id string) error {
		if receiptOutput == nil {
			return nil
		}
		result := map[string]string{"schema": "paradise.build/v1", "status": status, "framework": *framework, "tag": *tag}
		if id != "" {
			result["imageID"] = id
		}
		if err := writeJSON(receiptOutput, result); err != nil {
			return err
		}
		return receiptOutput.Sync()
	}
	cmd := exec.Command("docker", append(params, directory)...)
	cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
	if err := cmd.Run(); err != nil {
		if err := record("failed", ""); err != nil {
			return err
		}
		return &devclient.Error{Code: "build_failed", Message: "Docker could not build the selected local project", Exit: 5}
	}
	raw, err := devclient.ReadFile(receipt, 128)
	id := strings.TrimSpace(string(raw))
	if err != nil || !imageID.MatchString(id) {
		if err := record("failed", ""); err != nil {
			return err
		}
		return &devclient.Error{Code: "build_failed", Message: "Docker returned an invalid image ID", Exit: 5}
	}
	if err := record("built", id); err != nil {
		return err
	}
	return writeJSON(out, map[string]string{"framework": *framework, "tag": *tag, "imageID": id})
}
