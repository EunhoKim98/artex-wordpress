<?php
/**
 * Plugin Name: ARTEX Lab Helpers
 * Description: Local mail capture and stable plugin/core versions for the testbed.
 */

defined('ABSPATH') || exit;

add_filter('auto_update_plugin', '__return_false');
add_filter('auto_update_theme', '__return_false');
add_filter('automatic_updater_disabled', '__return_true');

add_action('phpmailer_init', static function ($mailer) {
    $mailer->isSMTP();
    $mailer->Host = 'mailpit';
    $mailer->Port = 1025;
    $mailer->SMTPAuth = false;
    $mailer->SMTPSecure = '';
    $mailer->SMTPAutoTLS = false;
});
