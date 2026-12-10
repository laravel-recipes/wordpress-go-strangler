# WordPress inside Laravel for Go

An unchanged WordPress site (WordPress 7.2 with Yoast SEO, Contact Form 7 and Redirection) runs inside a Laravel for Go app (go.laravel.com v0.2.0, no framework changes) through FrankenPHP. Go routes win, and everything else, including wp-admin, falls through to WordPress. The layout copies the Laravel strangler template: `wordpress/` is the site, `goapp/` is the new side. It runs on Laravel Cloud at https://wordpress.laravel.recipes, where `/about/` is the page Go serves.

- `goapp/wordpress/` embeds WordPress (classic mode, with nginx's usual WordPress rules). It also reads `wp-config.php` and checks WordPress's `wordpress_logged_in_*` cookie in Go: the HMAC from the site's salts, then the session token in `session_tokens`. It makes and checks WordPress nonces, and fetches rendered pages through the REST API in-process.
- `goapp/handlers/pages/` serves `/about/` from Go: Go's layout and login check, with WordPress's rendered content and Yoast's `<head>`.
- `goapp/cms/` puts the [Laravel CMS](https://github.com/laravel-recipes/laravel-cms) in front of WordPress when `CMS_URL` is set. Each plain page view (a GET or HEAD with no query string, outside `/wp-*` and `.php`) goes to the CMS first, without the visitor's cookies. WordPress answers instead when the CMS returns 404 or 5xx, flags the page with `X-Cms-Unrendered` (a shortcode or block it can't render yet, such as Contact Form 7's form), or doesn't answer. The CMS's session cookies are dropped. Responses say who served them in `X-Served-By`: `go`, `cms`, `php` or `php-static`.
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

To put the CMS in front, run it and its scheduler (which re-imports every minute) from `../laravel-cms`, then set `CMS_URL=http://127.0.0.1:8100` in `goapp/.env` and restart the web process. Without `CMS_URL`, WordPress serves every unclaimed page as before.

## Deploy to Laravel Cloud

| Setting | Value |
| --- | --- |
| Application root directory | `goapp` |
| Build command | `./cloud-build.sh` |
| Start command | `./app` |
| Deploy command | `if ./app wp core is-installed; then ./app wp core update-db; fi` |
| Resources | a Laravel MySQL database |
| Scheduler | On (runs wp-cron) |
| Variables | `APP_URL`, the eight `WP_*` salts, `SESSION_DRIVER=cookie`, `CACHE_STORE=memory`, `QUEUE_CONNECTION=sync` |
| Custom domain | Required, with **Path blocking** off in the environment's Firewall tab |

Then install the site with a one-off command: `ADMIN_PASSWORD=... EDITOR_PASSWORD=... ./demo-content.sh`.

**WordPress needs a custom domain on Cloud.** Cloud's edge always blocks `/wp-admin`, `/wp-login.php`, `/wp-content`, `/wp-includes`, `/wp-json` and `.php` URLs on the `*.laravel.cloud` domain, with a 404 that never reaches the app. On that domain the Go page and WordPress's front-end pages answer, but the admin, login and theme assets don't. Path blocking can be turned off only for custom domains.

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
