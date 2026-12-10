# WordPress inside Laravel for Go

An unchanged WordPress site (WordPress 7.2 with Yoast SEO, Contact Form 7 and Redirection) runs inside a Laravel for Go app (go.laravel.com v0.2.0, no framework changes) through FrankenPHP. Go routes win, and everything else, including wp-admin, falls through to WordPress. The layout copies the Laravel strangler template: `wordpress/` is the site, `goapp/` is the new side. On Laravel Cloud it answers at https://wp-origin.laravel.recipes, behind the [Laravel CMS](https://github.com/laravel-recipes/laravel-cms), which serves https://wordpress.laravel.recipes and sends WordPress what it can't serve yet. Go's own `/about/` page answers only on the origin host now.

- `goapp/wordpress/` embeds WordPress (classic mode, with nginx's usual WordPress rules). It also reads `wp-config.php` and checks WordPress's `wordpress_logged_in_*` cookie in Go: the HMAC from the site's salts, then the session token in `session_tokens`. It makes and checks WordPress nonces, and fetches rendered pages through the REST API in-process.
- `goapp/handlers/pages/` serves `/about/` from Go: Go's layout and login check, with WordPress's rendered content and Yoast's `<head>`.
- To replace WordPress entirely, put the [Laravel CMS](https://github.com/laravel-recipes/laravel-cms) in front of this app (or any WordPress host) with its `WORDPRESS_URL`. The CMS serves the pages it has imported and sends WordPress everything else, until no page needs WordPress. Embedding the old app in the same process, as here, suits apps that stay, such as a Laravel PHP app moving one hot route to Go.
- `goapp/commands/commands.go` runs WordPress's due cron events every minute (`DISABLE_WP_CRON` is set) and makes `app wp …` run WP-CLI with the embedded PHP.

`wordpress/wp-config.php` reads the database URL, the salts and the site URL from the environment, and the Go side reads the same variables, so nothing secret is committed.

## Run it

```bash
cd goapp
PHP_EMBED_ARCHIVE=../dist/php-embed-8.4.28-linux-x86_64.tar.gz ./build.sh   # on arm64, plain ./build.sh downloads php-embed
cp .env.example .env    # fill in APP_KEY and the WP_* salts
ADMIN_PASSWORD=... EDITOR_PASSWORD=... ./demo-content.sh   # installs the demo site
PORT=8000 ./run.sh      # web
./schedule.sh           # scheduler, including wp-cron
```

## Deploy to Laravel Cloud

| Setting | Value |
| --- | --- |
| Application root directory | `goapp` |
| Build command | `./cloud-build.sh` |
| Start command | `./app` |
| Deploy command | `if ./app wp core is-installed; then ./app wp core update-db; fi` |
| Resources | a Laravel MySQL database |
| Scheduler | On (runs wp-cron) |
| Variables | `APP_URL`, the eight `WP_*` salts, `SESSION_DRIVER=cookie`, `CACHE_STORE=memory`, `QUEUE_CONNECTION=sync`, and `ORIGIN_HOST` when a proxy such as the CMS reaches WordPress on its own hostname |
| Custom domain | Required, with **Path blocking** off in the environment's Firewall tab |

Then install the site with a one-off command: `ADMIN_PASSWORD=... EDITOR_PASSWORD=... ./demo-content.sh`.

**WordPress needs a custom domain on Cloud.** Cloud's edge always blocks `/wp-admin`, `/wp-login.php`, `/wp-content`, `/wp-includes`, `/wp-json` and `.php` URLs on the `*.laravel.cloud` domain, with a 404 that never reaches the app. On that domain the Go page and WordPress's front-end pages answer, but the admin, login and theme assets don't. Path blocking can be turned off only for custom domains.

**Behind a proxy, WordPress needs its own hostname and a header for the site's.** Cloud's edge routes by `Host` and overwrites `X-Forwarded-Host`, so the CMS calls `wp-origin.laravel.recipes` (named in `ORIGIN_HOST`, which production otherwise refuses) and sends the public host in `X-Site-Host`. The Go app hands that host to WordPress only when it matches `APP_URL`, so WordPress's links and login redirects stay on the public domain. Both domains are custom domains, with path blocking off.

**Uploads don't survive a deploy.** Cloud's disk is per instance and replaced on each deploy, so a real site needs its media on object storage (an S3 offload plugin). This demo doesn't upload media.

The PHP archive is a slim x86_64 build of php-embed with only WordPress's extensions:
`EXTENSIONS=bcmath,ctype,curl,dom,exif,fileinfo,filter,gd,iconv,mbstring,mysqli,mysqlnd,opcache,openssl,pcntl,phar,posix,session,simplexml,sodium,tokenizer,xml,xmlreader,xmlwriter,zip,zlib ./build.sh 8.4`
(about 13 minutes on 2 cores).

## Things the Go side has to do for WordPress

- **Keep trailing slashes.** Laravel for Go trims them before routing, but WordPress permalinks end in one, so `/about/` would loop forever. The fallthrough handler and ported pages restore the path the visitor sent (`wordpress.Untrimmed`).
- **Read WordPress cookies raw.** `EncryptCookies` drops every cookie it can't decrypt, so the auth check reads the header itself.
- **Trust the proxy that ends TLS.** Otherwise Laravel for Go strips `X-Forwarded-Proto`, and WordPress, which knows HTTPS only from `$_SERVER['HTTPS']`, redirects to itself.
- **Drop `--no-interaction` for WP-CLI.** The scheduler adds it to every command, and WP-CLI reads it as `--interaction=false`.
- **Avoid WP-CLI commands that rerun WP-CLI.** Embedded PHP has no `PHP_BINARY`, so commands such as `wp rewrite structure` fail at their child process. `demo-content.sh` sets the option and runs `wp rewrite flush` instead.
- **Clear Cloud's `DB_CONNECTION`.** Cloud sets `DB_CONNECTION=mysql` for Laravel PHP, and Laravel for Go has no connection by that name.
