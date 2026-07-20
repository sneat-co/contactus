#!/usr/bin/env sh
# Keep the Contactus conversational facade adapter exercised by a numeric,
# non-decreasing focused coverage floor.
set -eu

repo_root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
cd "$repo_root/backend"

floor=$(tr -d '[:space:]' < botservice4contactus/coverage_floor.txt)
coverage=$(go test -cover ./botservice4contactus | awk '/coverage:/{ value=$(NF-2); sub(/%/, "", value); print value }')
if [ -z "$coverage" ]; then
	echo "could not determine Contactus conversation adapter coverage" >&2
	exit 1
fi
if ! awk -v coverage="$coverage" -v floor="$floor" 'BEGIN { exit !(coverage >= floor) }'; then
	echo "Contactus conversation adapter coverage ${coverage}% is below floor ${floor}%" >&2
	exit 1
fi
printf 'Contactus conversation adapter coverage passed (coverage %s%%; floor %s%%).\n' "$coverage" "$floor"
