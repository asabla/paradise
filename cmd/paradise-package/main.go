// Command paradise-package wraps a static Linux executable in a reproducible OCI image layout.
package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	_ "crypto/sha256" // register SHA-256 for OCI content digests
	"debug/elf"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"

	runtimev1 "github.com/asabla/paradise/api/runtime/v1"
	"github.com/opencontainers/go-digest"
	"github.com/opencontainers/image-spec/specs-go"
	v1 "github.com/opencontainers/image-spec/specs-go/v1"
	"oras.land/oras-go/v2/content"
	"oras.land/oras-go/v2/content/oci"
)

func packageImage(binary, profiles, out string) (v1.Descriptor, error) {
	var empty v1.Descriptor
	in, err := os.Open(binary)
	if err != nil {
		return empty, err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return empty, err
	}
	if !info.Mode().IsRegular() || info.Size() < 1 || info.Size() > 256<<20 {
		return empty, errors.New("expected a regular executable of at most 256 MiB")
	}
	e, err := elf.NewFile(in)
	if err != nil {
		return empty, err
	}
	arch := map[elf.Machine]string{elf.EM_X86_64: "amd64", elf.EM_AARCH64: "arm64"}[e.Machine]
	if (e.OSABI != elf.ELFOSABI_NONE && e.OSABI != elf.ELFOSABI_LINUX) || e.Class != elf.ELFCLASS64 || e.Data != elf.ELFDATA2LSB || arch == "" || (e.Type != elf.ET_EXEC && e.Type != elf.ET_DYN) {
		return empty, errors.New("unsupported executable format")
	}
	for _, p := range e.Progs {
		if p.Type == elf.PT_INTERP {
			return empty, errors.New("image requires a statically linked executable")
		}
	}
	f, err := os.Open(profiles)
	if err != nil {
		return empty, err
	}
	defer f.Close()
	desc, err := runtimev1.Decode(f)
	if err != nil {
		return empty, err
	}
	declaration, err := json.Marshal(desc)
	if err != nil {
		return empty, err
	}
	if err = os.Mkdir(out, 0755); err != nil {
		return empty, err
	}
	done := false
	defer func() {
		if !done {
			_ = os.RemoveAll(out)
		}
	}()
	store, err := oci.New(out)
	if err != nil {
		return empty, err
	}
	ctx := context.Background()
	layer, err := os.CreateTemp("", "paradise-layer-*")
	if err != nil {
		return empty, err
	}
	defer os.Remove(layer.Name())
	defer layer.Close()
	blob, diff := digest.SHA256.Digester(), digest.SHA256.Digester()
	gz := gzip.NewWriter(io.MultiWriter(layer, blob.Hash()))
	tw := tar.NewWriter(io.MultiWriter(gz, diff.Hash()))
	if err = tw.WriteHeader(&tar.Header{Name: "agent", Mode: 0555, Size: info.Size(), Format: tar.FormatUSTAR}); err != nil {
		return empty, err
	}
	if _, err = io.CopyN(tw, in, info.Size()); err != nil {
		return empty, err
	}
	if err = tw.Close(); err != nil {
		return empty, err
	}
	if err = gz.Close(); err != nil {
		return empty, err
	}
	size, err := layer.Seek(0, io.SeekCurrent)
	if err != nil {
		return empty, err
	}
	if _, err = layer.Seek(0, io.SeekStart); err != nil {
		return empty, err
	}
	layerDesc := v1.Descriptor{MediaType: v1.MediaTypeImageLayerGzip, Digest: blob.Digest(), Size: size}
	if err = store.Push(ctx, layerDesc, layer); err != nil {
		return empty, err
	}
	push := func(media string, value any) (v1.Descriptor, error) {
		raw, err := json.Marshal(value)
		if err != nil {
			return empty, err
		}
		d := content.NewDescriptorFromBytes(media, raw)
		return d, store.Push(ctx, d, bytes.NewReader(raw))
	}
	cfg, err := push(v1.MediaTypeImageConfig, v1.Image{Platform: v1.Platform{OS: "linux", Architecture: arch}, Config: v1.ImageConfig{User: "10001:10001", Entrypoint: []string{"/agent"}, Env: []string{"PORT=8080"}, Labels: map[string]string{"dev.paradise.runtime.declaration": string(declaration)}}, RootFS: v1.RootFS{Type: "layers", DiffIDs: []digest.Digest{diff.Digest()}}})
	if err != nil {
		return empty, err
	}
	manifest, err := push(v1.MediaTypeImageManifest, v1.Manifest{Versioned: specs.Versioned{SchemaVersion: 2}, MediaType: v1.MediaTypeImageManifest, Config: cfg, Layers: []v1.Descriptor{layerDesc}})
	if err != nil {
		return empty, err
	}
	if err = store.Tag(ctx, manifest, "worker"); err != nil {
		return empty, err
	}
	done = true
	return manifest, nil
}
func main() {
	binary := flag.String("binary", "", "static Linux executable")
	profiles := flag.String("capabilities", "", "expected runtime v1 discovery document")
	out := flag.String("output", "", "new OCI layout directory")
	flag.Parse()
	if *binary == "" || *profiles == "" || *out == "" || flag.NArg() != 0 {
		log.Fatal("expected --binary FILE --capabilities JSON --output NEW_DIRECTORY")
	}
	m, err := packageImage(*binary, *profiles, *out)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(m.Digest)
}
