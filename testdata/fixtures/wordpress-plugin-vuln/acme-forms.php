<?php
/**
 * Plugin Name: Acme Forms
 * Description: Deliberately insecure fixture.
 */

add_action('wp_ajax_nopriv_acme_lookup', 'acme_lookup');

function acme_lookup() {
    global $wpdb;
    $email = $_POST['email'];
    $rows = $wpdb->get_results("SELECT * FROM {$wpdb->prefix}acme_entries WHERE email = '$email'");
    wp_send_json($rows);
}
