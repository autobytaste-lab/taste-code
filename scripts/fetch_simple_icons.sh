#!/usr/bin/env bash
#
# fetch_simple_icons.sh — download curated brand icons from simple-icons.
#
# Source: https://github.com/simple-icons/simple-icons  (icons are CC0)
#
# Two slug sets are downloaded:
#   1. FILE_ICON_SLUGS      → clients/flutter/tastecode_ui/assets/file_icons/
#      Brand icons used by lib/src/domain/file_icon.dart for per-language
#      file icons.
#   2. MARKETPLACE_SLUGS    → clients/flutter/tastecode_ui/assets/mcp_marketplace_icons/
#      Refreshes the existing MCP marketplace brand icons in place. Filenames
#      are preserved so the matcher map in mcp_marketplace_models.dart needs
#      no changes.
#
# Idempotent: skips files that already exist unless --force is passed.
# Fails loudly (non-zero exit) on any 404 so renamed slugs surface immediately.
#
# Usage:
#   scripts/fetch_simple_icons.sh           # download missing icons
#   scripts/fetch_simple_icons.sh --force   # re-download all icons

set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
FLUTTER_ASSETS="$REPO_ROOT/clients/flutter/tastecode_ui/assets"
FILE_ICONS_DIR="$FLUTTER_ASSETS/file_icons"
MARKETPLACE_DIR="$FLUTTER_ASSETS/mcp_marketplace_icons"
BASE_URL="https://raw.githubusercontent.com/simple-icons/simple-icons/master/icons"

FORCE=0
if [[ "${1:-}" == "--force" ]]; then
  FORCE=1
fi

# Maps a simple-icons slug to the local filename used in the repo. Most slugs
# map 1:1, but a few local names differ from upstream (e.g. upstream renamed
# "vue" → "vuedotjs"); we keep the local name stable so Dart asset paths and
# the marketplace matcher map never need to change.
# Format: "upstream_slug:local_name"

FILE_ICON_SLUGS=(
  # Web
  "html5:html5"
  "css:css"
  "sass:sass"
  "less:less"
  "stylus:stylus"
  "pug:pug"
  "handlebarsdotjs:handlebarsdotjs"
  # JavaScript / TypeScript / runtimes
  "javascript:javascript"
  "typescript:typescript"
  "coffeescript:coffeescript"
  "nodedotjs:nodedotjs"
  "deno:deno"
  "bun:bun"
  "vite:vite"
  "webpack:webpack"
  "rollupdotjs:rollupdotjs"
  "babel:babel"
  "jest:jest"
  "vitest:vitest"
  "esbuild:esbuild"
  "eslint:eslint"
  "prettier:prettier"
  # Mobile / client frameworks
  "dart:dart"
  "flutter:flutter"
  "kotlin:kotlin"
  "swift:swift"
  # JVM
  "openjdk:openjdk"
  "scala:scala"
  "clojure:clojure"
  "apachegroovy:apachegroovy"
  "apachemaven:apachemaven"
  "gradle:gradle"
  # .NET (no dedicated C# icon upstream; dotnet covers the ecosystem)
  "dotnet:dotnet"
  "fsharp:fsharp"
  # Systems / native
  "go:go"
  "rust:rust"
  "c:c"
  "cplusplus:cplusplus"
  "zig:zig"
  "fortran:fortran"
  "nim:nim"
  "crystal:crystal"
  # Scripting / dynamic
  "python:python"
  "ruby:ruby"
  "php:php"
  "perl:perl"
  "lua:lua"
  "r:rdotio"
  "julia:julia"
  # Functional
  "elixir:elixir"
  "erlang:erlang"
  "haskell:haskell"
  "ocaml:ocaml"
  "elm:elm"
  # Web frameworks
  "vuedotjs:vuedotjs"
  "react:react"
  "svelte:svelte"
  "angular:angular"
  "astro:astro"
  "nuxt:nuxt"
  "nextdotjs:nextdotjs"
  "rubyonrails:rubyonrails"
  "spring:spring"
  # Data / query
  "graphql:graphql"
  "postgresql:postgresql"
  "sqlite:sqlite"
  "redis:redis"
  "mongodb:mongodb"
  "mysql:mysql"
  "elasticsearch:elasticsearch"
  # Markup / config
  "yaml:yaml"
  "toml:toml"
  # DevOps / infra
  "docker:docker"
  "terraform:terraform"
  "ansible:ansible"
  "puppet:puppet"
  "helm:helm"
  "kubernetes:kubernetes"
  "pulumi:pulumi"
  "vagrant:vagrant"
  "argo:argo"
  # CI / VCS
  "git:git"
  "github:github"
  "gitlab:gitlab"
  "githubactions:githubactions"
  "circleci:circleci"
  "travisci:travisci"
  "jenkins:jenkins"
  # Package managers / locks
  "npm:npm"
  "yarn:yarn"
  "pnpm:pnpm"
  "composer:composer"
  "poetry:poetry"
  "pypi:pypi"
  # Cloud / hosting
  "cloudflare:cloudflare"
  "vercel:vercel"
  "netlify:netlify"
  "railway:railway"
  "supabase:supabase"
  # Productivity / docs
  "notion:notion"
  "figma:figma"
  "googledrive:googledrive"
  "googlechrome:googlechrome"
  "atlassian:atlassian"
  "jira:jira"
  "confluence:confluence"
  "stripe:stripe"
  # Shells
  "gnubash:gnubash"
  # Editors / config
  "gnuemacs:gnuemacs"
  "vim:vim"
  "neovim:neovim"
)

