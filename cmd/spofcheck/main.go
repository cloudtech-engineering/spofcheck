// Command spofcheck finds single points of failure in a Terraform plan.
package main

import (
	"os"
	"runtime/debug"

	"github.com/cloudtech-engineering/spofcheck/internal/cli"
)

// version is set at build time with -ldflags "-X main.version=...". Without
// it (a plain `go install`), the version comes from the build information Go
// embeds in the binary.
var version = ""

func buildVersion() string {
	if version != "" {
		return version
	}
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "dev"
	}
	// `go install module@version` records the module version.
	if v := info.Main.Version; v != "" && v != "(devel)" {
		return v
	}
	// A build from a checkout records the commit.
	rev, dirty := "", false
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			rev = s.Value
		case "vcs.modified":
			dirty = s.Value == "true"
		}
	}
	if rev == "" {
		return "dev"
	}
	if len(rev) > 7 {
		rev = rev[:7]
	}
	if dirty {
		rev += "-dirty"
	}
	return rev
}

func main() {
	os.Exit(cli.Run(buildVersion(), os.Args[1:], os.Stdout, os.Stderr))
}
