// Command runtime-discovery checks the v1 discovery response of a running adapter.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"maps"
	"mime"
	"net/http"
	"net/url"
	"os"
	"time"

	runtimev1 "github.com/asabla/paradise/api/runtime/v1"
)

func profiles(d runtimev1.Description) map[string]runtimev1.Profile {
	out := make(map[string]runtimev1.Profile, len(d.Profiles))
	for _, p := range d.Profiles {
		out[p.Name] = p
	}
	return out
}

func check(ctx context.Context, address string, expected io.Reader) error {
	origin, err := url.Parse(address)
	if err != nil || (origin.Scheme != "http" && origin.Scheme != "https") || origin.Hostname() == "" || origin.User != nil || origin.RawQuery != "" || origin.Fragment != "" || (origin.Path != "" && origin.Path != "/") {
		return errors.New("supply the HTTP or HTTPS origin of the adapter")
	}
	want, err := runtimev1.Decode(expected)
	if err != nil {
		return fmt.Errorf("expected capabilities: %w", err)
	}
	client := http.Client{
		Timeout: 5 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	defer client.CloseIdleConnections()
	for _, path := range []string{"/healthz", "/readyz", runtimev1.DiscoveryPath} {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, origin.JoinPath(path).String(), nil)
		if err != nil {
			return err
		}
		resp, err := client.Do(req)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		err = checkResponse(path, resp, want)
		resp.Body.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func checkResponse(path string, resp *http.Response, want runtimev1.Description) error {
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("%s returned HTTP %d", path, resp.StatusCode)
	}
	if path != runtimev1.DiscoveryPath {
		return nil
	}
	media, _, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		return fmt.Errorf("%s requires application/json", path)
	}
	got, err := runtimev1.Decode(resp.Body)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if !maps.Equal(profiles(got), profiles(want)) {
		return fmt.Errorf("advertised profiles %+v differ from expected %+v", got.Profiles, want.Profiles)
	}
	return nil
}

func main() {
	address := flag.String("url", "", "HTTP origin of the running adapter")
	expect := flag.String("expect", "", "expected v1 capabilities JSON file")
	flag.Parse()
	if *expect == "" || *address == "" || flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	f, err := os.Open(*expect)
	if err == nil {
		err = check(context.Background(), *address, f)
		f.Close()
	}
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("Liveness, readiness and v1 discovery passed.")
}
