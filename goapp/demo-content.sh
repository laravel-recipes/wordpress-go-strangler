#!/usr/bin/env bash
# Installs the demo site into an empty database: WordPress at APP_URL, an
# admin and an editor, pretty permalinks, the three plugins, and the Home,
# About and Contact pages with a Redirection rule from /about-us.
#
#   ADMIN_PASSWORD=... EDITOR_PASSWORD=... ./demo-content.sh
#
# It runs WP-CLI through ./app, so it works wherever the app does, Laravel
# Cloud included (as a one-off command). It stops if WordPress is installed.
set -euo pipefail
cd "$(dirname "$0")"
wp() { ./app wp "$@"; }

if wp core is-installed 2>/dev/null; then
	echo "WordPress is already installed."
	exit 0
fi

wp core install --url="${APP_URL:?}" --title="Acme Plumbing" --admin_user=admin \
	--admin_password="${ADMIN_PASSWORD:?}" --admin_email=admin@example.com --skip-email
wp user create ed ed@example.com --role=editor --display_name=Ed --user_pass="${EDITOR_PASSWORD:?}"
# Not `wp rewrite structure`: it reruns WP-CLI in a child process through
# PHP_BINARY, which embedded PHP leaves empty.
wp option update permalink_structure '/%postname%/'
wp rewrite flush
wp plugin activate wordpress-seo contact-form-7 redirection
# Redirection creates its tables in its setup wizard, which activating from
# the command line skips.
wp redirection database install

form=$(wp post list --post_type=wpcf7_contact_form --field=ID | head -1)
about=$(wp post create --post_type=page --post_status=publish --post_title="About us" --post_name=about --porcelain --post_content='<!-- wp:paragraph --><p>Acme Plumbing has fixed leaks across Zurich since 1987. We are a family business with <strong>twelve licensed plumbers</strong> and a 24-hour emergency line.</p><!-- /wp:paragraph -->
<!-- wp:heading --><h2 class="wp-block-heading">What we do</h2><!-- /wp:heading -->
<!-- wp:list --><ul class="wp-block-list"><!-- wp:list-item --><li>Emergency repairs, day and night</li><!-- /wp:list-item --><!-- wp:list-item --><li>Bathroom and kitchen installations</li><!-- /wp:list-item --><!-- wp:list-item --><li>Boiler servicing</li><!-- /wp:list-item --></ul><!-- /wp:list -->
<!-- wp:quote --><blockquote class="wp-block-quote"><!-- wp:paragraph --><p>They came at 3am and had the water off in ten minutes.</p><!-- /wp:paragraph --><cite>A customer in Oerlikon</cite></blockquote><!-- /wp:quote -->
<!-- wp:shortcode -->[caption width="300"]Shortcodes still render: this caption comes from a WordPress shortcode.[/caption]<!-- /wp:shortcode -->')
wp post meta update "$about" _yoast_wpseo_title "About Acme Plumbing, Zurich plumbers since 1987"
wp post meta update "$about" _yoast_wpseo_metadesc "Family plumbers in Zurich since 1987, with a 24-hour emergency line."
wp post create --post_type=page --post_status=publish --post_title=Contact --post_name=contact \
	--post_content="<!-- wp:paragraph --><p>Send us a message and we will call you back.</p><!-- /wp:paragraph -->[contact-form-7 id=\"$form\"]"
home=$(wp post create --post_type=page --post_status=publish --post_title=Home --post_name=home --porcelain \
	--post_content='<!-- wp:paragraph --><p>Welcome to Acme Plumbing. Read <a href="/about/">about us</a> or <a href="/contact/">get in touch</a>.</p><!-- /wp:paragraph -->')
wp option update show_on_front page
wp option update page_on_front "$home"
wp post delete "$(wp post list --post_type=page --name=sample-page --field=ID)" --force
wp eval 'Red_Item::create(["url" => "/about-us", "action_data" => ["url" => "/about/"], "action_type" => "url", "action_code" => 301, "match_type" => "url", "group_id" => 1]);'
echo "Demo site installed at $APP_URL"
