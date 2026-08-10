#!/bin/sh
# Refreshes the vendored front end libraries. They are committed rather than pulled
# from a CDN at runtime so the site keeps working when unpkg is unreachable or blocked,
# and so no visitor address is disclosed to a third party.
set -eu

HTMX_VERSION="2.0.8"

directory="$(CDPATH= cd -- "$(dirname -- "$0")/../static/vendor" && pwd)"

fetch() {
	echo "fetching $1"
	curl -fsSL "$1" -o "$2"
}

fetch "https://unpkg.com/htmx.org@${HTMX_VERSION}/dist/htmx.min.js" "$directory/htmx.min.js"
fetch "https://raw.githubusercontent.com/bigskysoftware/htmx/master/LICENSE" "$directory/LICENSE.htmx.txt"

echo
echo "htmx ${HTMX_VERSION}"
echo "update the versions recorded in NOTICE if you changed them here"
