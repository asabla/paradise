package project

import (
	"context"
	"encoding/base64"
	"errors"
	"net/url"
	"strconv"
	"strings"

	agents "github.com/asabla/paradise/api/v1alpha1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

var errInvalidPage = errors.New("invalid catalog page")

type catalogEntry struct {
	Name               string `json:"name"`
	UID                string `json:"uid"`
	Framework          string `json:"framework"`
	Generation         int64  `json:"generation"`
	ObservedGeneration int64  `json:"observedGeneration"`
	Ready              *bool  `json:"ready"`
}
type catalogPage struct {
	Items []catalogEntry `json:"items"`
	Next  string         `json:"next,omitempty"`
}

func entry(a *agents.Agent) catalogEntry {
	e := catalogEntry{Name: a.Name, UID: string(a.UID), Framework: a.Spec.Framework, Generation: a.Generation, ObservedGeneration: a.Status.ObservedGeneration}
	c := meta.FindStatusCondition(a.Status.Conditions, "Ready")
	if a.DeletionTimestamp == nil && a.Generation > 0 && a.Status.ObservedGeneration == a.Generation && c != nil && c.ObservedGeneration == a.Generation {
		switch c.Status {
		case metav1.ConditionTrue, metav1.ConditionFalse:
			ready := c.Status == metav1.ConditionTrue
			e.Ready = &ready
		}
	}
	return e
}

func (s Agents) Catalog(ctx context.Context, project, rawQuery string) (catalogPage, error) {
	// Both fields exposed by the catalog are covered by the same approved read roles.
	ns, err := s.Policy.Authorize(ctx, project, ReadDefinition)
	if err != nil {
		return catalogPage{}, err
	}
	scope := project + "\x00" + ns + "\x00"
	opts, err := pageOptions(ns, scope, rawQuery)
	if err != nil {
		return catalogPage{}, err
	}
	var list agents.AgentList
	if err := s.Reader.List(ctx, &list, &opts); err != nil {
		return catalogPage{}, err
	}
	page := catalogPage{Items: make([]catalogEntry, 0, len(list.Items))}
	for i := range list.Items {
		page.Items = append(page.Items, entry(&list.Items[i]))
	}
	if list.Continue != "" {
		page.Next = base64.RawURLEncoding.EncodeToString([]byte(scope + list.Continue))
	}
	return page, nil
}

func pageOptions(namespace, scope, rawQuery string) (client.ListOptions, error) {
	query, err := url.ParseQuery(rawQuery)
	if err != nil {
		return client.ListOptions{}, errInvalidPage
	}
	for key, values := range query {
		if (key != "limit" && key != "cursor") || len(values) != 1 {
			return client.ListOptions{}, errInvalidPage
		}
	}
	limit := int64(25)
	if query.Has("limit") {
		limit, err = strconv.ParseInt(query.Get("limit"), 10, 32)
		if err != nil || limit < 1 || limit > 100 {
			return client.ListOptions{}, errInvalidPage
		}
	}
	opts := client.ListOptions{Namespace: namespace, Limit: limit}
	if query.Has("cursor") {
		token := query.Get("cursor")
		if len(token) > 8192 {
			return client.ListOptions{}, errInvalidPage
		}
		raw, err := base64.RawURLEncoding.DecodeString(token)
		if err != nil || !strings.HasPrefix(string(raw), scope) || len(raw) <= len(scope) {
			return client.ListOptions{}, errInvalidPage
		}
		opts.Continue = string(raw[len(scope):])
	}
	return opts, nil
}

// IsInvalidPage reports a malformed or out-of-scope continuation.
func IsInvalidPage(err error) bool { return errors.Is(err, errInvalidPage) }

func (e catalogEntry) Readiness() string {
	if e.Ready == nil {
		return "Awaiting status"
	}
	if *e.Ready {
		return "Ready"
	}
	return "Not ready"
}
