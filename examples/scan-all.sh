#!/usr/bin/env bash
# Scan every Terraform project under a directory in one go.
#
# For a repository with one Terraform project per folder (one state each),
# this writes the current state of every project as JSON into an output
# directory that mirrors the folder layout, then runs spofcheck on the lot.
#
# Terraform does the reading, with your usual credentials. spofcheck only
# sees the JSON files.
#
#   examples/scan-all.sh <terraform root> [output dir]
#
# Faster alternative when the states live in a bucket: copy the bucket down
# and scan it directly, no terraform init needed.
#
#   gsutil -m rsync -r gs://my-tfstate-bucket ./states     # or: aws s3 sync s3://... ./states
#   spofcheck scan ./states
set -euo pipefail

root="${1:?usage: scan-all.sh <terraform root> [output dir]}"
out="$(mkdir -p "${2:-./spofcheck-states}" && cd "${2:-./spofcheck-states}" && pwd)"
root="$(cd "$root" && pwd)"

# A project is a folder that configures a backend or a provider.
grep -rlE --include='*.tf' --exclude-dir=.terraform '^[[:space:]]*(backend|provider)[[:space:]]+"' "$root" \
  | xargs -n1 dirname | sort -u | while read -r dir; do
  rel="${dir#"$root"/}"
  [ "$dir" = "$root" ] && rel="root"
  mkdir -p "$out/$rel"
  echo "== $rel" >&2
  if (cd "$dir" && terraform init -input=false -lock=false >/dev/null && terraform show -json > "$out/$rel/state.json"); then
    :
  else
    echo "   skipped: terraform init or show failed in $rel" >&2
    rm -f "$out/$rel/state.json"
  fi
done

# State files contain secrets: keep the output directory out of git.
spofcheck scan "$out" --fail-on none
