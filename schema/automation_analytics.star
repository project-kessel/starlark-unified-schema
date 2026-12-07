load("extensions/rbac.star", "add_v1_based_permission", "add_unified_permission")

reporter("automation_analytics")

add_v1_based_permission("automation_analytics", "analytics", "read", "automation_analytics_view")
add_v1_based_permission("automation_analytics", "analytics", "write", "automation_analytics_edit")
add_unified_permission("automation_analytics", "analytics", "admin")
