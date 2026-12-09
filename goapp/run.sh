#!/usr/bin/env bash
# Serves the site; PORT defaults to 8000. WORDPRESS_PATH is the unchanged
# WordPress install that answers every route Go hasn't claimed.
set -euo pipefail
cd "$(dirname "$0")"
export PHPRC="$PWD/php.ini"
export WORDPRESS_PATH="${WORDPRESS_PATH:-$(cd ../wordpress && pwd)}"
exec ./app serve --host 0.0.0.0 --port "${PORT:-8000}"
