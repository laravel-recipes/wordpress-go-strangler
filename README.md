# WordPress inside Laravel for Go

An unchanged WordPress site (WordPress 7.2 with Yoast SEO, Contact Form 7 and Redirection) runs inside a Laravel for Go app (go.laravel.com v0.2.0, no framework changes) through FrankenPHP. Go routes win, and everything else, including wp-admin, falls through to WordPress. The layout copies the Laravel strangler template: `wordpress/` is the site, `goapp/` is the new side.

- `goapp/wordpress/` embeds WordPress (classic mode, with nginx's usual WordPress rules). It also reads `wp-config.php` and checks WordPress's `wordpress_logged_in_*` cookie in Go: the HMAC from the site's salts, then the session token in `session_tokens`. It makes and checks WordPress nonces, and fetches rendered pages through the REST API in-process.
- `goapp/handlers/pages/` serves `/about/` from Go: Go's layout and login check, with WordPress's rendered content and Yoast's `<head>`.
- `goapp/commands/commands.go` runs WordPress's due cron events every minute (`DISABLE_WP_CRON` is set) and makes `app wp …` run WP-CLI with the embedded PHP.

## Run it

```bash
cd goapp
PHP_EMBED_ARCHIVE=../dist/php-embed-8.4.28-linux-x86_64.tar.gz ./build.sh   # or a php-embed release on arm64
cp .env.example .env    # DATABASE_URL=mariadb://wp:wp@127.0.0.1:3306/wordpress, APP_KEY, CACHE_STORE=memory
./app wp core install --url=https://your.host --title=Site --admin_user=admin --admin_email=you@example.com
PORT=8000 ./run.sh      # web
./schedule.sh           # scheduler, including wp-cron
```

The PHP archive is a slim x86_64 build of php-embed with only WordPress's extensions:
`EXTENSIONS=bcmath,ctype,curl,dom,exif,fileinfo,filter,gd,iconv,mbstring,mysqli,mysqlnd,opcache,openssl,pcntl,phar,posix,session,simplexml,sodium,tokenizer,xml,xmlreader,xmlwriter,zip,zlib ./build.sh 8.4`
(about 13 minutes on 2 cores).

## Things the Go side has to do for WordPress

- **Keep trailing slashes.** Laravel for Go trims them before routing, but WordPress permalinks end in one, so `/about/` would loop forever. The fallthrough handler and ported pages restore the path the visitor sent (`wordpress.Untrimmed`).
- **Read WordPress cookies raw.** `EncryptCookies` drops every cookie it can't decrypt, so the auth check reads the header itself.
- **Trust the proxy that ends TLS.** Otherwise Laravel for Go strips `X-Forwarded-Proto`, and WordPress, which knows HTTPS only from `$_SERVER['HTTPS']`, redirects to itself.
- **Drop `--no-interaction` for WP-CLI.** The scheduler adds it to every command, and WP-CLI reads it as `--interaction=false`.
