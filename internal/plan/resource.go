// Package plan loads the JSON produced by `terraform show -json` (a plan or a
// state) and flattens it into a list of resources that rules can evaluate.
package plan

// Resource is one managed resource instance, after the plan is applied.
type Resource struct {
	Address  string // module.db.aws_db_instance.main
	Type     string // aws_db_instance
	Name     string // main
	Module   string // module.db, or "" for the root module
	Provider string // aws | azurerm | google

	// Values holds the attribute values known at plan time.
	Values map[string]any
	// Unknown mirrors the plan's after_unknown: a leaf set to true marks a
	// value that is only known after apply. It is nil for state input.
	Unknown map[string]any
	// Sensitive mirrors the plan's after_sensitive (or the state's
	// sensitive_values). Rules never evaluate values marked here.
	Sensitive map[string]any
	// Refs maps an attribute (or "block.attribute") to the addresses of the
	// resources its expression refers to, taken from the configuration.
	// An entry starting with UnresolvedPrefix is a reference that cannot be
	// followed from the plan (a variable, a local, a module output, a data
	// source).
	Refs map[string][]string
	// Configured holds the top-level arguments that the configuration sets
	// for this resource, whatever their value. It is nil when the input has
	// no configuration for the resource (state input, for example), in which
	// case nothing can be said about what was written.
	Configured map[string]bool
}

// UnresolvedPrefix marks a reference that the plan does not resolve.
const UnresolvedPrefix = "?"

// Plan is the flattened input.
type Plan struct {
	Kind             string // "plan" or "state"
	TerraformVersion string
	Resources        []Resource
}
