# Embedding Go-ActiveSync in Your Project

This guide explains how to add a Microsoft Exchange ActiveSync endpoint to an
existing Go project by importing `pkg/activesync` as a library.

---

## 1. Add the dependency

```bash
go get github.com/jniltinho/Go-ActiveSync
```

---

## 2. Understand the integration model

```
Your project
    │
    ├── activesync.NewServer(opts)      ← creates the server
    │       │
    │       └── SetBackendFactory(fn)  ← you provide this
    │                   │
    │                   └── fn() activesync.Backend  ← called once per HTTP request
    │                               │
    │                               ├── Logon(user, domain, pass) bool
    │                               ├── GetFolderList(ctx) []Folder
    │                               ├── GetChanges(ctx, folder, key, opts)
    │                               └── ... (all other interface methods)
    │
    └── srv.Start(ctx)                 ← blocks until context is cancelled
```

**Key rules:**
- `BackendFactory` is called **once per HTTP request** — create a lightweight object.
- `Logon` is always the first call; `Logoff` is always the last.
- The `*sql.DB` pool, IMAP connection pools, etc. should live **outside** the
  backend struct and be injected via closure — they are shared across requests.
- Return `false` from `Logon` to reject a request with HTTP 401.

---

## 3. Minimal example

The simplest possible integration: any non-empty password is accepted.

```go
package main

import (
    "context"
    "fmt"
    "os/signal"
    "syscall"

    "github.com/jniltinho/Go-ActiveSync/pkg/activesync"
    "github.com/jniltinho/Go-ActiveSync/pkg/protocol"
)

func main() {
    srv := activesync.NewServer(activesync.Options{
        Addr: ":8080",
    })

    srv.SetBackendFactory(func() activesync.Backend {
        return &MyBackend{}
    })

    ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
    defer stop()

    srv.Start(ctx)
}
```

See [`examples/minimal/main.go`](../examples/minimal/main.go) for the full stub backend.

---

## 4. Server options

```go
srv := activesync.NewServer(activesync.Options{
    // Listen address. Default: ":8080".
    Addr: ":443",

    // TLS. Leave empty for plain HTTP (dev only).
    TLSCert: "/etc/ssl/cert.pem",
    TLSKey:  "/etc/ssl/key.pem",

    // Zap logger. If nil, a production logger is created automatically.
    Logger: myZapLogger,

    // Require Provision before Sync. Default: false.
    EnforceProvisioning: true,

    // Heartbeat interval bounds for Ping (seconds). Defaults: 60 / 540.
    MinPingInterval: 60,
    MaxPingInterval: 540,
})
```

---

## 5. Mount alongside your existing routes

`activesync.Server` exposes the underlying Echo instance via `srv.Echo()`.
Add your own routes, middleware, or static file handlers on the same instance:

```go
srv := activesync.NewServer(activesync.Options{Addr: ":8080"})
srv.SetBackendFactory(myFactory)

e := srv.Echo()  // *echo.Echo

// Your existing routes live on the same listener as ActiveSync.
e.GET("/api/v1/status", statusHandler)
e.POST("/api/v1/messages", messageHandler)
e.GET("/metrics", prometheusHandler)

// ActiveSync routes are already registered:
//   OPTIONS/POST /Microsoft-Server-ActiveSync
//   POST         /Autodiscover/Autodiscover.xml
//   GET          /healthz

srv.Start(ctx)
```

See [`examples/existing-server/main.go`](../examples/existing-server/main.go) for the full example.

---

## 6. Inject a database or shared resource

Use a closure to inject your `*sql.DB`, cache client, or any shared resource
into each backend instance without using global variables:

```go
// db is opened once and shared across all requests.
db, _ := sql.Open("postgres", os.Getenv("DATABASE_URL"))

srv.SetBackendFactory(func() activesync.Backend {
    // Each request gets a new DBBackend, but they all share the same pool.
    return &DBBackend{db: db, logger: logger}
})
```

See [`examples/with-database/main.go`](../examples/with-database/main.go) for a complete
database-backed backend with real SQL queries.

---

## 7. Implement the Backend interface

Every method you must implement, with guidance on what each one does:

