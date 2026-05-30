# Go-ActiveSync — Backend Connection Guide

This document explains how to configure and connect Go-ActiveSync to each
supported mail system. Each backend driver is selected by setting
`backend.type` in `config.toml`.

---

## Table of Contents

1. [Quick-start checklist](#quick-start-checklist)
2. [IMAP](#imap-email-only)
3. [Maildir](#maildir-local-filesystem)
4. [CardDAV (contacts)](#carddav-contacts)
5. [CalDAV (calendar)](#caldav-calendar--tasks)
6. [Combined (IMAP + CardDAV + CalDAV)](#combined-recommended-for-full-sync)
7. [Zimbra](#zimbra-collaboration-suite)
8. [Kopano / Zarafa](#kopano--zarafa)
9. [Open-Xchange](#open-xchange-app-suite)
10. [Implementing a custom backend](#implementing-a-custom-backend)

---

## Quick-start checklist

Before configuring any backend:

1. **Create `config.toml`** from `config/config.toml` and edit it.
2. **Test with `validate-config`:**
   ```bash
   ./bin/go-activesync-server validate-config --config ./config.toml
   ```
3. **Start the server:**
   ```bash
   ./bin/go-activesync-server serve --config ./config.toml
   ```
4. **Test with the client:**
   ```bash
   ./bin/go-activesync-client -server https://your-server options
   ./bin/go-activesync-client -server https://your-server foldersync
   ```
5. **For production: always use TLS.** Set `server.tls_cert` and `server.tls_key`.

---

## IMAP (email only)

**Driver:** `backend.type = "imap"`  
**Syncs:** Email folders and messages  
**Limitations:** No contacts or calendar. Use `combined` for full sync.

### Prerequisites

- An IMAP server reachable from Go-ActiveSync (port 993 for TLS, 143 for STARTTLS)
- Compatible servers: Dovecot, Cyrus IMAP, Exchange, Office 365, Gmail, Fastmail, Postfix+Dovecot

### Configuration

```toml
[backend]
type = "imap"

[backend.imap]
host            = "imap.example.com"
port            = 993         # 993 = implicit TLS (recommended)
tls             = true
tls_skip_verify = false       # never true in production
auth            = "plain"     # plain | login | crammd5
```

### Gmail / Google Workspace

1. Enable IMAP in Gmail settings → Forwarding and POP/IMAP.
2. Use an [App Password](https://myaccount.google.com/apppasswords) if 2FA is enabled.
3. Set `host = "imap.gmail.com"`, `port = 993`, `tls = true`.

### Office 365 / Exchange Online

1. Enable IMAP in the Exchange Admin Center or with:
   ```powershell
   Set-CASMailbox user@domain.com -ImapEnabled $true
   ```
2. Set `host = "outlook.office365.com"`, `port = 993`, `auth = "plain"`.
3. For OAuth2, set `auth = "oauth2"` and `oauth2_token_url`.

### Dovecot

No special configuration required. Standard IMAP with TLS works out of the box.

### Known limitations

- Delta sync (changes since last sync) requires IMAP CONDSTORE/QRESYNC extension.
  Currently, only initial full sync (SyncKey=0) fetches messages; subsequent syncs
  return empty unless the SyncKey is reset to "0".
- SendMail/SmartReply/SmartForward are not implemented (IMAP is receive-only).
  For outbound mail, extend the IMAP backend with an SMTP client.

---

## Maildir (local filesystem)

**Driver:** `backend.type = "maildir"`  
**Syncs:** Email folders and messages  
**Limitations:** No contacts or calendar. Authentication is not verified by this driver (use external auth like PAM).

### Prerequisites

- Maildir++ layout: `/var/mail/<username>/` with `cur/`, `new/`, `tmp/` subdirectories
- Sub-folders follow the `.FolderName` Maildir++ convention
- Postfix + Dovecot with `mail_location = maildir:~/Maildir` is the typical setup

### Configuration

```toml
[backend]
type = "maildir"

[backend.maildir]
root_path          = "/var/mail"
# Per-user path under root_path. Template variable: .Username
user_path_template = "{{ .Username }}"
```

### Examples

| Template | Result for user "alice" |
|----------|------------------------|
| `{{ .Username }}` | `/var/mail/alice/` |
| `{{ .Username }}/Maildir` | `/var/mail/alice/Maildir/` |
| `{{ slice .Username 0 1 }}/{{ .Username }}` | `/var/mail/a/alice/` (hashed layout) |

### Authentication

The Maildir driver does **not** verify passwords itself. Run Go-ActiveSync behind a
reverse proxy (nginx, Apache) with LDAP or PAM authentication, and ensure the
proxy only forwards requests with valid credentials.

---

## CardDAV (contacts)

**Driver:** `backend.type = "carddav"`  
**Syncs:** Contacts only  
**Limitations:** No email or calendar. Use `combined` for full sync.

### Prerequisites

- A CardDAV server accessible over HTTPS
- Compatible servers: **Nextcloud**, **Radicale**, **SOGo**, **Baikal**, **ownCloud**,
  **Apple iCloud** (CardDAV), **Google Contacts** (CardDAV API), **FastMail**

### Configuration

```toml
[backend]
type = "carddav"

[backend.carddav]
url             = "https://dav.example.com/carddav/"
tls_skip_verify = false
```

### Nextcloud

```toml
[backend.carddav]
url = "https://nextcloud.example.com/remote.php/dav"
```

The driver auto-discovers address books via the principal URL.

### Radicale

```toml
[backend.carddav]
url = "https://radicale.example.com"
```

### SOGo

```toml
[backend.carddav]
url = "https://sogo.example.com/SOGo/dav/"
```

---

## CalDAV (calendar / tasks)

**Driver:** `backend.type = "caldav"`  
**Syncs:** Calendar events and tasks  
**Limitations:** No email or contacts. Use `combined` for full sync.

### Prerequisites

- A CalDAV server accessible over HTTPS
- Compatible servers: **Nextcloud**, **Radicale**, **SOGo**, **Baikal**, **Apple iCloud**, **Google Calendar**, **FastMail**

### Configuration

```toml
[backend]
type = "caldav"

[backend.caldav]
url             = "https://dav.example.com/caldav/"
tls_skip_verify = false
```

### Nextcloud

```toml
[backend.caldav]
url = "https://nextcloud.example.com/remote.php/dav"
```

### Google Calendar

Google Calendar supports CalDAV at `https://www.google.com/calendar/dav/`.
You must use an App Password and enable CalDAV in the Google account settings.

---

## Combined (recommended for full sync)

**Driver:** `backend.type = "combined"`  
**Syncs:** Email (IMAP) + Contacts (CardDAV) + Calendar/Tasks (CalDAV)  
**Best for:** Nextcloud, SOGo, Radicale, Baikal, or any setup with separate IMAP+DAV servers.

The combined driver forwards the user's credentials (from Basic Auth) to all three
sub-backends on every request.

### Configuration

```toml
[backend]
type = "combined"

[backend.combined.imap]
host            = "imap.example.com"
port            = 993
tls             = true
tls_skip_verify = false
auth            = "plain"

[backend.combined.carddav]
url             = "https://dav.example.com/carddav/"
tls_skip_verify = false

[backend.combined.caldav]
url             = "https://dav.example.com/caldav/"
tls_skip_verify = false
```

### Nextcloud full-sync example

```toml
[backend]
type = "combined"

[backend.combined.imap]
host = "nextcloud.example.com"   # if using Nextcloud Mail with Dovecot
port = 993
tls  = true
auth = "plain"

[backend.combined.carddav]
url = "https://nextcloud.example.com/remote.php/dav"

[backend.combined.caldav]
url = "https://nextcloud.example.com/remote.php/dav"
```

### SOGo full-sync example

```toml
[backend]
type = "combined"

[backend.combined.imap]
host = "mail.example.com"
port = 993
tls  = true

[backend.combined.carddav]
url = "https://sogo.example.com/SOGo/dav/"

[backend.combined.caldav]
url = "https://sogo.example.com/SOGo/dav/"
```

---

## Zimbra Collaboration Suite

**Driver:** `backend.type = "zimbra"`  
**Syncs:** Email, contacts, calendar (via SOAP API)  
**Implementation status:** Connection + auth working; full sync in progress (folder list uses static defaults; message fetch via SearchRequest TODO).

### Prerequisites

- Zimbra Collaboration Suite 8.8.x or 9.x (open source or network edition)
- HTTPS access to the Zimbra server
- User account with mailbox access
- For delegated admin access: an admin account with `zimbraAdminAuthTokenLifetime` configured

### Configuration

```toml
[backend]
type = "zimbra"

[backend.zimbra]
url             = "https://zimbra.example.com"
# Optional: admin account for delegated authentication
admin_user      = "admin@zimbra.example.com"
admin_password  = "secret"
tls_skip_verify = false
```

### SOAP API reference

The Zimbra driver uses the JSON SOAP API at `https://zimbra.example.com/service/soap/`.

Key SOAP calls used:
| SOAP request | Purpose |
|---|---|
| `AuthRequest` | Authenticate user, get auth token |
| `GetFolderRequest` | List mailbox folders |
| `SearchRequest` | Search messages/contacts/appointments |
| `GetMsgRequest` | Fetch a single message |
| `SendMsgRequest` | Send email |

Full SOAP API docs: https://files.zimbra.com/docs/soap_api/

### Delegated authentication

If `admin_user` is set, the driver uses admin delegated auth:
1. Admin logs in → gets admin token
2. Uses `DelegateAuthRequest` to get a user token → used for all user operations

This allows Go-ActiveSync to proxy any user without knowing their password.

---

## Kopano / Zarafa

**Driver:** `backend.type = "kopano"` or `"zarafa"` (identical)  
**Syncs:** Email, contacts, calendar (via kopano-grapi REST API)  
**Implementation status:** grapi REST API wired for folder list and message fetch.

### Prerequisites

- Kopano Core 8.7+ with **kopano-grapi** installed and running
- kopano-grapi is the modern JSON REST API (replaces legacy MAPI-over-HTTP)
- Kopano Konnect is optional (enables OAuth2 login); Basic Auth is also supported

### Installation of kopano-grapi

```bash
# Debian/Ubuntu
apt-get install kopano-grapi kopano-kapi

# Start the service
systemctl enable --now kopano-grapi
```

grapi listens on a Unix socket by default:
```
/var/run/kopano/grapi.sock
```
or via HTTP at `https://kopano.example.com/api/gc/v1` when configured with a
reverse proxy.

### Configuration

```toml
[backend]
type = "kopano"   # or "zarafa"

[backend.kopano]
url             = "https://kopano.example.com"
grapi_url       = "https://kopano.example.com/api/gc/v1"
tls_skip_verify = false
```

### grapi REST API reference

| Endpoint | Purpose |
|---|---|
| `GET /me/mailFolders` | List mail folders |
| `GET /me/mailFolders/{id}/messages` | List messages in a folder |
| `GET /me/contacts` | List contacts |
| `GET /me/calendars` | List calendar collections |
| `GET /me/calendars/{id}/events` | List calendar events |
| `POST /me/sendMail` | Send email |

Full API docs: https://documentation.kopano.io/kopanocore_administrator_manual/

### Zarafa (legacy)

Zarafa is the former name of Kopano. Modern Zarafa deployments should upgrade to
Kopano Core. If you're running Zarafa 7.x, the MAPI PHP extension or z-push-zarafa
backend may be a more compatible alternative.

---

## Open-Xchange App Suite

**Driver:** `backend.type = "openxchange"`  
**Syncs:** Email, contacts, calendar (via OX HTTP API)  
**Implementation status:** Login + folder list + message list working.

### Prerequisites

- Open-Xchange App Suite 7.10.x or newer
- OX HTTP API must be accessible (default via `/ajax/` under the OX URL)
- Standard user account (no special admin rights needed)
- TLS strongly recommended

### Configuration

```toml
[backend]
type = "openxchange"

[backend.openxchange]
url             = "https://ox.example.com"
api_version     = "v1"
tls_skip_verify = false
```

### OX HTTP API reference

The driver uses the OX HTTP API (also called "Ajax API"):

| Endpoint | Purpose |
|---|---|
| `POST /ajax/login` | Authenticate, get session ID |
| `GET /ajax/login?action=logout` | Log out |
| `GET /ajax/folders?action=list&module=mail` | List mail folders |
| `GET /ajax/mail?action=all&folder=<id>` | List messages |
| `GET /ajax/mail?action=get&id=<id>` | Fetch message |
| `GET /ajax/contacts?action=all` | List contacts |
| `GET /ajax/calendar?action=all` | List calendar events |
| `POST /ajax/mail?action=new` | Send email |

Full API docs: https://documentation.open-xchange.com/latest/middleware/http_api/

---

## Implementing a custom backend

Create a Go package that implements `activesync.Backend` from
`github.com/jniltinho/Go-ActiveSync/pkg/activesync`, then wire it in a custom
`cmd/server/main.go`:

```go
package main

import (
    "context"
    "github.com/jniltinho/Go-ActiveSync/pkg/activesync"
    "github.com/jniltinho/Go-ActiveSync/pkg/protocol"
)

type MyBackend struct{}

func (b *MyBackend) Logon(ctx context.Context, user, domain, pass string) bool {
    // verify credentials against your system
    return verifyPassword(user, pass)
}

func (b *MyBackend) GetFolderList(ctx context.Context) ([]protocol.Folder, error) {
    return []protocol.Folder{
        {ServerID: "inbox", DisplayName: "Inbox", Type: protocol.FolderDefaultInbox},
        // ...
    }, nil
}

// ... implement all remaining interface methods ...

func main() {
    srv := activesync.NewServer(activesync.Options{Addr: ":8080"})
    srv.SetBackendFactory(func() activesync.Backend {
        return &MyBackend{}
    })
    srv.Start(context.Background())
}
```

### Interface method summary

| Method | Called by | Notes |
|---|---|---|
| `Logon` | Every request | Return false to reject |
| `Logoff` | After every request | Release connections |
| `Setup` | After Logon | Impersonation support |
| `GetFolderList` | FolderSync | Return all folders |
| `GetFolderSyncKey` | FolderSync | Folder state key |
| `SetFolderSyncKey` | FolderSync | Save folder state |
| `GetChanges` | Sync | Return added/modified/deleted items |
| `ApplyChange` | Sync | Client-originated changes |
| `GetItemCount` | GetItemEstimate, Ping | Estimate/poll count |
| `SendMail` | SendMail | Raw MIME bytes |
| `SmartForward` | SmartForward | Forward with original |
| `SmartReply` | SmartReply | Reply to original |
| `GetAttachment` | GetAttachment | Binary attachment data |
| `MoveItems` | MoveItems | Move between folders |
| `MeetingResponse` | MeetingResponse | Accept/decline/tentative |
| `Search` | Search | Full-text search |
| `GetDevicePolicy` | Provision | Return nil for no policy |
| `AcknowledgePolicy` | Provision | Device accepted policy |
| `GetDeviceInfo` | Settings | Retrieve stored device info |
| `SaveDeviceInfo` | Settings | Store device info |

---

## TLS configuration for production

Always run Go-ActiveSync with TLS. A minimal nginx reverse proxy config:

```nginx
server {
    listen 443 ssl;
    server_name activesync.example.com;

    ssl_certificate     /etc/letsencrypt/live/activesync.example.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/activesync.example.com/privkey.pem;

    location / {
        proxy_pass http://127.0.0.1:8080;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_read_timeout 600s;  # required for Ping long-polls
    }
}
```

Or pass TLS directly to Go-ActiveSync:

```toml
[server]
addr     = ":443"
tls_cert = "/etc/letsencrypt/live/activesync.example.com/fullchain.pem"
tls_key  = "/etc/letsencrypt/live/activesync.example.com/privkey.pem"
```
