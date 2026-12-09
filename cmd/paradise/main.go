package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	evaluation "github.com/asabla/paradise/api/evaluation/v1"
	"github.com/asabla/paradise/internal/contract"
	"github.com/asabla/paradise/internal/credential"
	"github.com/asabla/paradise/internal/devclient"
)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		var remoteErr *devclient.Error
		if errors.As(err, &remoteErr) {
			_ = json.NewEncoder(os.Stderr).Encode(remoteErr)
			os.Exit(remoteErr.Exit)
		}
		fmt.Fprintln(os.Stderr, "paradise:", err)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer) error {
	if len(args) == 0 {
		return errors.New("usage: paradise init --framework FRAMEWORK --name NAME NEW_DIRECTORY | build | deploy | agents | status | releases | revisions | rollback | invoke | run | events | logs | trace | evaluation | cancel | completion bash | eval-inputs BUNDLE | eval-replay BUNDLE OBSERVATIONS | frameworks | validate MANIFEST | render --namespace NAMESPACE MANIFEST | render-job --namespace NAMESPACE --name JOB --timeout-seconds N MANIFEST | render-session --namespace NAMESPACE --session UUID --timeout-seconds N MANIFEST | render-credential-grant GRANT | provision-project --project NAME --project-policy FILE --issuer URL --quota FILE")
	}
	if args[0] == "completion" && len(args) == 2 && args[1] == "bash" {
		_, err := fmt.Fprintln(out, "complete -W 'init build deploy agents status releases revisions rollback invoke run events logs trace evaluation cancel completion eval-inputs eval-replay frameworks validate render render-job render-session render-credential-grant provision-project' paradise")
		return err
	}
	var commandErr error
	switch args[0] {
	case "init":
		commandErr = initAgent(args[1:], out)
	case "build":
		commandErr = buildAgent(args[1:], out)
	case "deploy", "agents", "status", "releases", "revisions", "rollback", "invoke", "run", "cancel", "events", "logs", "trace", "evaluation":
		commandErr = remote(args, out)
	default:
		return local(args, out)
	}
	var classified *devclient.Error
	if commandErr != nil && !errors.As(commandErr, &classified) {
		return &devclient.Error{Code: "invalid_arguments", Message: commandErr.Error(), Exit: 2}
	}
	return commandErr
}

func local(args []string, out io.Writer) error {
	if args[0] == "render-credential-grant" && len(args) == 2 {
		data, err := os.ReadFile(args[1])
		if err != nil {
			return err
		}
		grant, err := credential.Parse(data)
		if err != nil {
			return err
		}
		return writeJSON(out, grant.Policy())
	}
	if args[0] == "provision-project" {
		return provisionProject(args[1:], out)
	}
	if args[0] == "eval-replay" {
		if len(args) != 3 {
			return errors.New("usage: paradise eval-replay BUNDLE OBSERVATIONS")
		}
		bundle, err := os.Open(args[1])
		if err != nil {
			return err
		}
		defer bundle.Close()
		obs, err := os.Open(args[2])
		if err != nil {
			return err
		}
		defer obs.Close()
		result, err := evaluation.Replay(bundle, obs)
		if err != nil {
			return err
		}
		return writeJSON(out, result)
	}
	if args[0] == "eval-inputs" {
		if len(args) != 2 {
			return errors.New("usage: paradise eval-inputs BUNDLE")
		}
		f, err := os.Open(args[1])
		if err != nil {
			return err
		}
		defer f.Close()
		receipt, err := evaluation.Inspect(f)
		if err != nil {
			return err
		}
		return writeJSON(out, receipt)
	}
	if args[0] == "frameworks" && len(args) == 1 {
		return writeJSON(out, contract.Frameworks())
	}
	var file, namespace, jobName, session string
	var deadline int64
	switch args[0] {
	case "validate":
		if len(args) != 2 {
			return errors.New("usage: paradise validate MANIFEST")
		}
		file = args[1]
	case "render", "render-job", "render-session":
		flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
		flags.SetOutput(io.Discard)
		flags.StringVar(&namespace, "namespace", "", "operator-provisioned namespace")
		if args[0] == "render-job" {
			flags.StringVar(&jobName, "name", "", "unique name of this job invocation")
		}
		if args[0] == "render-session" {
			flags.StringVar(&session, "session", "", "allocated session UUID")
		}
		if args[0] != "render" {
			flags.Int64Var(&deadline, "timeout-seconds", 0, "wall-clock deadline for this job")
		}
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if namespace == "" || flags.NArg() != 1 {
			return fmt.Errorf("%s requires --namespace and one manifest", args[0])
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
	if args[0] == "render-session" {
		workload, err := contract.RenderSession(manifest, namespace, session, deadline)
		if err != nil {
			return err
		}
		return writeJSON(out, workload)
	}
	if args[0] == "render-job" {
		job, err := contract.RenderJob(manifest, namespace, jobName, deadline)
		if err != nil {
			return err
		}
		return writeJSON(out, job)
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
