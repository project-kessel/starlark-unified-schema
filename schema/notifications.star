load("extensions/rbac.star", "add_v1_based_permission")

reporter("notifications")

# App: Integrations - Resource: Endpoints
add_v1_based_permission("integrations", "endpoints", "write", "integrations_endpoints_edit")
add_v1_based_permission("integrations", "endpoints", "read", "integrations_endpoints_view")

# App: Notifications - Resource: Events
add_v1_based_permission("notifications", "events", "read", "notifications_events_view")

# App: Notifications - Resource: Notifications
add_v1_based_permission("notifications", "notifications", "write", "notifications_notifications_edit")
add_v1_based_permission("notifications", "notifications", "read", "notifications_notifications_view")
