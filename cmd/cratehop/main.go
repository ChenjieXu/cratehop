// Command cratehop plans image batches offline or sends them to saved hosts.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/chenjiexu/cratehop/internal/models"
	"github.com/chenjiexu/cratehop/internal/parser"
	"github.com/chenjiexu/cratehop/internal/version"
)

const usage = `CrateHop — move Docker images over SSH

  cratehop plan [--json] (--file PATH | IMAGE...)
  cratehop send --host ID_OR_NAME [--also-host ID_OR_NAME ...] --yes [options] (--file PATH | IMAGE...)
  cratehop hosts       List saved IDs and display names
  cratehop doctor      Check the local Docker connection
  cratehop version     Print the version
  cratehop help        Print this help

Use --file - for standard input. Put flags before positional image names.
Run cratehop send --help for transfer options.
`

type cli struct {
	in        io.Reader
	out, diag io.Writer
	send      func(context.Context, []string, []models.ImageInfo, models.TransferOptions, string) int
}

func main() {
	c := cli{in: os.Stdin, out: os.Stdout, diag: os.Stderr}
	c.send = c.transfer
	os.Exit(c.run(context.Background(), os.Args[1:]))
}

func (c cli) run(ctx context.Context, args []string) int {
	if len(args) == 0 {
		fmt.Fprint(c.out, usage)
		return 0
	}
	cmd := args[0]
	if cmd == "plan" || cmd == "send" {
		return c.batch(ctx, cmd, args[1:])
	}
	if len(args) == 1 {
		switch cmd {
		case "help", "--help", "-h":
			fmt.Fprint(c.out, usage)
			return 0
		case "version", "--version":
			fmt.Fprintln(c.out, version.Version)
			return 0
		case "doctor":
			return c.doctor(ctx)
		case "hosts":
			return c.hosts()
		}
	}
	fmt.Fprint(c.diag, usage)
	return 2
}

func (c cli) batch(ctx context.Context, cmd string, args []string) int {
	flags := flag.NewFlagSet(cmd, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	var file, retryFile string
	var optionErr error
	flags.Func("file", "read a manifest from `PATH`, or - for stdin", func(path string) error {
		if file != "" || path == "" {
			optionErr = errors.New("Use --file once with a nonempty path or - for stdin.")
			return optionErr
		}
		file = path
		return nil
	})
	var asJSON, yes, keep bool
	var host string
	var additional []string
	var opts models.TransferOptions
	if cmd == "plan" {
		flags.BoolVar(&asJSON, "json", false, "write a JSON plan")
	} else {
		flags.Func("retry-file", "record unconfirmed images in a new manifest at `PATH` (single host only)", func(path string) error {
			if retryFile != "" || strings.TrimSpace(path) == "" || path == "-" {
				optionErr = errors.New("Use --retry-file once with a new file path.")
				return optionErr
			}
			retryFile = path
			return nil
		})
		flags.Func("host", "primary saved host `ID_OR_NAME` (use once)", func(value string) error {
			if host != "" || strings.TrimSpace(value) == "" {
				optionErr = errors.New("Use --host once with a nonempty value. Add targets with --also-host.")
				return optionErr
			}
			host = value
			return nil
		})
		flags.Func("also-host", "repeat `ID_OR_NAME` for additional targets, sent in order until one fails or is cancelled", func(value string) error {
			if strings.TrimSpace(value) == "" {
				optionErr = errors.New("Each --also-host needs a saved host ID or unique display name.")
				return optionErr
			}
			additional = append(additional, value)
			return nil
		})
		flags.BoolVar(&yes, "yes", false, "authorize this transfer")
		flags.BoolVar(&opts.Stream, "stream", false, "stream directly into docker load")
		flags.BoolVar(&opts.Resume, "resume", false, "verify archive and resume interrupted uploads")
		flags.BoolVar(&opts.Compress, "gzip", false, "compress the archive with gzip")
		flags.BoolVar(&opts.SkipExisting, "skip-existing", false, "skip matching remote names and tags")
		flags.IntVar(&opts.Concurrency, "concurrency", 3, "parallel transfers (1–10)")
		flags.StringVar(&opts.RemotePath, "remote-path", "/tmp", "absolute remote directory for archives")
		flags.BoolVar(&keep, "keep-archive", false, "retain remote archive after a successful load")
		flags.BoolVar(&opts.UseSudo, "sudo", false, "allow remote sudo fallback for archive mode")
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprint(c.out, usage)
			flags.SetOutput(c.out)
			flags.PrintDefaults()
			return 0
		}
		if optionErr != nil {
			fmt.Fprintln(c.diag, optionErr)
			return 2
		}
		fmt.Fprintf(c.diag, "Invalid arguments. Run cratehop %s --help.\n", cmd)
		return 2
	}
	if cmd == "send" {
		switch {
		case !yes || strings.TrimSpace(host) == "":
			fmt.Fprintln(c.diag, "Sending requires --host and --yes. Use plan for an offline preview.")
			return 2
		case retryFile != "" && len(additional) > 0:
			fmt.Fprintln(c.diag, "Cannot combine --retry-file with --also-host. Send to each host separately with a different retry file.")
			return 2
		case opts.Concurrency < 1 || opts.Concurrency > 10:
			fmt.Fprintln(c.diag, "Concurrency must be between 1 and 10.")
			return 2
		case opts.Stream && (opts.Resume || opts.UseSudo || keep || opts.RemotePath != "/tmp"):
			fmt.Fprintln(c.diag, "Streaming cannot use resume, sudo or archive options.")
			return 2
		case !strings.HasPrefix(opts.RemotePath, "/") || strings.ContainsAny(opts.RemotePath, "\x00\r\n"):
			fmt.Fprintln(c.diag, "Use an absolute remote directory.")
			return 2
		}
		opts.CleanupAfterLoad = !keep && !opts.Stream
	}
	if name := separatedBoolean(flags, args); name != "" {
		fmt.Fprintf(c.diag, "Use --%s=true or --%s=false. Put -- before a literal boolean image name.\n", name, name)
		return 2
	}
	if (file == "") == (flags.NArg() == 0) {
		fmt.Fprintln(c.diag, "Choose one input: --file PATH, --file -, or image arguments.")
		return 2
	}
	batch, code := c.manifest(file, flags.Args())
	if code != 0 {
		return code
	}
	if cmd == "plan" {
		if err := c.printPlan(batch, asJSON); err != nil {
			return 1
		}
	}
	if len(batch.Issues) > 0 || len(batch.Images) == 0 {
		if !asJSON {
			for _, issue := range batch.Issues {
				fmt.Fprintf(c.diag, "Line %d: %s\n", issue.Line, issue.Code)
			}
			if len(batch.Images) == 0 {
				fmt.Fprintln(c.diag, "No valid images.")
			}
		}
		return 2
	}
	if cmd == "plan" {
		return 0
	}
	if ctx.Err() != nil {
		return c.cancelledTargets(1+len(additional), 0)
	}
	return c.send(ctx, append([]string{host}, additional...), batch.Images, opts, retryFile)
}

