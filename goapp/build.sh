#!/usr/bin/env bash
# Builds ./app with PHP linked in. PHP comes from the php-embed release pinned
# below, downloaded into .php/ once; the binary then needs only the system C and C++ runtimes.
#
# php-embed publishes Linux arm64 builds for Laravel Cloud. Elsewhere, build
# your own (see github.com/laravel-recipes/php-embed) and either point
# PHP_EMBED_URL at your fork's releases or set PHP_EMBED_ARCHIVE to a local
# archive.
set -euo pipefail
cd "$(dirname "$0")"

PHP_EMBED_TAG=${PHP_EMBED_TAG:-php-8.4.28}
PHP_EMBED_SHA256=${PHP_EMBED_SHA256:-0456942666551f52f166d525b6bd2919de5ad4f5b3f04bf4a5b846efec3b721f}
PHP_EMBED_URL=${PHP_EMBED_URL:-https://github.com/laravel-recipes/php-embed/releases/download}

want=${PHP_EMBED_ARCHIVE:-$PHP_EMBED_SHA256}
if [ "$(cat .php/.source 2>/dev/null)" != "$want" ] || [ ! -f .php/lib/libphp.a ]; then
	rm -rf .php && mkdir .php
	if [ -n "${PHP_EMBED_ARCHIVE:-}" ]; then
		tar -xzf "$PHP_EMBED_ARCHIVE" -C .php --strip-components=1
	else
		version=${PHP_EMBED_TAG#php-}
		version=${version%-r*}
		curl -fsSL --retry 5 -o .php.tgz \
			"$PHP_EMBED_URL/$PHP_EMBED_TAG/php-embed-$version-linux-$(uname -m).tar.gz"
		echo "$PHP_EMBED_SHA256  .php.tgz" | sha256sum -c -
		tar -xzf .php.tgz -C .php --strip-components=1
		rm .php.tgz
	fi
	echo "$want" >.php/.source
fi

export PHP_EMBED_ROOT=$PWD/.php
# shellcheck disable=SC1091
. .php/php-embed.env
CGO_CFLAGS=$(eval echo "$PHP_EMBED_CFLAGS")
CGO_LDFLAGS=$(eval echo "$PHP_EMBED_LDFLAGS")
export CGO_ENABLED=1 CGO_CFLAGS CGO_LDFLAGS
go build -tags nowatcher,nomercure -trimpath -o app .
