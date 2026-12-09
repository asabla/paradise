// Package runproof binds a private run receipt to one live process without sending the receipt or a bearer token to a Pod.
package runproof

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
)

type Receipt struct {
	Run     string `json:"run"`
	Session string `json:"session"`
	Key     string `json:"key"`
}
type Challenge struct {
	ObservationHash string `json:"observationHash,omitempty"`
	Project         string `json:"project"`
	Run             string `json:"run"`
	Nonce           string `json:"nonce"`
}
type Answer struct {
	MAC string `json:"mac"`
}

func Random() string {
	var b [32]byte
	rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
func validUUID(raw string) bool {
	id, err := uuid.Parse(raw)
	return err == nil && id != uuid.Nil && id.String() == raw
}
func (r Receipt) Valid() bool {
	key, err := hex.DecodeString(r.Key)
	return err == nil && len(key) == 32 && validUUID(r.Run) && validUUID(r.Session)
}
func (r Receipt) Respond(c Challenge, issuer, subject string) (Answer, error) {
	key, err := hex.DecodeString(r.Key)
	nonce, errNonce := hex.DecodeString(c.Nonce)
	if err != nil || len(key) != 32 || errNonce != nil || len(nonce) != 32 || c.Project == "" || c.Run != r.Run || !r.Valid() || issuer == "" || subject == "" {
		return Answer{}, errors.New("invalid origin challenge")
	}
	fields := []string{"paradise.run-origin/v1", c.Nonce, c.Project, r.Run, r.Session, issuer, subject}
	if c.ObservationHash != "" {
		d, err := hex.DecodeString(c.ObservationHash)
		if err != nil || len(d) != sha256.Size || hex.EncodeToString(d) != c.ObservationHash {
			return Answer{}, errors.New("invalid observation digest")
		}
		fields = append(fields, c.ObservationHash)
	}
	data, _ := json.Marshal(fields)
	mac := hmac.New(sha256.New, key)
	mac.Write(data)
	return Answer{hex.EncodeToString(mac.Sum(nil))}, nil
}
func (r Receipt) Verify(c Challenge, issuer, subject string, observed Answer) bool {
	expected, err := r.Respond(c, issuer, subject)
	return err == nil && hmac.Equal([]byte(expected.MAC), []byte(observed.MAC))
}