// The Go flag parser stops at the first positional argument. A bare
// boolean flag just before it could turn "--sudo false" into sudo plus
// an unintended image. Explicit "=" and "--" already disambiguate it.
func separatedBoolean(flags *flag.FlagSet, args []string) string {
	first := len(args) - flags.NArg()
	if first == 0 || flags.NArg() == 0 || !strings.HasPrefix(args[first-1], "-") {
		return ""
	}
	option := flags.Lookup(strings.TrimLeft(args[first-1], "-"))
	if option == nil {
		return ""
	}
	if b, ok := option.Value.(interface{ IsBoolFlag() bool }); !ok || !b.IsBoolFlag() {
		return ""
	}
	value := strings.TrimSpace(strings.TrimPrefix(flags.Arg(0), "\ufeff"))
	switch strings.ToLower(value) {
	case "false", "true", "0", "1", "t", "f", "yes", "no", "off", "on":
		return option.Name
	}
	return ""
}

func (c cli) manifest(file string, args []string) (models.Manifest, int) {
	// A positional argument must never expand into extra entries or disappear
	// as a manifest comment. File and stdin input retain the full line grammar.
	for i, arg := range args {
		if strings.ContainsAny(arg, "\r\n#") || strings.TrimSpace(strings.TrimPrefix(arg, "\ufeff")) == "" {
			fmt.Fprintf(c.diag, "Image argument %d must contain one reference. Use --file for a list.\n", i+1)
			return models.Manifest{}, 2
		}
	}
	text := strings.Join(args, "\n")
	if file != "" {
		r := c.in
		if file != "-" {
			f, err := os.Open(file)
			if err != nil {
				fmt.Fprintln(c.diag, "Cannot open the manifest file.")
				return models.Manifest{}, 1
			}
			defer f.Close()
			r = f
		}
		data, err := io.ReadAll(io.LimitReader(r, parser.MaxManifestBytes+1))
		if err != nil {
			fmt.Fprintln(c.diag, "Cannot read the manifest.")
			return models.Manifest{}, 1
		}
		text = string(data)
	}
	batch, err := parser.ParseManifest(text)
	if err != nil {
		fmt.Fprintln(c.diag, err)
		return models.Manifest{}, 2
	}
	return batch, 0
}

func (c cli) printPlan(batch models.Manifest, asJSON bool) error {
	plan := batch.Plan()
	if asJSON {
		return json.NewEncoder(c.out).Encode(plan)
	}
	for _, name := range plan.Images {
		if _, err := fmt.Fprintln(c.out, name); err != nil {
			return err
		}
	}
	_, err := fmt.Fprintf(c.out, "%d image(s), %d duplicate(s), %d issue(s)\n", len(plan.Images), plan.Duplicates, len(plan.Issues))
	return err
}
