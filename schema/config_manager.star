load("extensions/rbac.star", "add_v1_based_permission")

reporter("config_manager")

add_v1_based_permission("config_manager", "activation_keys", "read", "config_manager_activation_keys_view")
add_v1_based_permission("config_manager", "activation_keys", "write", "config_manager_activation_keys_edit")
