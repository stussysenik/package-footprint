#!/usr/bin/env bash

set -euo pipefail

BASE_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
OUT_DIR="$BASE_DIR/output"
TMP_DIR="$(mktemp -d "${TMPDIR:-/tmp}/package-footprint.XXXXXX")"
PACKAGES_TSV="$TMP_DIR/packages.tsv"
MANAGERS_TSV="$TMP_DIR/managers.tsv"
META_TSV="$TMP_DIR/meta.tsv"
PRINT_REPORT=1
VERBOSE=0
REFRESH_SECONDS="${PACKAGE_FOOTPRINT_REFRESH:-60}"

export PATH="/opt/homebrew/opt/ruby/bin:/opt/homebrew/bin:/opt/homebrew/sbin:$HOME/.local/bin:$HOME/.cargo/bin:$HOME/.bun/bin:$PATH"

trap 'rm -rf "$TMP_DIR"' EXIT

while [[ $# -gt 0 ]]; do
  case "$1" in
    --quiet)
      PRINT_REPORT=0
      shift
      ;;
    --verbose)
      VERBOSE=1
      shift
      ;;
    *)
      printf 'Unknown option: %s\n' "$1" >&2
      exit 1
      ;;
  esac
done

mkdir -p "$OUT_DIR"

log() {
  if [[ "$VERBOSE" -eq 1 ]]; then
    printf '%s\n' "$*" >&2
  fi
}

clean_field() {
  printf '%s' "$1" | tr '\t\r\n' '   '
}

kb_of() {
  local target="$1"

  if [[ -e "$target" ]]; then
    du -sk "$target" 2>/dev/null | awk 'NR == 1 { print $1; found = 1 } END { if (!found) print 0 }'
  else
    printf '0\n'
  fi
}

sum_kb_of() {
  local total=0
  local target
  local amount

  for target in "$@"; do
    [[ -z "$target" ]] && continue
    amount="$(kb_of "$target")"
    total=$((total + amount))
  done

  printf '%s\n' "$total"
}

join_existing_paths() {
  local result=""
  local item

  for item in "$@"; do
    [[ -z "$item" ]] && continue
    if [[ -z "$result" ]]; then
      result="$item"
    else
      result="$result | $item"
    fi
  done

  if [[ -z "$result" ]]; then
    printf 'none\n'
  else
    printf '%s\n' "$result"
  fi
}

append_package() {
  printf '%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n' \
    "$(clean_field "$1")" \
    "$(clean_field "$2")" \
    "$(clean_field "$3")" \
    "$(clean_field "$4")" \
    "$(clean_field "$5")" \
    "$(clean_field "$6")" \
    "$(clean_field "$7")" \
    "$(clean_field "$8")" >> "$PACKAGES_TSV"
}

append_manager() {
  printf '%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n' \
    "$(clean_field "$1")" \
    "$(clean_field "$2")" \
    "$(clean_field "$3")" \
    "$(clean_field "$4")" \
    "$(clean_field "$5")" \
    "$(clean_field "$6")" \
    "$(clean_field "$7")" \
    "$(clean_field "$8")" \
    "$(clean_field "$9")" >> "$MANAGERS_TSV"
}

append_meta() {
  printf '%s\t%s\n' "$(clean_field "$1")" "$(clean_field "$2")" >> "$META_TSV"
}

printf 'manager\tdisplay_name\tkind\tname\tversion\tsize_kb\tpath\tnotes\n' > "$PACKAGES_TSV"
printf 'manager\tdisplay_name\tpackage_count\tinstall_kb\tcache_kb\tinstall_roots\tcache_roots\tbin_roots\tnotes\n' > "$MANAGERS_TSV"
printf 'key\tvalue\n' > "$META_TSV"

append_meta "generated_at" "$(date '+%Y-%m-%d %H:%M:%S %Z')"
append_meta "host" "$(scutil --get ComputerName 2>/dev/null || hostname)"
append_meta "os" "$(sw_vers -productName 2>/dev/null) $(sw_vers -productVersion 2>/dev/null) ($(uname -m))"
append_meta "refresh_seconds" "$REFRESH_SECONDS"

