package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"time"

	"github.com/asabla/paradise/internal/devclient"
	"github.com/google/uuid"
	"k8s.io/apimachinery/pkg/util/validation"
)

func remote(args []string, out io.Writer) error {
	cmd := args[0]
	f := flag.NewFlagSet(cmd, flag.ContinueOnError)
	f.SetOutput(io.Discard)
	file := f.String("config", os.Getenv("PARADISE_CONFIG"), "developer context file")
	name := f.String("context", os.Getenv("PARADISE_CONTEXT"), "context name")
	project := f.String("project", "", "override the context project")
	var input, profile, session, cursor string
	var limit int
	var after uint64
	switch cmd {
	case "agents":
		f.IntVar(&limit, "limit", 0, "page size")
		f.StringVar(&cursor, "cursor", "", "cursor from a previous page")
	case "invoke":
		f.StringVar(&input, "input", "", "file containing JSON input")
		f.StringVar(&profile, "profile", "service", "service, job or session")
		f.StringVar(&session, "session", "", "existing session UUID")
	case "events":
		f.Uint64Var(&after, "after", 0, "last received sequence")
	}
	if err := f.Parse(args[1:]); err != nil {
		return err
	}
	c, err := devclient.Load(*file, *name)
	if err != nil {
		return err
	}
	if *project == "" {
		*project = c.Project
	}
	if len(validation.IsDNS1123Label(*project)) != 0 {
		return errors.New("a valid project is required")
	}
	endpoint := c.API
	method := http.MethodGet
	query := url.Values{}
	route := "/v1/projects/" + *project + "/agents"
	var body []byte
	params := f.Args()
	validID := func(s string) bool { u, e := uuid.Parse(s); return e == nil && u != uuid.Nil && u.String() == s }
	if cmd == "agents" {
		if len(params) != 0 || limit < 0 || limit > 100 {
			return errors.New("usage: paradise agents [--limit 1..100] [--cursor CURSOR]")
		}
		if limit > 0 {
			query.Set("limit", strconv.Itoa(limit))
		}
		if cursor != "" {
			query.Set("cursor", cursor)
		}
	} else {
		if len(params) == 0 || len(validation.IsDNS1123Label(params[0])) != 0 {
			return errors.New("an Agent name is required")
		}
		agent := params[0]
		switch cmd {
		case "status", "releases", "revisions":
			if len(params) != 1 {
				return errors.New("one Agent name required")
			}
			route += "/" + agent + "/" + cmd
		default:
			endpoint = c.Runtimes[*project][agent]
			if endpoint.URL == "" {
				return errors.New("configure an explicit runtime for this project and Agent")
			}
			route = "/runtime/v1/projects/" + *project + "/runs"
			if cmd == "invoke" {
				if len(params) != 1 || input == "" || (profile != "service" && profile != "job" && profile != "session") || (session != "" && (profile != "session" || !validID(session))) {
					return errors.New("usage: paradise invoke --input FILE [--profile PROFILE] [--session UUID] AGENT")
				}
				value, err := devclient.ReadFile(input, 64<<10)
				if err != nil || !json.Valid(value) {
					return errors.New("invalid invocation input file")
				}
				body, err = json.Marshal(struct {
					Profile string          `json:"profile"`
					Session string          `json:"session,omitempty"`
					Input   json.RawMessage `json:"input"`
				}{profile, session, value})
				if err != nil || len(body) > 64<<10 {
					return errors.New("invocation exceeds runtime limit")
				}
				method = http.MethodPost
			} else {
				if len(params) != 2 || !validID(params[1]) {
					return errors.New("provide an Agent name and canonical run UUID")
				}
				route += "/" + params[1]
				if cmd == "cancel" {
					route += "/cancel"
					method = http.MethodPost
				}
				if cmd == "events" {
					route += "/events"
					query.Set("after", strconv.FormatUint(after, 10))
				}
			}
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	res, err := devclient.Call(ctx, endpoint, method, route, query, body)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if cmd == "events" {
		return devclient.Events(out, res, after)
	}
	return devclient.JSON(out, res)
}
