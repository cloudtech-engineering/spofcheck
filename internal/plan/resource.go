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
	// CountUnknown is set when the resource has a count or for_each whose
	// value the input does not decide, so that it stands for an unknown
	// number of instances, possibly none. Only code input sets it.
	CountUnknown bool
}

// UnresolvedPrefix marks a reference that the plan does not resolve.
const UnresolvedPrefix = "?"

// Plan is the flattened input.
type Plan struct {
	Kind             string // "plan", "state" or KindCode
	TerraformVersion string
	Resources        []Resource
	// Opaque lists the module calls whose source could not be read, so
	// their resources are missing. Only code input sets it.
	Opaque []string
	// OpaqueFed marks the entries of Opaque whose call is handed a resource
	// of this project or the output of another module. Only such a module
	// can be configured around a resource that is outside it.
	OpaqueFed map[string]bool
}

// KindCode is the Kind of input read from *.tf files instead of from
// Terraform's own output.
const KindCode = "code"