collect_brew() {
  command -v brew >/dev/null 2>&1 || return 0

  log "Collecting Homebrew inventory..."

  local cellar caskroom cache prefix formula_count=0 cask_count=0
  local install_kb cache_kb name version path notes

  cellar="$(brew --cellar 2>/dev/null || true)"
  caskroom="$(brew --caskroom 2>/dev/null || true)"
  cache="$(brew --cache 2>/dev/null || true)"
  prefix="$(brew --prefix 2>/dev/null || true)"

  while IFS= read -r line; do
    [[ -z "$line" ]] && continue
    name="${line%% *}"
    version="${line#"$name"}"
    version="${version# }"
    path="$cellar/$name"
    notes="formula; opt path: $prefix/opt/$name"
    append_package "brew" "Homebrew" "formula" "$name" "$version" "$(kb_of "$path")" "$path" "$notes"
    formula_count=$((formula_count + 1))
  done < <(brew list --formula --versions 2>/dev/null)

  while IFS= read -r line; do
    [[ -z "$line" ]] && continue
    name="${line%% *}"
    version="${line#"$name"}"
    version="${version# }"
    path="$caskroom/$name"
    notes="cask"
    append_package "brew" "Homebrew" "cask" "$name" "$version" "$(kb_of "$path")" "$path" "$notes"
    cask_count=$((cask_count + 1))
  done < <(brew list --cask --versions 2>/dev/null)

  install_kb="$(sum_kb_of "$cellar" "$caskroom")"
  cache_kb="$(kb_of "$cache")"
  append_manager \
    "brew" \
    "Homebrew" \
    "$((formula_count + cask_count))" \
    "$install_kb" \
    "$cache_kb" \
    "$(join_existing_paths "$cellar" "$caskroom")" \
    "$(join_existing_paths "$cache")" \
    "$(join_existing_paths "$prefix/bin")" \
    "$formula_count formulae; $cask_count casks"
}

collect_npm() {
  command -v npm >/dev/null 2>&1 || return 0

  log "Collecting npm global inventory..."

  local root cache prefix npm_json count=0 name version path

  root="$(npm root -g 2>/dev/null || true)"
  cache="$(npm config get cache 2>/dev/null || true)"
  prefix="$(npm prefix -g 2>/dev/null || true)"
  npm_json="$TMP_DIR/npm-global.json"
  npm list -g --depth=0 --json > "$npm_json" 2>/dev/null || true

  while IFS=$'\t' read -r name version path; do
    [[ -z "$name" ]] && continue
    append_package "npm" "npm global" "package" "$name" "$version" "$(kb_of "$path")" "$path" "top-level global package"
    count=$((count + 1))
  done < <(
    node - "$root" "$npm_json" <<'NODE'
const fs = require("fs");
const path = require("path");
const root = process.argv[2] || "";
const jsonFile = process.argv[3] || "";
let data = {};
try {
  data = JSON.parse(fs.readFileSync(jsonFile, "utf8"));
} catch {}

const deps = data.dependencies || {};
Object.keys(deps)
  .sort((a, b) => a.localeCompare(b))
  .forEach((name) => {
    const item = deps[name] || {};
    const version = item.version || "";
    const packagePath = item.path || path.join(root, name);
    process.stdout.write([name, version, packagePath].join("\t") + "\n");
  });
NODE
  )

  append_manager \
    "npm" \
    "npm global" \
    "$count" \
    "$(kb_of "$root")" \
    "$(kb_of "$cache")" \
    "$(join_existing_paths "$root")" \
    "$(join_existing_paths "$cache")" \
    "$(join_existing_paths "$prefix/bin")" \
    "top-level global packages from npm"
}

