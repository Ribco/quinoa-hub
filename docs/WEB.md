# Quinoa Hub Web

Build and start the local dashboard:

    go build -o qhub-web ./cmd/qhub-web
    ./qhub-web

Default address: http://localhost:6060

Set QHUB_WEB_PORT to change the port.

API:
- GET /api/health
- GET /api/packages
- GET /api/installed

The dashboard is read-only. It does not expose package installation
or removal over HTTP.
