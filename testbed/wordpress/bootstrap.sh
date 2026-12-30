#!/bin/sh
set -eu

wp_safe() { wp --skip-plugins --skip-themes "$@"; }

if ! wp_safe core is-installed >/dev/null 2>&1; then
    wp_safe core install \
        --url="http://127.0.0.1:${WP_LAB_PORT:-8880}" \
        --title="ARTEX WordPress Plugin Lab" \
        --admin_user="$LAB_ADMIN_USER" \
        --admin_password="$LAB_ADMIN_PASSWORD" \
        --admin_email="admin@artex.test" --skip-email
    wp_safe plugin delete akismet hello
    wp_safe option update blog_public 0
    wp_safe option update timezone_string Asia/Seoul
    wp_safe rewrite structure '/%postname%/' --hard
fi

wp_safe eval-file /lab/seed.php
wp_safe core version
wp_safe plugin list --fields=name,status,version --format=table
