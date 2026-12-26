package projectdb

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"

	"github.com/asabla/paradise/internal/identity"
)

// RuntimeHistoryOwnerKey gives a project-local history index a stable owner
// reference without retaining identity claims in checkpoint metadata.
func RuntimeHistoryOwnerKey(owner identity.Principal) string {
	data, _ := json.Marshal([]string{owner.Issuer, owner.Subject})
	return fmt.Sprintf("%x", sha256.Sum256(data))
}
