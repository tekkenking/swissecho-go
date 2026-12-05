#!/usr/bin/env sh
# Print the path of the swissecho README for the version in this project's go.mod.
set -eu

if ! dir=$(go list -m -f '{{.Dir}}' github.com/tekkenking/swissecho-go 2>/dev/null) || [ -z "$dir" ]; then
	echo "swissecho is not a dependency of this project; run \`go get github.com/tekkenking/swissecho-go\`" >&2
	exit 1
fi

echo "$dir/README.md"
