package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/asabla/paradise/internal/contract"
)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "paradise:", err)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer) error {
	if len(args) == 0 {
		return errors.New("usage: paradise frameworks | validate MANIFEST | render --namespace NAMESPACE MANIFEST")
	}
	if args[0] == "frameworks" && len(args) == 1 {
		return writeJSON(out, contract.Frameworks())
	}
	var file, namespace string
	switch args[0] {
	case "validate":
		if len(args) != 2 {
			return errors.New("usage: paradise validate MANIFEST")
		}
		file = args[1]
	case "render":
		flags := flag.NewFlagSet("render", flag.ContinueOnError)
		flags.SetOutput(io.Discard)
		flags.StringVar(&namespace, "namespace", "", "operator-provisioned namespace")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if namespace == "" || flags.NArg() != 1 {
			return errors.New("usage: paradise render --namespace NAMESPACE MANIFEST")
		}
		file = flags.Arg(0)
	default:
		return fmt.Errorf("unknown or invalid command %q", args[0])
	}
	input, err := os.Open(file)
	if err != nil {
		return err
	}
	defer input.Close()
	manifest, err := contract.Parse(input)
	if err != nil {
		return err
	}
	if args[0] == "validate" {
		_, err := fmt.Fprintf(out, "Valid agent: %s\n", manifest.Metadata.Name)
		return err
	}
	list, err := contract.Render(manifest, namespace)
	if err != nil {
		return err
	}
	return writeJSON(out, list)
}

func writeJSON(out io.Writer, value any) error {
	encoder := json.NewEncoder(out)
	encoder.SetIndent("", "  ")
	return encoder.Encode(value)
}