```go
type Backend interface {

    // ── Authentication ────────────────────────────────────────────────────────

    // Logon is called before every command. Return false to reject with 401.
    // domain may be empty; credentials come from HTTP Basic Auth.
    Logon(ctx context.Context, username, domain, password string) bool

    // Logoff is called after the request finishes. Release per-request resources.
    Logoff(ctx context.Context) error

    // Setup is called after Logon. impersonatedUser is non-empty when an admin
    // is proxying on behalf of another user (rare).
    Setup(ctx context.Context, username, impersonatedUser string) error

    // ── Folder hierarchy (FolderSync command) ────────────────────────────────

    // GetFolderList returns all mailbox folders for the user.
    // Called on every FolderSync request.
    GetFolderList(ctx context.Context) ([]protocol.Folder, error)

    // GetFolderSyncKey returns the stored folder-hierarchy sync key.
    // Return "0" to trigger a full sync on the next FolderSync.
    GetFolderSyncKey(ctx context.Context) (string, error)

    // SetFolderSyncKey stores an updated folder hierarchy sync key.
    SetFolderSyncKey(ctx context.Context, key string) error

    // ── Item synchronization (Sync command) ──────────────────────────────────

    // GetChanges returns items changed since syncKey.
    // syncKey == "0" means full initial sync — return all items.
    // Return a new key so the next call can request only deltas.
    GetChanges(ctx context.Context, folderID, syncKey string,
        opts *SyncOptions) (newKey string, changes []protocol.Change, err error)

    // ApplyChange persists a client-originated change (add/modify/delete).
    // Return the server-assigned ID for the item.
    ApplyChange(ctx context.Context, folderID string, ch protocol.Change) (serverID string, err error)

    // ── Estimates and polling (GetItemEstimate, Ping) ─────────────────────────

    // GetItemCount returns the number of items in a folder.
    // Used by GetItemEstimate and Ping to detect new mail.
    GetItemCount(ctx context.Context, folderID, syncKey string) (int, error)

    // ── Outbound mail (SendMail, SmartForward, SmartReply) ───────────────────

    // SendMail sends a message. mime is raw RFC 2822 / MIME bytes.
    SendMail(ctx context.Context, mime []byte, saveInSentItems bool) error

    // SmartForward forwards an existing message with additional MIME content.
    SmartForward(ctx context.Context, itemID, folderID string, mime []byte) error

    // SmartReply replies to an existing message.
    SmartReply(ctx context.Context, itemID, folderID string, mime []byte) error

    // ── Attachments (GetAttachment) ──────────────────────────────────────────

    // GetAttachment fetches a binary attachment by its file reference.
    GetAttachment(ctx context.Context, fileRef string) (data []byte, contentType string, err error)

    // ── Item management ───────────────────────────────────────────────────────

    // MoveItems moves one or more items between folders.
    MoveItems(ctx context.Context, moves []protocol.MoveRequest) ([]protocol.MoveResult, error)

    // MeetingResponse accepts, declines, or tentatively accepts a meeting.
    MeetingResponse(ctx context.Context, requestID, folderID string,
        response protocol.MeetingResponseStatus) (calendarID string, err error)

    // ── Search ────────────────────────────────────────────────────────────────

    // Search performs a full-text or structured search across the mailbox.
    Search(ctx context.Context, query *SearchQuery) ([]protocol.SearchResult, total int, err error)

    // ── Device policy (Provision command) ────────────────────────────────────

    // GetDevicePolicy returns the security policy to enforce on the device.
    // Return nil to skip policy enforcement.
    GetDevicePolicy(ctx context.Context) (*protocol.Policy, error)

    // AcknowledgePolicy is called when the device accepts the policy.
    AcknowledgePolicy(ctx context.Context, policyKey string) error

    // ── Device information (Settings command) ────────────────────────────────

    // GetDeviceInfo returns stored device metadata (model, OS, IMEI, etc.).
    GetDeviceInfo(ctx context.Context, deviceID string) (*protocol.DeviceInfo, error)

    // SaveDeviceInfo persists device metadata sent by the client.
    SaveDeviceInfo(ctx context.Context, info *protocol.DeviceInfo) error
}
```

---

## 8. Implement a method at a time

You do not have to implement everything at once. Start with the required methods
and return sensible no-op responses for the rest:

