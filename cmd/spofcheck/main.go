// Command spofcheck finds single points of failure in a Terraform plan.
package main

import (
	"os"

	"github.com/cloudtech-engineering/spofcheck/internal/cli"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

func main() {
	os.Exit(cli.Run(version, os.Args[1:], os.Stdout, os.Stderr))
}
