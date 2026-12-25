package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"runtime"
	"runtime/debug"
	"time"

	"github.com/spf13/cobra"

	"github.com/Hedronite/scry/internal/config"
	"github.com/Hedronite/scry/internal/exitcode"
)

// Set at link time:
//
//	-X github.com/Hedronite/scry/internal/cli.version=v1.2.3
//	-X github.com/Hedronite/scry/internal/cli.commit=abc1234
//
// An unstamped build reports "devel", never a made-up version. hack/release.sh
// stamps the tag; the commit comes from the VCS stamp Go embeds.
var (
	version       = "devel"
	commit        = ""
	readBuildInfo = debug.ReadBuildInfo
)

func newStatus(ctx context.Context, s Streams) *cobra.Command {
	var (
		c   Common
		out string
	)
	cmd := &cobra.Command{
		Use:     "status",
		Short:   statusShort,
		Long:    statusLong,
		Example: statusExample,
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runStatus(ctx, s, &c, outOpt{set: cmd.Flags().Changed("out"), path: out})
		},
	}
	c.bind(cmd)
	cmd.Flags().StringVar(&out, "out", "", flagOut)
	return cmd
}

func newWait(ctx context.Context, s Streams) *cobra.Command {
	var (
		c       Common
		forWhat string
		timeout time.Duration
	)
	cmd := &cobra.Command{
		Use:     "wait",
		Short:   waitShort,
		Long:    waitLong,
		Example: waitExample,
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runWait(ctx, s, &c, forWhat, timeout)
		},
	}
	c.bind(cmd)
	cmd.Flags().StringVar(&forWhat, "for", "", flagFor)
	cmd.Flags().DurationVar(&timeout, "timeout", 60*time.Second, flagTimeout)
	return cmd
}

// newValidate checks a config file and nothing else: no kubeconfig is opened
// and no cluster is contacted. The output never names the path.
func newValidate(s Streams) *cobra.Command {
	var path string
	cmd := &cobra.Command{
		Use:     "validate",
		Short:   validateShort,
		Long:    validateLong,
		Example: validateExample,
		Args:    cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			if path == "" {
				return usage("validate needs --config FILE")
			}
			cfg, err := config.Load(path)
			if err != nil {
				return err
			}
			if _, err := fmt.Fprintf(s.Out, "ok: %s, clusters: %d\n", config.SchemaV0, len(cfg.Clusters)); err != nil {
				return exitcode.Wrap(exitcode.InternalError, err, "cannot write output")
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&path, "config", "", flagValidateConfig)
	return cmd
}

// VersionDoc is scry.version/v0.
type VersionDoc struct {
	Schema  string `json:"schema"`
	Version string `json:"version"`
	Commit  string `json:"commit"`
	Go      string `json:"go"`
}

// CurrentVersion describes this build.
func CurrentVersion() VersionDoc {
	c := commit
	if c == "" {
		c = "unknown"
		if bi, ok := readBuildInfo(); ok {
			for _, s := range bi.Settings {
				if s.Key == "vcs.revision" && s.Value != "" {
					c = s.Value[:min(len(s.Value), 12)]
				}
			}
		}
	}
	return VersionDoc{Schema: "scry.version/v0", Version: version, Commit: c, Go: runtime.Version()}
}

func newVersion(s Streams) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "version",
		Short: versionShort,
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			v := CurrentVersion()
			if asJSON {
				b, err := json.Marshal(v)
				if err != nil {
					return exitcode.Wrap(exitcode.InternalError, err, "cannot encode version")
				}
				if _, err := fmt.Fprintf(s.Out, "%s\n", b); err != nil {
					return exitcode.Wrap(exitcode.InternalError, err, "cannot write output")
				}
				return nil
			}
			if _, err := fmt.Fprintf(s.Out, "scry %s (%s)\n", v.Version, v.Commit); err != nil {
				return exitcode.Wrap(exitcode.InternalError, err, "cannot write output")
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, flagVersionJSON)
	return cmd
}
