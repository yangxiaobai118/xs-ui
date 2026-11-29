# Cloud deployment (unattended install)

Tooling to ship the xs-ui panel via unattended install, with **per-instance
credentials generated on first boot** (never `admin/admin`, never a shared
session secret). Works on amd64 and arm64.

| Path | What it is | Use when |
| --- | --- | --- |
| [`cloud-init/`](cloud-init/) | Generic cloud-init user-data (unattended `install.sh`) | Any cloud, no image build |
| [`marketplace/hetzner/`](marketplace/hetzner/) | Hetzner Cloud notes | Hetzner deployments |
| [`test/`](test/) | Container smoke test | Verifying the install path |

## How it works

`install.sh` runs unattended when `XSUI_NONINTERACTIVE=1` or stdin is not a TTY.
Each instance installs and configures itself with random credentials. See
[`cloud-init/README.md`](cloud-init/README.md).

## Unattended install knobs

`install.sh` reads these env vars in non-interactive mode (all optional; unset ⇒
secure random / default):

`XSUI_USERNAME`, `XSUI_PASSWORD`, `XSUI_PANEL_PORT`, `XSUI_WEB_BASE_PATH`,
`XSUI_SSL_MODE` (`none`|`ip`|`domain`, default `none`), `XSUI_DOMAIN`,
`XSUI_ACME_EMAIL`, `XSUI_ACME_HTTP_PORT` (ACME HTTP-01 listener port, default `80`),
`XSUI_SSL_IPV6` (optional IPv6 address to add to an `ip`-mode cert),
`XSUI_SERVER_IP` (fallback IP for the displayed access URL when auto-detection fails),
`XSUI_DB_TYPE` (`sqlite`|`postgres`), `XSUI_DB_DSN`.

The resulting credentials are written to `/etc/xs-ui/install-result.env` (mode 600).
