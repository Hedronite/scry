// Command scry reports readiness of a Kubernetes or h3s cluster. It is
// inspect-only: see the allowlist in internal/kube.
package main

import (
	"context"
	"io"
	"os"

	"github.com/Hedronite/scry/internal/cli"
)

func main() {
	exit(run(context.Background(), os.Args[1:], os.Stdout, os.Stderr))
}

var exit = os.Exit

func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	return cli.Execute(ctx, args, cli.Streams{Out: stdout, Err: stderr})
}