```go
// Minimal viable backend — returns no items, accepts all credentials.
type NopBackend struct{}

func (b *NopBackend) Logon(_ context.Context, u, _, p string) bool { return u != "" && p != "" }
func (b *NopBackend) Logoff(_ context.Context) error               { return nil }
func (b *NopBackend) Setup(_ context.Context, _, _ string) error   { return nil }

func (b *NopBackend) GetFolderList(_ context.Context) ([]protocol.Folder, error) {
    return []protocol.Folder{
        {ServerID: "inbox", ParentID: "0", DisplayName: "Inbox", Type: protocol.FolderDefaultInbox},
    }, nil
}

func (b *NopBackend) GetFolderSyncKey(_ context.Context) (string, error) { return "0", nil }
func (b *NopBackend) SetFolderSyncKey(_ context.Context, _ string) error  { return nil }

func (b *NopBackend) GetChanges(_ context.Context, _, _ string, _ *activesync.SyncOptions) (string, []protocol.Change, error) {
    return "key-1", nil, nil
}

func (b *NopBackend) ApplyChange(_ context.Context, _ string, _ protocol.Change) (string, error) {
    return "new-id", nil
}

func (b *NopBackend) GetItemCount(_ context.Context, _ string, _ string) (int, error) { return 0, nil }
func (b *NopBackend) SendMail(_ context.Context, _ []byte, _ bool) error              { return nil }
func (b *NopBackend) SmartForward(_ context.Context, _, _ string, _ []byte) error    { return nil }
func (b *NopBackend) SmartReply(_ context.Context, _, _ string, _ []byte) error      { return nil }
func (b *NopBackend) GetAttachment(_ context.Context, _ string) ([]byte, string, error) {
    return nil, "", nil
}
func (b *NopBackend) MoveItems(_ context.Context, m []protocol.MoveRequest) ([]protocol.MoveResult, error) {
    out := make([]protocol.MoveResult, len(m))
    for i, mv := range m {
        out[i] = protocol.MoveResult{SrcMsgID: mv.SrcMsgID, Status: protocol.MoveItemsSuccess}
    }
    return out, nil
}
func (b *NopBackend) MeetingResponse(_ context.Context, id, _ string, _ protocol.MeetingResponseStatus) (string, error) {
    return id, nil
}
func (b *NopBackend) Search(_ context.Context, _ *activesync.SearchQuery) ([]protocol.SearchResult, int, error) {
    return nil, 0, nil
}
func (b *NopBackend) GetDevicePolicy(_ context.Context) (*protocol.Policy, error) {
    return protocol.DefaultPolicy(), nil
}
func (b *NopBackend) AcknowledgePolicy(_ context.Context, _ string) error               { return nil }
func (b *NopBackend) GetDeviceInfo(_ context.Context, _ string) (*protocol.DeviceInfo, error) {
    return nil, nil
}
func (b *NopBackend) SaveDeviceInfo(_ context.Context, _ *protocol.DeviceInfo) error { return nil }
```

---

## 9. Protocol types reference

| Struct | Package | Used in |
|---|---|---|
| `protocol.Folder` | `pkg/protocol` | `GetFolderList` |
| `protocol.Change` | `pkg/protocol` | `GetChanges`, `ApplyChange` |
| `protocol.EmailItem` | `pkg/protocol` | `Change.Data` for email folders |
| `protocol.ContactItem` | `pkg/protocol` | `Change.Data` for contact folders |
| `protocol.CalendarItem` | `pkg/protocol` | `Change.Data` for calendar folders |
| `protocol.TaskItem` | `pkg/protocol` | `Change.Data` for task folders |
| `protocol.MoveRequest` | `pkg/protocol` | `MoveItems` input |
| `protocol.MoveResult` | `pkg/protocol` | `MoveItems` output |
| `protocol.Policy` | `pkg/protocol` | `GetDevicePolicy` |
| `protocol.DeviceInfo` | `pkg/protocol` | `GetDeviceInfo`, `SaveDeviceInfo` |
| `activesync.SyncOptions` | `pkg/activesync` | `GetChanges` — filter, window size |
| `activesync.SearchQuery` | `pkg/activesync` | `Search` |

---

## 10. Examples

| Example | Description |
|---|---|
| [`examples/minimal/`](../examples/minimal/) | Simplest stub backend, zero dependencies |
| [`examples/existing-server/`](../examples/existing-server/) | Mount alongside your own Echo routes |
| [`examples/with-database/`](../examples/with-database/) | Full SQL-backed backend (PostgreSQL) |

---

## 11. Common patterns

### Custom device policy

```go
func (b *MyBackend) GetDevicePolicy(_ context.Context) (*protocol.Policy, error) {
    p := protocol.DefaultPolicy()  // start permissive
    p.DevicePasswordEnabled = true
    p.MinDevicePasswordLength = 6
    p.MaxDevicePasswordFailedAttempts = 5
    return p, nil
}
```

### Admin impersonation

```go
func (b *MyBackend) Setup(ctx context.Context, username, impersonated string) error {
    if impersonated != "" && impersonated != username {
        // Check that username has admin rights over impersonated
        if !b.isAdmin(ctx, username) {
            return fmt.Errorf("user %q cannot impersonate %q", username, impersonated)
        }
        b.effectiveUser = impersonated
    } else {
        b.effectiveUser = username
    }
    return nil
}
```

### Per-device sync state

```go
func (b *MyBackend) GetChanges(ctx context.Context, folderID, syncKey string, opts *activesync.SyncOptions) (string, []protocol.Change, error) {
    if syncKey == "0" {
        // Full sync: return all items
        return b.fullSync(ctx, folderID, opts)
    }
    // Delta sync: return only items newer than the timestamp encoded in syncKey
    since, _ := strconv.ParseInt(syncKey, 10, 64)
    return b.deltaSync(ctx, folderID, time.UnixMilli(since), opts)
}
```
