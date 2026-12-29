#!/usr/bin/env bash
# Collect the current state of every Terraform project under a directory,
# then scan them all with spofcheck.
#
# For a repository with one Terraform project per folder. Each project already
# knows where its state lives (any backend, any bucket, any account), so this
# asks Terraform for it: `terraform state pull` in every project folder.
# Nothing is planned and no resource is changed. (For a project that has a
# backend and no state yet, Terraform creates the empty state, as it does on
# any command.)
#
# Terraform does the reading, with the credentials you already use.
# spofcheck only sees the files this script writes.
#
#   pull-states.sh [terraform root] [output dir]
#
#   terraform root   default: the current directory
#   output dir       default: ~/.cache/spofcheck/states/<name of the root>
#
# Environment:
#   TF=tofu          use OpenTofu (default: terraform)
#   JOBS=8           projects read in parallel (default: 6)
#   ONLY=gcp/prod    only projects whose path contains this text
#
# AWS profiles: when AWS_PROFILE is not set and a folder on a project's path
# has the name of one of your AWS profiles, Terraform runs with that profile
# for that project (providers/aws/acme-prod/network uses the profile
# acme-prod). Only the profile names are read, from the section headers of
# ~/.aws/config and ~/.aws/credentials. Set AWS_PROFILE, or AUTO_PROFILE=0, to
# switch this off.
#
# State files contain secrets. The output directory is private to your user
# and outside the repository; delete it when you are done.
set -euo pipefail

TF="${TF:-terraform}"
JOBS="${JOBS:-6}"
ONLY="${ONLY:-}"

# why prints the reason in a Terraform error log on one line: the first
# "Error:" line, or failing that the first line with text in it.
why() {
  local text
  text="$(sed -e 's/\x1b\[[0-9;]*m//g' -e 's/^[^[:alnum:]]*//' "$1" | grep -v '^[[:space:]]*$' || true)"
  { echo "$text" | grep -m1 '^Error' || echo "$text" | head -n1; } | cut -c1-160
}

# profile_for prints the AWS profile to use for a project path, or nothing.
# PROFILES is a newline-separated list of profile names, empty when the
# matching is off.
profile_for() {
  [ -n "${PROFILES:-}" ] || return 0
  local part
  echo "$1" | tr '/' '\n' | while read -r part; do
    if echo "$PROFILES" | grep -qxF -- "$part"; then
      echo "$part"
      break
    fi
  done
}

# tf runs Terraform in a project folder, with the project's AWS profile when
# there is one: tf <relative path> <folder> <terraform arguments...>
tf() {
  local prof dir
  prof="$(profile_for "$1")"
  dir="$2"
  shift 2
  if [ -n "$prof" ]; then
    (cd "$dir" && AWS_PROFILE="$prof" "$TF" "$@")
  else
    (cd "$dir" && "$TF" "$@")
  fi
}

# Worker mode: pull the state of one project. Called by xargs below.
if [ "${1:-}" = "--one" ]; then
  root="$2" out="$3" dir="$4"
  rel="${dir#"$root"/}"
  [ "$dir" = "$root" ] && rel="root"
  target="$out/$rel/terraform.tfstate"
  mkdir -p "$out/$rel"
  if tf "$rel" "$dir" state pull -no-color > "$target" 2> "$out/$rel/error.log" && [ -s "$target" ]; then
    rm -f "$out/$rel/error.log"
    echo "ok       $rel"
  else
    rm -f "$target"
    if [ -s "$out/$rel/error.log" ]; then
      echo "FAILED   $rel  ($(why "$out/$rel/error.log"))"
    else
      rm -f "$out/$rel/error.log"
      echo "empty    $rel"
    fi
  fi
  exit 0
fi

command -v "$TF" >/dev/null || { echo "$TF not found. Set TF=tofu to use OpenTofu." >&2; exit 2; }

root="$(cd "${1:-.}" && pwd)"
out="${2:-${XDG_CACHE_HOME:-$HOME/.cache}/spofcheck/states/$(basename "$root")}"
mkdir -p "$out" && chmod 700 "$out"
out="$(cd "$out" && pwd)"
self="$(cd "$(dirname "$0")" && pwd)/$(basename "$0")"

