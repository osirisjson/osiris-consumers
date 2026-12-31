#!/usr/bin/env bash
# OSIRIS JSON Consumers - fetch the pinned external test documents.
#
# The tests read documents other OSIRIS JSON repositories own, so they
# are fetched at a pinned commit instead of being committed here:
#
#   testdata/osiris/           OSIRIS JSON Producers golden documents
#   testdata/osiris-examples/  the official OSIRIS JSON v1.0 examples
#
# Both directories are git-ignored and are replaced on every run. Raise
# a pin in the same commit as the test changes the new documents need.
#
# Usage: ./scripts/fetch_fixtures.sh
set -euo pipefail

# OSIRIS JSON Producers 0.16.2
PRODUCERS_COMMIT=4b19a29dd336d82c74a2fe295e42ef67cd9d19c1
# OSIRIS JSON v1.0.0
EXAMPLES_COMMIT=60eed438976b29699a743efca35c31b8906e9644

cd "$(dirname "$0")/.."

work=testdata/.fetch
rm -rf "$work"
mkdir -p "$work"
trap 'rm -rf "$work"' EXIT

# fetch REPOSITORY COMMIT PATH DESTINATION EXPECTED_DOCUMENTS MATCH
fetch() {
  local repo=$1 commit=$2 path=$3 dest=$4 expected=$5 found
  mkdir "$work/$repo"
  curl --proto '=https' --proto-redir '=https' -fsSL --retry 3 -o "$work/$repo.tar.gz" \
    "https://github.com/osirisjson/$repo/archive/$commit.tar.gz"
  # Raw API captures can be named after a MAC address. Windows cannot
  # store a name with a colon, and no test here reads a capture.
  tar -xzf "$work/$repo.tar.gz" -C "$work/$repo" --strip-components=1 \
    --exclude='*:*' "$repo-$commit/$path"
  found=$(find "$work/$repo/$path" -name '*.json' | grep -c "$6" || true)
  if [[ "$found" -ne "$expected" ]]; then
    echo "$repo@$commit: found $found documents, want $expected" >&2
    exit 1
  fi
  rm -rf "$dest"
  mkdir -p "$(dirname "$dest")"
  mv "$work/$repo/$path" "$dest"
  echo "$dest: $found documents from $repo@$commit"
}

fetch osiris-producers "$PRODUCERS_COMMIT" testdata/osiris \
  testdata/osiris 46 /purpose/
fetch osiris "$EXAMPLES_COMMIT" examples \
  testdata/osiris-examples/examples 13 /v1.0/
