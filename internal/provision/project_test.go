package provision

import (
	"strings"
	"testing"
)

func TestExplicitQuota(t *testing.T) {
	for _, raw := range []string{`{}`, `{"pods":"-1"}`, `{"pods":"1","pods":"2"}`, `{"pods":"not-a-quantity"}`} {
		if _, err := ReadQuota(strings.NewReader(raw)); err == nil {
			t.Errorf("accepted %s", raw)
		}
	}
	hard, err := ReadQuota(strings.NewReader(`{"persistentvolumeclaims":"0","requests.memory":"1Gi"}`))
	if err != nil || len(hard) != 2 {
		t.Fatalf("explicit quota: %v, %v", hard, err)
	}
}
