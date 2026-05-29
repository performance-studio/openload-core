import reflex as rx

config = rx.Config(
    app_name="openload",
    frontend_port=8180,
    backend_port=8180,
    backend_host="0.0.0.0",
    api_url="http://localhost:8180",
    plugins=[
        rx.plugins.SitemapPlugin(),
        rx.plugins.TailwindV4Plugin(),
    ],
    telemetry_enabled=False,
    show_built_with_reflex=False,
)
