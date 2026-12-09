// Command paradise-document reports a digest of the single document exposed by the workspace profile.
package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"golang.org/x/sys/unix"
	"io"
	"os"
)

func digest(dir string) (string, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", err
	}
	defer root.Close()
	// No symlink traversal, FIFO waits or caller-selected paths.
	file, err := root.OpenFile("document.txt", os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return "", err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > 65536 {
		return "", errors.New("invalid document")
	}
	h := sha256.New()
	count, err := io.Copy(h, io.LimitReader(file, 65537))
	if err != nil || count > 65536 {
		return "", errors.New("invalid document")
	}
	return fmt.Sprintf("sha256:%x", h.Sum(nil)), nil
}
func main() {
	value, err := digest("/sandbox")
	if err != nil || len(os.Args) != 1 {
		fmt.Fprintln(os.Stderr, "workspace document unavailable")
		os.Exit(1)
	}
	fmt.Println(value)
}
