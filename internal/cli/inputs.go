package cli

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/cloudtech-engineering/spofcheck/internal/engine"
	"github.com/cloudtech-engineering/spofcheck/internal/plan"
)

// skipDirs are never descended into. .terraform holds provider binaries and
// a terraform.tfstate that is a pointer to the backend, not a state.
var skipDirs = map[string]bool{".terraform": true, ".git": true, "node_modules": true}

// genericNames are file names that say nothing about the stack, so the
// directory names it instead.
var genericNames = map[string]bool{
	"terraform": true, "default": true, "plan": true, "state": true, "tfplan": true, "tfstate": true,
}

type candidate struct {
	path     string // file to read
	rel      string // path used to name the stack, with forward slashes
	explicit bool   // named on the command line, as opposed to found in a directory
}

// stackName turns a relative file path into the name shown in the report:
// "prod/db/terraform.tfstate" is the stack "prod/db", "states/db.json" is
// "states/db".
func stackName(rel string, full bool) string {
	rel = filepath.ToSlash(rel)
	dir, file := "", rel
	if i := strings.LastIndex(rel, "/"); i >= 0 {
		dir, file = rel[:i], rel[i+1:]
	}
	name := strings.TrimSuffix(file, filepath.Ext(file))
	if dir == "" {
		return name
	}
	if genericNames[strings.ToLower(name)] && !full {
		return dir
	}
	return dir + "/" + name
}

// loadInputs resolves the paths given to `scan`.
//
// One file (or "-") is a single scan, exactly as before. Anything else, a
// directory or several paths, is a multi-file scan: directories are searched
// for *.tfstate and *.json files, and each file found becomes one stack.
// Inside a directory, JSON files that are not Terraform plans or states are
// passed over in silence; state files that cannot be read are reported on
// stderr and do not stop the scan.
func loadInputs(args []string, stderr io.Writer) (single *plan.Plan, multi []engine.Input, err error) {
	if len(args) == 1 {
		if args[0] == "-" {
			p, err := plan.LoadFile("-")
			return p, nil, err
		}
		st, statErr := os.Stat(args[0])
		if statErr != nil {
			return nil, nil, fmt.Errorf("cannot read %s: %w", args[0], statErr)
		}
		if !st.IsDir() {
			p, err := plan.LoadFile(args[0])
			return p, nil, err
		}
	}

	var found []candidate
	for _, arg := range args {
		if arg == "-" {
			return nil, nil, errors.New("standard input (-) cannot be combined with other paths")
		}
		st, statErr := os.Stat(arg)
		if statErr != nil {
			return nil, nil, fmt.Errorf("cannot read %s: %w", arg, statErr)
		}
		if !st.IsDir() {
			found = append(found, candidate{path: arg, rel: filepath.Clean(arg), explicit: true})
			continue
		}
		prefix := ""
		if len(args) > 1 {
			prefix = filepath.Clean(arg)
		}
		walkErr := filepath.WalkDir(arg, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				fmt.Fprintf(stderr, "spofcheck: skipped %s: %v\n", path, err)
				if d != nil && d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if d.IsDir() {
				if skipDirs[d.Name()] && path != arg {
					return filepath.SkipDir
				}
				return nil
			}
			switch strings.ToLower(filepath.Ext(d.Name())) {
			case ".tfstate", ".json":
			default:
				return nil
			}
			rel, relErr := filepath.Rel(arg, path)
			if relErr != nil {
				rel = path
			}
			found = append(found, candidate{path: path, rel: filepath.Join(prefix, rel)})
			return nil
		})
		if walkErr != nil {
			return nil, nil, fmt.Errorf("cannot read %s: %w", arg, walkErr)
		}
	}

	type loaded struct {
		c candidate
		p *plan.Plan
	}
	var ok []loaded
	for _, c := range found {
		p, loadErr := plan.LoadFile(c.path)
		switch {
		case loadErr == nil:
			ok = append(ok, loaded{c, p})
		case c.explicit:
			return nil, nil, fmt.Errorf("%s: %w", c.path, loadErr)
		case strings.EqualFold(filepath.Ext(c.path), ".json") && errors.Is(loadErr, plan.ErrNotPlan):
			// Some other JSON file that happens to live in the tree.
		default:
			fmt.Fprintf(stderr, "spofcheck: skipped %s: %s\n", c.path, firstLine(loadErr.Error()))
		}
	}
	if len(ok) == 0 {
		return nil, nil, fmt.Errorf("no Terraform plan or state files found in %s: "+
			"spofcheck looks for *.tfstate files and for *.json files written by `terraform show -json`", strings.Join(args, ", "))
	}

	// Two files in one directory would get the same name: keep the file
	// names for those.
	count := map[string]int{}
	for _, l := range ok {
		count[stackName(l.c.rel, false)]++
	}
	for _, l := range ok {
		name := stackName(l.c.rel, false)
		if count[name] > 1 {
			name = stackName(l.c.rel, true)
		}
		multi = append(multi, engine.Input{Stack: name, Plan: l.p})
	}
	sort.SliceStable(multi, func(i, j int) bool { return multi[i].Stack < multi[j].Stack })
	return nil, multi, nil
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return line
}
