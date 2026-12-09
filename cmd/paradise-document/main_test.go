package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

func TestBoundedDocument(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "document.txt")
	for _, mode := range []string{"missing", "link", "fifo", "oversize", "regular"} {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		var err error
		switch mode {
		case "link":
			err = os.Symlink("/dev/null", path)
		case "fifo":
			err = unix.Mkfifo(path, 0600)
		case "oversize":
			err = os.WriteFile(path, []byte(strings.Repeat("x", 65537)), 0600)
		case "regular":
			err = os.WriteFile(path, []byte("hello"), 0600)
		}
		if err != nil {
			t.Fatal(err)
		}
		got, err := digest(dir)
		if mode == "regular" {
			if err != nil || got != "sha256:2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824" {
				t.Fatal(got, err)
			}
		} else if err == nil {
			t.Fatalf("accepted %s", mode)
		}
	}
}