collect_bun() {
  command -v bun >/dev/null 2>&1 || return 0

  log "Collecting Bun global inventory..."

  local bun_bin bun_home global_dir global_pkg cache count=0
  local name spec version path

  bun_bin="$(bun pm bin -g 2>/dev/null || true)"
  cache="$(bun pm cache 2>/dev/null || true)"
  bun_home="$(cd "$(dirname "$bun_bin")" 2>/dev/null && pwd || true)"
  global_dir="$bun_home/install/global/node_modules"
  global_pkg="$bun_home/install/global/package.json"

  if [[ ! -f "$global_pkg" ]]; then
    append_manager \
      "bun" \
      "Bun global" \
      "0" \
      "$(kb_of "$global_dir")" \
      "$(kb_of "$cache")" \
      "$(join_existing_paths "$global_dir")" \
      "$(join_existing_paths "$cache")" \
      "$(join_existing_paths "$bun_bin")" \
      "no global Bun packages detected"
    return 0
  fi

  while IFS=$'\t' read -r name spec version path; do
    [[ -z "$name" ]] && continue
    append_package "bun" "Bun global" "package" "$name" "$version" "$(kb_of "$path")" "$path" "requested: $spec"
    count=$((count + 1))
  done < <(
    node - "$global_pkg" "$global_dir" <<'NODE'
const fs = require("fs");
const path = require("path");

const packageFile = process.argv[2];
const globalRoot = process.argv[3];
const pkg = JSON.parse(fs.readFileSync(packageFile, "utf8"));

for (const name of Object.keys(pkg.dependencies || {}).sort((a, b) => a.localeCompare(b))) {
  const requested = pkg.dependencies[name] || "";
  const packagePath = path.join(globalRoot, name);
  let version = "";
  try {
    version = JSON.parse(fs.readFileSync(path.join(packagePath, "package.json"), "utf8")).version || "";
  } catch {}
  process.stdout.write([name, requested, version, packagePath].join("\t") + "\n");
}
NODE
  )

  append_manager \
    "bun" \
    "Bun global" \
    "$count" \
    "$(kb_of "$global_dir")" \
    "$(kb_of "$cache")" \
    "$(join_existing_paths "$global_dir")" \
    "$(join_existing_paths "$cache")" \
    "$(join_existing_paths "$bun_bin")" \
    "global packages from Bun install workspace"
}

collect_pip() {
  command -v python3 >/dev/null 2>&1 || return 0

  if ! python3 -m pip --version >/dev/null 2>&1; then
    return 0
  fi

  log "Collecting Python global inventory..."

  local site cache pip_json pip_rows count=0
  local name version size_kb path notes

  site="$(python3 - <<'PY'
import site

paths = [path for path in site.getsitepackages() if "site-packages" in path]
print(paths[0] if paths else "")
PY
)"
  cache="$(python3 -m pip cache dir 2>/dev/null || true)"
  pip_json="$TMP_DIR/pip-packages.json"
  pip_rows="$TMP_DIR/pip-rows.tsv"
  python3 -m pip list --format=json > "$pip_json"

  python3 - "$site" "$pip_json" > "$pip_rows" <<'PY'
import json
import os
import subprocess
import sys

site_packages = sys.argv[1]
package_file = sys.argv[2]

with open(package_file, "r", encoding="utf-8") as handle:
    packages = json.load(handle)

def du_kb(path):
    if not path or not os.path.exists(path):
        return 0
    try:
        output = subprocess.check_output(["du", "-sk", path], stderr=subprocess.DEVNULL, text=True)
        return int(output.split()[0])
    except Exception:
        return 0

