<?php
/**
 * Every setting comes from the environment, so the same site runs locally
 * (goapp/.env) and on Laravel Cloud. The Go side reads the salts and the site
 * URL from the same variables (goapp/wordpress/config.go evaluates the
 * define( 'X', getenv( 'Y' ) ) lines below).
 */

// DATABASE_URL, as Laravel Cloud and the Go side use it: mysql://user:pass@host:port/name
$db = parse_url( (string) getenv( 'DATABASE_URL' ) ) ?: array();
define( 'DB_NAME', isset( $db['path'] ) ? ltrim( $db['path'], '/' ) : 'wordpress' );
define( 'DB_USER', isset( $db['user'] ) ? urldecode( $db['user'] ) : 'wp' );
define( 'DB_PASSWORD', isset( $db['pass'] ) ? urldecode( $db['pass'] ) : '' );
define( 'DB_HOST', ( $db['host'] ?? '127.0.0.1' ) . ':' . ( $db['port'] ?? 3306 ) );
define( 'DB_CHARSET', 'utf8mb4' );
define( 'DB_COLLATE', '' );
unset( $db );

define( 'AUTH_KEY', getenv( 'WP_AUTH_KEY' ) );
define( 'SECURE_AUTH_KEY', getenv( 'WP_SECURE_AUTH_KEY' ) );
define( 'LOGGED_IN_KEY', getenv( 'WP_LOGGED_IN_KEY' ) );
define( 'NONCE_KEY', getenv( 'WP_NONCE_KEY' ) );
define( 'AUTH_SALT', getenv( 'WP_AUTH_SALT' ) );
define( 'SECURE_AUTH_SALT', getenv( 'WP_SECURE_AUTH_SALT' ) );
define( 'LOGGED_IN_SALT', getenv( 'WP_LOGGED_IN_SALT' ) );
define( 'NONCE_SALT', getenv( 'WP_NONCE_SALT' ) );

// The site answers on whatever URL it's deployed to, not the one it was
// installed under.
if ( getenv( 'APP_URL' ) ) {
	define( 'WP_HOME', getenv( 'APP_URL' ) );
	define( 'WP_SITEURL', getenv( 'APP_URL' ) );
}

$table_prefix = 'wp_';

define( 'WP_DEBUG', false );

// The Go app's scheduler runs WordPress's due cron events every minute
// (goapp/commands/commands.go), so page loads don't fire wp-cron.
define( 'DISABLE_WP_CRON', true );

if ( ! defined( 'ABSPATH' ) ) {
	define( 'ABSPATH', __DIR__ . '/' );
}
require_once ABSPATH . 'wp-settings.php';
