// Package tfcode reads Terraform configuration (*.tf files) and turns it into
// the same list of resources that a plan or a state gives, as far as the files
// alone allow.
//
// It evaluates what can be decided without running Terraform: literal values,
// variables with a default or a value in a tfvars file, locals, count and
// for_each over known values, and modules whose source is on disk. Everything
// else (a variable without a value, an attribute of another resource, a data
// source, a module output) is marked unknown, and the rules skip it. Nothing
// is guessed.
package tfcode