for item in packages:
    name = item.get("name", "")
    version = item.get("version", "")
    normalized = name.replace("-", "_")
    candidates = []
    for base in {name, normalized}:
        candidates.extend(
            [
                os.path.join(site_packages, base),
                os.path.join(site_packages, base + ".py"),
                os.path.join(site_packages, f"{base}-{version}.dist-info"),
                os.path.join(site_packages, f"{base}_{version}.dist-info"),
                os.path.join(site_packages, f"{base}-{version}.egg-info"),
                os.path.join(site_packages, f"{base}_{version}.egg-info"),
            ]
        )

    existing = []
    seen = set()
    total = 0
    for path in candidates:
        if path in seen or not os.path.exists(path):
            continue
        seen.add(path)
        existing.append(path)
        total += du_kb(path)

    note = "; ".join(existing) if existing else "package files not resolved beyond site-packages root"
    print("\t".join([name, version, str(total), site_packages, note]))
PY

  while IFS=$'\t' read -r name version size_kb path notes; do
    [[ -z "$name" ]] && continue
    append_package "pip" "Python (pip)" "package" "$name" "$version" "$size_kb" "$path" "$notes"
    count=$((count + 1))
  done < "$pip_rows"

  append_manager \
    "pip" \
    "Python (pip)" \
    "$count" \
    "$(kb_of "$site")" \
    "$(kb_of "$cache")" \
    "$(join_existing_paths "$site")" \
    "$(join_existing_paths "$cache")" \
    "none" \
    "packages visible to python3 -m pip"
}

collect_uv() {
  command -v uv >/dev/null 2>&1 || return 0

  log "Collecting uv tool inventory..."

  local cache tool_dir tools_file count=0
  local name version path notes

  cache="$(uv cache dir 2>/dev/null || true)"
  tool_dir="$(uv tool dir 2>/dev/null || true)"
  tools_file="$TMP_DIR/uv-tools.txt"
  uv tool list --show-paths > "$tools_file" 2>/dev/null || true

  while IFS=$'\t' read -r name version path notes; do
    [[ -z "$name" ]] && continue
    append_package "uv" "uv tools" "tool" "$name" "$version" "$(kb_of "$path")" "$path" "$notes"
    count=$((count + 1))
  done < <(
    python3 - "$tools_file" <<'PY'
import re
import sys

name = version = path = None
bins = []

with open(sys.argv[1], "r", encoding="utf-8") as handle:
    for raw_line in handle:
        line = raw_line.rstrip("\n")
        tool_match = re.match(r"^(.+?) v([^ ]+) \((.+)\)$", line)
        if tool_match:
            if name:
                print("\t".join([name, version, path, "; ".join(bins)]))
            name, version, path = tool_match.groups()
            bins = []
            continue

        bin_match = re.match(r"^- (.+?) \((.+)\)$", line)
        if bin_match:
          bins.append(f"{bin_match.group(1)} -> {bin_match.group(2)}")

if name:
    print("\t".join([name, version, path, "; ".join(bins)]))
PY
  )

  append_manager \
    "uv" \
    "uv tools" \
    "$count" \
    "$(kb_of "$tool_dir")" \
    "$(kb_of "$cache")" \
    "$(join_existing_paths "$tool_dir")" \
    "$(join_existing_paths "$cache")" \
    "$(join_existing_paths "$HOME/.local/bin")" \
    "tools installed through uv"
}

