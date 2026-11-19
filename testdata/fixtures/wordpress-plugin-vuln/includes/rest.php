<?php

add_action('rest_api_init', function () {
    register_rest_route('acme/v1', '/entries', [
        'methods' => 'DELETE',
        'callback' => 'acme_delete_entries',
        'permission_callback' => '__return_true',
    ]);
});

function acme_delete_entries() {
    $remote = wp_remote_get('https://api.example.com/purge', ['sslverify' => false]);
    return rest_ensure_response(['ok' => true]);
}
