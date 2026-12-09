#!/usr/bin/env bash
# Laravel Cloud's build command. Cloud's Go image has no PHP and ships only
# this directory to the instances, so this builds ./app with PHP linked in
# (build.sh), downloads WP-CLI, and copies the WordPress site next to the
# binary as .wordpress, where it looks.
set -euo pipefail
cd "$(dirname "$0")"

./build.sh

WP_CLI_VERSION=3.0.1
WP_CLI_SHA256=9fa301a5a49818abc77f5a0c70656978487cefc53150c1abc3ac2562d733a161
curl -fsSL --retry 5 -o wp-cli.phar \
	"https://github.com/wp-cli/wp-cli/releases/download/v$WP_CLI_VERSION/wp-cli-$WP_CLI_VERSION.phar"
echo "$WP_CLI_SHA256  wp-cli.phar" | sha256sum -c -

rm -rf .wordpress && cp -a ../wordpress .wordpress

# PHP is inside ./app now; the libraries and headers would only weigh down the deploy.
rm -rf .php/lib .php/include