collect_cargo() {
  command -v cargo >/dev/null 2>&1 || return 0

  log "Collecting Cargo inventory..."

  local cargo_home bin_dir registry_dir git_dir cargo_file count=0
  local name version size_kb path notes

  cargo_home="${CARGO_HOME:-$HOME/.cargo}"
  bin_dir="$cargo_home/bin"
  registry_dir="$cargo_home/registry"
  git_dir="$cargo_home/git"
  cargo_file="$TMP_DIR/cargo-install-list.txt"
  cargo install --list > "$cargo_file" 2>/dev/null || true

  while IFS=$'\t' read -r name version size_kb path notes; do
    [[ -z "$name" ]] && continue
    append_package "cargo" "Cargo" "crate" "$name" "$version" "$size_kb" "$path" "$notes"
    count=$((count + 1))
  done < <(
    python3 - "$cargo_file" "$bin_dir" <<'PY'
import os
import re
import sys

install_file = sys.argv[1]
bin_dir = sys.argv[2]
name = version = None
bins = []

def emit():
    if not name:
        return
    paths = [os.path.join(bin_dir, binary) for binary in bins]
    total_kb = 0
    for path in paths:
        try:
            total_kb += max(1, os.path.getsize(path) // 1024)
        except OSError:
            pass
    notes = "; ".join([f"bin: {binary}" for binary in bins])
    print("\t".join([name, version, str(total_kb), "; ".join(paths), notes]))

with open(install_file, "r", encoding="utf-8") as handle:
    for raw_line in handle:
        line = raw_line.rstrip("\n")
        match = re.match(r"^([^ ]+) v([^:]+):$", line)
        if match:
            emit()
            name, version = match.groups()
            bins = []
            continue
        if raw_line.startswith("    "):
            bins.append(raw_line.strip())

emit()
PY
  )

  append_manager \
    "cargo" \
    "Cargo" \
    "$count" \
    "$(kb_of "$bin_dir")" \
    "$(sum_kb_of "$registry_dir" "$git_dir")" \
    "$(join_existing_paths "$bin_dir")" \
    "$(join_existing_paths "$registry_dir" "$git_dir")" \
    "$(join_existing_paths "$bin_dir")" \
    "crate rows show installed binary sizes"
}

collect_gem() {
  command -v gem >/dev/null 2>&1 || return 0
  command -v ruby >/dev/null 2>&1 || return 0

  log "Collecting Ruby gem inventory..."

  local gem_dir gems_dir cache_dir bin_dir count=0
  local name version path bins

  gem_dir="$(gem env gemdir 2>/dev/null || true)"
  gems_dir="$gem_dir/gems"
  cache_dir="$gem_dir/cache"
  bin_dir="$(ruby -e 'require "rubygems"; puts Gem.bindir' 2>/dev/null || true)"

  while IFS=$'\t' read -r name version path bins; do
    [[ -z "$name" ]] && continue
    if [[ -n "$bins" ]]; then
      append_package "gem" "Ruby gems" "gem" "$name" "$version" "$(kb_of "$path")" "$path" "bins: $bins"
    else
      append_package "gem" "Ruby gems" "gem" "$name" "$version" "$(kb_of "$path")" "$path" ""
    fi
    count=$((count + 1))
  done < <(
    ruby - <<'RUBY'
require "rubygems"

Gem::Specification.sort_by(&:name).each do |spec|
  puts [spec.name, spec.version.to_s, spec.full_gem_path, spec.executables.join(", ")].join("\t")
end
RUBY
  )

  append_manager \
    "gem" \
    "Ruby gems" \
    "$count" \
    "$(kb_of "$gems_dir")" \
    "$(kb_of "$cache_dir")" \
    "$(join_existing_paths "$gems_dir")" \
    "$(join_existing_paths "$cache_dir")" \
    "$(join_existing_paths "$bin_dir")" \
    "gems available to the active Ruby installation"
}

collect_brew
collect_npm
collect_bun
collect_pip
collect_uv
collect_cargo
collect_gem

{
  head -n 1 "$PACKAGES_TSV"
  tail -n +2 "$PACKAGES_TSV" | sort -t "$(printf '\t')" -k1,1 -k4,4
} > "$TMP_DIR/packages.sorted.tsv"
mv "$TMP_DIR/packages.sorted.tsv" "$PACKAGES_TSV"

cp "$PACKAGES_TSV" "$OUT_DIR/packages.tsv"
cp "$MANAGERS_TSV" "$OUT_DIR/managers.tsv"
cp "$META_TSV" "$OUT_DIR/meta.tsv"

node "$BASE_DIR/render-report.js" "$PACKAGES_TSV" "$MANAGERS_TSV" "$META_TSV" "$OUT_DIR"
rm -f "$OUT_DIR/dashboard.html"

if [[ "$PRINT_REPORT" -eq 1 ]]; then
  cat "$OUT_DIR/report.txt"
fi
