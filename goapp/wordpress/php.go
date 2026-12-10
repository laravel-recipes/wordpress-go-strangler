// Package wordpress runs the WordPress site a Laravel for Go app is replacing,
// embedded in the same process through FrankenPHP, and reads what the Go side
// needs from it natively: the site's salts, its login cookie and its nonces.
package wordpress

import (
	"crypto/tls"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/dunglas/frankenphp"
	"github.com/joho/godotenv"
)

// Site is the embedded WordPress install. PHP serves every request the Go app
// hasn't claimed, the way WordPress's usual nginx config does.
type Site struct {
	Root   string
	PHP    http.Handler
	config *Config
}

// Boot readies the process for WordPress and starts PHP. Call it first thing
// in main:
//
//	site, stop := wordpress.Boot(slog.Default())
//	defer stop()
//
// It finds php.ini, the site (.wordpress) and wp-cli.phar next to the
// executable when PHPRC, WORDPRESS_PATH and WP_CLI_PHAR aren't set, and runs
// `app wp <command>` with the embedded PHP and exits, so this binary is the
// site's only CLI. It exits the process if PHP can't start.
func Boot(logger *slog.Logger) (*Site, func()) {
	// WordPress's wp-config.php reads its settings with getenv(), so .env
	// has to reach the process environment, not only Laravel's config.
	_ = godotenv.Load()
	if exe, err := os.Executable(); err == nil {
		for name, file := range map[string]string{"PHPRC": "php.ini", "WORDPRESS_PATH": ".wordpress", "WP_CLI_PHAR": "wp-cli.phar"} {
			path := filepath.Join(filepath.Dir(exe), file)
			if _, err := os.Stat(path); err == nil && os.Getenv(name) == "" {
				os.Setenv(name, path)
			}
		}
	}
	root, err := filepath.Abs(os.Getenv("WORDPRESS_PATH"))
	if err != nil {
		logger.Error("find WordPress", "error", err)
		os.Exit(1)
	}

	if len(os.Args) > 1 && os.Args[1] == "wp" {
		phar := os.Getenv("WP_CLI_PHAR")
		// The scheduler adds --no-interaction for artisan-style commands;
		// WP-CLI reads it as --interaction=false and refuses it.
		args := slices.DeleteFunc(slices.Clone(os.Args[2:]), func(a string) bool { return a == "--no-interaction" })
		os.Exit(frankenphp.ExecuteScriptCLI(phar, append([]string{"wp", phar, "--path=" + root}, args...)))
	}

	config, err := ReadConfig(root)
	if err != nil {
		logger.Error("read wp-config.php", "error", err)
		os.Exit(1)
	}

	server, err := frankenphp.NewServer(root, frankenphp.WithServerLogger(logger))
	if err == nil {
		err = frankenphp.Init(frankenphp.WithServer(server), frankenphp.WithLogger(logger))
	}
	if err != nil {
		logger.Error("start PHP", "error", err)
		os.Exit(1)
	}

	return &Site{Root: root, PHP: handler(server, root, logger), config: config}, frankenphp.Shutdown
}

// Untrimmed returns r with the path the visitor sent. Laravel for Go trims
// trailing slashes before routing, as Laravel PHP's .htaccess does, but every
// WordPress permalink ends in one: WordPress would redirect /about to
// /about/, which Go trims again, forever. RequestURI is left as sent.
func Untrimmed(r *http.Request) *http.Request {
	sent, err := url.ParseRequestURI(r.RequestURI)
	if err != nil || r.RequestURI == "" || sent.EscapedPath() == r.URL.EscapedPath() {
		return r
	}
	r = r.Clone(r.Context())
	r.URL.Path, r.URL.RawPath = sent.Path, sent.RawPath
	return r
}

// handler serves WordPress in classic mode (a fresh PHP request each time),
// with nginx's usual WordPress rules: existing files are served as they are,
// existing .php files run, a directory runs its index.php, and everything
// else runs /index.php with the original URI, which WordPress routes itself.
func handler(server *frankenphp.Server, root string, logger *slog.Logger) http.Handler {
	files := http.FileServer(http.Dir(root))
	site, _ := url.Parse(os.Getenv("APP_URL"))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r = Untrimmed(r)
		// A proxy in front of WordPress, such as the Laravel CMS, reaches it
		// on another hostname and names the site's in X-Site-Host (Laravel
		// Cloud's edge overwrites X-Forwarded-Host). WordPress builds links
		// such as login redirects from the host, so take it, but only when
		// it's the site's: anyone can send the header.
		if forwarded := r.Header.Get("X-Site-Host"); site != nil && forwarded != "" && forwarded == site.Host && r.Host != forwarded {
			r = r.Clone(r.Context())
			r.Host = forwarded
		}
		path := filepath.Clean("/" + r.URL.Path)
		if strings.Contains(path, "/.") {
			// .htaccess, .user.ini, .git...
			http.NotFound(w, r)
			return
		}
		script := "/index.php"
		full := filepath.Join(root, filepath.FromSlash(path))
		if info, err := os.Stat(full); err == nil {
			switch {
			case info.IsDir():
				if !strings.HasSuffix(r.URL.Path, "/") {
					target := r.URL.Path + "/"
					if r.URL.RawQuery != "" {
						target += "?" + r.URL.RawQuery
					}
					http.Redirect(w, r, target, http.StatusMovedPermanently)
					return
				}
				if _, err := os.Stat(filepath.Join(full, "index.php")); err == nil {
					script = strings.TrimSuffix(path, "/") + "/index.php"
				}
			case strings.HasSuffix(path, ".php"):
				script = path
			default:
				w.Header().Set("X-Served-By", "php-static")
				files.ServeHTTP(w, r)
				return
			}
		}

		w.Header().Set("X-Served-By", "php")
		front := r.Clone(r.Context())
		front.URL.Path, front.URL.RawPath = script, ""
		// TLS ends at the proxy in front of the app. WordPress's is_ssl()
		// reads $_SERVER['HTTPS'], which FrankenPHP sets only for a TLS
		// request, so mark it as one, as nginx's fastcgi_param HTTPS would.
		if front.TLS == nil && r.Header.Get("X-Forwarded-Proto") == "https" {
			front.TLS = &tls.ConnectionState{}
		}
		if err := server.ServeHTTP(w, front, frankenphp.WithOriginalRequest(r)); err != nil {
			logger.Error("PHP request failed", "path", r.URL.Path, "error", err)
		}
	})
}