# A project is a folder whose .tf files configure a backend (or HCP
# Terraform), or that holds a local terraform.tfstate. Reusable modules have
# neither, even when they declare a provider, so they are left out.
projects="$({
  grep -rlE --include='*.tf' --exclude-dir=.terraform --exclude-dir=.git \
    '^[^#/]*(^|[[:space:]{])(backend[[:space:]]+"|cloud[[:space:]]*\{)' "$root" 2>/dev/null || true
  find "$root" -name terraform.tfstate -not -path '*/.terraform/*' -not -path '*/.git/*' 2>/dev/null || true
} | while read -r f; do dirname "$f"; done | sort -u | { grep -F -- "$ONLY" || true; })"
[ -n "$projects" ] || { echo "No Terraform projects found under $root" >&2; exit 2; }
echo "$(echo "$projects" | wc -l | tr -d ' ') projects under $root" >&2

# AWS profile names, for profile_for above.
PROFILES=""
if [ -z "${AWS_PROFILE:-}" ] && [ "${AUTO_PROFILE:-1}" != "0" ]; then
  PROFILES="$({
    sed -n 's/^\[profile[[:space:]]\{1,\}\(.*\)\][[:space:]]*$/\1/p' "${AWS_CONFIG_FILE:-$HOME/.aws/config}" 2>/dev/null || true
    sed -n 's/^\[\(.*\)\][[:space:]]*$/\1/p' "${AWS_SHARED_CREDENTIALS_FILE:-$HOME/.aws/credentials}" 2>/dev/null || true
  } | sort -u)"
  used="$(echo "$projects" | while read -r dir; do profile_for "${dir#"$root"/}"; done | sort -u | tr '\n' ' ')"
  [ -n "${used% }" ] && echo "AWS profiles taken from folder names: ${used% }" >&2
fi
export PROFILES

# Step 1: initialise the projects that are not initialised yet. One at a time,
# because the shared provider cache is not safe for parallel writes. With the
# cache each provider is downloaded once, not once per project.
export TF_PLUGIN_CACHE_DIR="${TF_PLUGIN_CACHE_DIR:-$HOME/.terraform.d/plugin-cache}"
mkdir -p "$TF_PLUGIN_CACHE_DIR"
echo "$projects" | while read -r dir; do
  [ -d "$dir/.terraform" ] && continue
  echo "init     ${dir#"$root"/}" >&2
  initlog="$(mktemp)"
  tf "${dir#"$root"/}" "$dir" init -input=false -no-color >"$initlog" 2>&1 || echo "         init failed: $(why "$initlog")" >&2
  rm -f "$initlog"
done

# Step 2: read every state, in parallel.
export TF
echo "$projects" | tr '\n' '\0' | xargs -0 -n1 -P "$JOBS" "$self" --one "$root" "$out" >&2

# Step 3: a project whose .terraform folder is out of date (backend, modules
# or providers changed since the last init) fails with a request to run init.
# Do that, one at a time, and read those projects again.
stale="$(grep -rlE --include=error.log 'terraform init|tofu init|not installed' "$out" 2>/dev/null || true)"
if [ -n "$stale" ]; then
  echo >&2
  echo "$stale" | while read -r log; do
    rel="$(dirname "${log#"$out"/}")"
    dir="$root/$rel"
    [ "$rel" = "root" ] && dir="$root"
    echo "init     $rel" >&2
    initlog="$(mktemp)"
    if tf "$rel" "$dir" init -input=false -no-color >"$initlog" 2>&1; then
      "$self" --one "$root" "$out" "$dir" >&2
    else
      echo "FAILED   $rel  (init: $(why "$initlog"))" >&2
      cp "$initlog" "$log"
    fi
    rm -f "$initlog"
  done
fi

echo >&2
failed="$(find "$out" -name error.log | wc -l | tr -d ' ')"
if [ "$failed" -gt 0 ]; then
  echo "Projects that could not be read and are not in the report: $failed. The full errors:" >&2
  echo "  find $out -name error.log" >&2
fi
echo "States written to $out" >&2
if command -v spofcheck >/dev/null; then
  spofcheck scan "$out" --fail-on none
else
  echo "Now run: spofcheck scan $out" >&2
fi
