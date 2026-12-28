# Estate fixture

A small tree of native `terraform.tfstate` files, laid out the way a repository with one Terraform project per folder looks after its state buckets are copied down. It tests `spofcheck scan <directory>`.

- `notes.json` is not a Terraform file and must be passed over.
- `aws/prod/eu-central-1/network/.terraform/terraform.tfstate` is a backend pointer, not a state, and must not be read.
