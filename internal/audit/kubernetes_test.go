package audit

import (
	"strings"
	"testing"
)

func TestKubernetesAuditInput(t *testing.T) {
	src, err := ParseSource(strings.NewReader(`{"cluster":"fixture","namespaces":{"ns":"alpha"},"policyNames":["settings"]}`))
	if err != nil {
		t.Fatal(err)
	}
	line := `{"apiVersion":"audit.k8s.io/v1","kind":"Event","level":"Metadata","auditID":"768e0888-96aa-4cae-91fa-62ece430877e","stageTimestamp":"2026-10-10T12:00:00Z","stage":"ResponseComplete","user":{"username":"alice"},"verb":"get","objectRef":{"resource":"secrets","namespace":"ns","name":"fixture"},"responseStatus":{"code":403}}`
	row, err := src.decode([]byte(line))
	if err != nil || row == nil || row.result != "denied" || row.project != "alpha" {
		t.Fatalf("incorrect metadata projection: %v", err)
	}
	for _, bad := range []string{strings.Replace(line, "Metadata", "RequestResponse", 1), strings.Replace(line, `"responseStatus"`, `"responseObject":{"data":"private"},"responseStatus"`, 1)} {
		if _, err = src.decode([]byte(bad)); err == nil {
			t.Fatal("body-bearing input accepted")
		}
	}
}
