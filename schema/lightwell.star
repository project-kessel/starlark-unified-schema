load("extensions/rbac.star", "add_unified_permission")

reporter("lightwell")

add_unified_permission("lightwell", "packages_rebuilds", "read")
add_unified_permission("lightwell", "packages_backports", "read")
add_unified_permission("lightwell", "packages_novel", "read")
add_unified_permission("lightwell", "submission", "read")
add_unified_permission("lightwell", "submission", "upload")
