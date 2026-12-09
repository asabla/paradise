package runtimehost

import (
	"github.com/asabla/paradise/internal/project"
	"github.com/asabla/paradise/internal/runproof"
	"net/http"
)

func (r *record) proof() runproof.Receipt {
	session := r.Session
	if session == "" {
		session = r.ID
	}
	return runproof.Receipt{Run: r.ID, Session: session, Key: r.originKey}
}
func (h host) receipt(w http.ResponseWriter, r *http.Request) {
	caller, ok := h.caller(w, r, project.Run)
	if !ok {
		return
	}
	h.engine.mu.Lock()
	rec, err := h.engine.lookup(caller, r.PathValue("id"), true)
	var receipt runproof.Receipt
	if err == nil {
		receipt = rec.proof()
	}
	h.engine.mu.Unlock()
	if err != nil {
		runError(w, err)
		return
	}
	respond(w, 200, receipt)
}
func (h host) origin(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	var c runproof.Challenge
	if !body(w, r, &c) {
		return
	}
	// An unknown run returns a random answer of the same shape. Only the authenticated owner has the key to check it.
	answer := runproof.Answer{MAC: runproof.Random()}
	h.engine.mu.Lock()
	rec, err := h.engine.lookup(scope{project: c.Project}, c.Run, false)
	if err == nil && c.ObservationHash != "" {
		observed, e := rec.observation()
		if e != nil || observed.Digest() != c.ObservationHash {
			err = errTransition
		}
	}
	if err == nil {
		if result, err := rec.proof().Respond(c, rec.owner.principal.Issuer, rec.owner.principal.Subject); err == nil {
			answer = result
		}
	}
	h.engine.mu.Unlock()
	respond(w, 200, answer)
}
