#!/usr/bin/env bash
# Runs the whole schedule every minute, WordPress's due cron events included.
# This replaces wp-cron's page-load trigger (DISABLE_WP_CRON is set).
set -euo pipefail
cd "$(dirname "$0")"
export PHPRC="$PWD/php.ini"
export WORDPRESS_PATH="${WORDPRESS_PATH:-$(cd ../wordpress && pwd)}"
exec ./app schedule:work