MARKETPLACE_SLUGS=(
  "github:github"
  "gitlab:gitlab"
  "vercel:vercel"
  "netlify:netlify"
  "railway:railway"
  "supabase:supabase"
  "notion:notion"
  "googledrive:googledrive"
  "googlechrome:googlechrome"
  "atlassian:atlassian"
  "jira:jira"
  "confluence:confluence"
  "figma:figma"
  "postgresql:postgresql"
  "sqlite:sqlite"
  "cloudflare:cloudflare"
  "docker:docker"
  "stripe:stripe"
)

download_set() {
  local label="$1"
  local dest_dir="$2"
  shift 2
  local slugs=("$@")

  mkdir -p "$dest_dir"
  echo "==> $label → $dest_dir (${#slugs[@]} slugs)"

  local failed=()
  for entry in "${slugs[@]}"; do
    local upstream="${entry%%:*}"
    local local_name="${entry##*:}"
    local out="$dest_dir/$local_name.svg"

    if [[ -f "$out" && $FORCE -eq 0 ]]; then
      echo "    ✓ $local_name (exists, skipped)"
      continue
    fi

    local url="$BASE_URL/$upstream.svg"
    local http_code
    http_code="$(curl -fsSL -w '%{http_code}' -o "$out" "$url" 2>/dev/null || true)"

    if [[ "$http_code" == "200" && -s "$out" ]]; then
      echo "    ↓ $local_name ($upstream)"
    else
      rm -f "$out"
      echo "    ✗ $local_name ($upstream) — HTTP $http_code"
      failed+=("$upstream")
    fi
  done

  if [[ ${#failed[@]} -gt 0 ]]; then
    echo ""
    echo "ERROR: ${#failed[@]} slug(s) failed for $label:"
    printf '       - %s\n' "${failed[@]}"
    echo "       These slugs may have been renamed upstream. Fix the list in $0."
    return 1
  fi
  echo "    done."
}

download_set "file icons" "$FILE_ICONS_DIR" "${FILE_ICON_SLUGS[@]}"
download_set "marketplace icons" "$MARKETPLACE_DIR" "${MARKETPLACE_SLUGS[@]}"

echo ""
echo "==> all icons fetched."
