<?php
// Deliberately create separate principals for WordPress capability testing.
$roles = array('editor', 'author', 'contributor', 'subscriber');
foreach ($roles as $role) {
    $login = 'lab_' . $role;
    if (username_exists($login)) {
        continue;
    }
    $result = wp_insert_user(array(
        'user_login' => $login,
        'user_pass' => getenv('LAB_' . strtoupper($role) . '_PASSWORD'),
        'user_email' => $login . '@artex.test',
        'display_name' => 'Lab ' . ucfirst($role),
        'role' => $role,
    ));
    if (is_wp_error($result)) {
        WP_CLI::error($result->get_error_message());
    }
}

$author = get_user_by('login', 'lab_author');
foreach (array('publish' => 'Public fixture', 'private' => 'Private fixture', 'draft' => 'Draft fixture') as $status => $title) {
    $slug = 'artex-lab-' . $status;
    if (get_page_by_path($slug, OBJECT, 'post')) {
        continue;
    }
    $result = wp_insert_post(array(
        'post_title' => $title,
        'post_name' => $slug,
        'post_content' => 'Local ARTEX test fixture. Owner: lab_author. Status: ' . $status,
        'post_status' => $status,
        'post_author' => $author->ID,
    ), true);
    if (is_wp_error($result)) {
        WP_CLI::error($result->get_error_message());
    }
}
WP_CLI::success('Role accounts and content fixtures are ready.');
