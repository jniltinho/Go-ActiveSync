# Go-ActiveSync — Implementation Specification

## Overview

Go-ActiveSync is a production-ready implementation of the Microsoft Exchange ActiveSync (EAS) protocol, version 14.1, written in Go using the Echo v5 HTTP framework. It is designed as both a standalone server binary and an embeddable library (`pkg/activesync`) that other Go projects can import to add ActiveSync support.

The design is inspired by [Z-Push](https://github.com/Z-Push/Z-Push) (PHP), adapted to Go idioms: interfaces instead of abstract classes, channels for streaming, and a pluggable backend pattern.

---

## Protocol Summary

Microsoft ActiveSync is an XML-over-HTTP synchronization protocol. Clients (mobile devices, Outlook) communicate with a server via:

- **Transport**: HTTPS (HTTP/1.1), POST requests to `/Microsoft-Server-ActiveSync`
- **Encoding**: WBXML (WAP Binary XML) — a compact binary encoding of XML
- **Authentication**: HTTP Basic Auth over TLS
- **Versioning**: Negotiated via `MS-ASProtocolVersion` header; this implementation targets **14.1**

### Request Flow

```
Client                                Server
  |-- OPTIONS /Microsoft-Server-ActiveSync -->  (capability discovery)
  |<-- 200 OK + MS-ASProtocolVersions header --

  |-- POST ?Cmd=Provision&... + Basic Auth -->
  |<-- WBXML Provision response --

  |-- POST ?Cmd=FolderSync&... -->
  |<-- WBXML FolderSync response --

  |-- POST ?Cmd=Sync&... -->
  |<-- WBXML Sync response (items) --

  |-- POST ?Cmd=Ping&... -->  (long-poll, up to 30 min)
  |<-- WBXML Ping response when changes arrive --
```

### URL Parameters

All POST requests carry query parameters:

| Parameter | Description |
|-----------|-------------|
| `Cmd`     | Command name (FolderSync, Sync, Ping, …) |
| `User`    | Username (GET-user, may differ from auth user) |
| `DeviceId`| Unique device identifier (hex string) |
| `DeviceType` | Device type (iPhone, Android, WindowsMail, …) |

---

## Supported Commands

| # | Command | Description |
|---|---------|-------------|
| 1 | `OPTIONS` | Capability negotiation (HTTP OPTIONS verb) |
| 2 | `FolderSync` | Sync folder hierarchy (inbox, calendar, contacts, tasks) |
| 3 | `Sync` | Synchronize items within a folder |
| 4 | `GetItemEstimate` | Estimate number of items to sync |
| 5 | `Ping` | Long-poll for server-side changes |
| 6 | `Provision` | Exchange device security policy |
| 7 | `SendMail` | Send an email message |
| 8 | `SmartForward` | Forward email with original body |
| 9 | `SmartReply` | Reply to email with original body |
| 10 | `MoveItems` | Move items between folders |
| 11 | `GetAttachment` | Download email attachment (legacy, pre-14.0) |
| 12 | `ItemOperations` | Fetch items, attachments, partial sync |
| 13 | `MeetingResponse` | Accept/Decline/Tentative meeting invites |
| 14 | `Search` | Search mailbox/GAL/document libraries |
| 15 | `Settings` | Device settings (OOF, device info, rights management) |
| 16 | `ResolveRecipients` | Resolve email addresses / free-busy |
| 17 | `ValidateCert` | Validate S/MIME certificate |
| 18 | `Find` | Find items (EAS 16.1) |
| 19 | `Autodiscover` | Exchange Autodiscover (separate endpoint) |

---

## WBXML Encoding

ActiveSync uses a subset of [WBXML 1.3](https://www.w3.org/1999/06/NOTE-wbxml-19990624/). Key characteristics:

- Version byte: `0x03`
- Public identifier: `0x01` (unknown/literal)
- Charset: `0x6A` (UTF-8)
- No string table
- Code pages: 0–24, each mapping tag tokens (0x05–0x3F) to XML element names
- `SWITCH_PAGE (0x00)` changes the active code page
- `OPAQUE (0xC3)` wraps binary content (attachments, timezone blobs)
- Tags with content have bit 6 set (`token | 0x40`)
- Multi-byte unsigned integers (MB-uint) for lengths

### Code Pages

| Page | Namespace |
|------|-----------|
| 0    | AirSync |
| 1    | Contacts (POOMCONTACTS) |
| 2    | Email (POOMMAIL) |
| 3    | AirNotify (deprecated) |
| 4    | Calendar (POOMCAL) |
| 5    | Move |
| 6    | GetItemEstimate |
| 7    | FolderHierarchy |
| 8    | MeetingResponse |
| 9    | Tasks (POOMTASKS) |
| 10   | ResolveRecipients |
| 11   | ValidateCert |
| 12   | Contacts2 |
| 13   | Ping |
| 14   | Provision |
| 15   | Search |
| 16   | GAL |
| 17   | AirSyncBase |
| 18   | Settings |
| 19   | DocumentLibrary |
| 20   | ItemOperations |
| 21   | ComposeMail |
| 22   | Email2 (POOMMAIL2) |
| 23   | Notes |
| 24   | RightsManagement |
| 25   | Find |

---

## Architecture

```
┌─────────────────────────────────────────────────────────────┐
│                    go-activesync                            │
│                                                             │
│  cmd/server/          cmd/client/                          │
│    main.go              main.go                            │
│       │                    │                               │
│       ▼                    ▼                               │
│  pkg/activesync       pkg/activesync                       │
│  ┌──────────────────────────────────────┐                  │
│  │  Server (Echo v5 wrapper)            │                  │
│  │  ├── Routes: /Microsoft-Server-AS    │                  │
│  │  │            /Autodiscover          │                  │
│  │  ├── Middleware: BasicAuth, Logger   │                  │
│  │  └── Backend interface               │                  │
│  └──────────────────────────────────────┘                  │
│          │                                                  │
│          ▼                                                  │
│  internal/handlers/    (one file per command)              │
│     foldersync.go  sync.go  ping.go  provision.go ...      │
│          │                                                  │
│          ▼                                                  │
│  pkg/wbxml/            pkg/protocol/                       │
│     encoder.go          commands.go                        │
│     decoder.go          status.go                          │
│     defs.go             types.go                           │
│                                                             │
│  Backend (interface — user-implemented)                     │
│  ┌────────────────────────────────────┐                    │
│  │  Logon(user, domain, pass) bool    │                    │
│  │  Logoff() error                    │                    │
│  │  Setup(user, flags) error          │                    │
│  │  GetFolderList() ([]Folder, error) │                    │
│  │  GetItemList(folder, state) ...    │                    │
│  │  ChangeItem(folder, item) error    │                    │
│  │  DeleteItem(folder, id) error      │                    │
│  │  SendMail(msg) error               │                    │
│  │  ... (see pkg/activesync/backend)  │                    │
│  └────────────────────────────────────┘                    │
└─────────────────────────────────────────────────────────────┘
```

---

## Package Descriptions

### `pkg/wbxml`

Pure Go WBXML codec. No CGO, no external dependencies.

- `defs.go` — All 26 code page tables, WBXML token constants
- `decoder.go` — Streaming WBXML → `[]Token` decoder
- `encoder.go` — Streaming `Token` → WBXML bytes encoder
- Token types: `StartTag`, `EndTag`, `Content`, `OpaqueData`

### `pkg/protocol`

ActiveSync protocol constants and shared data types.

- `commands.go` — Command name → code mapping, command flags
- `status.go` — Status codes for each command (Sync, FolderSync, Provision, …)
- `types.go` — Go structs: Folder, SyncItem, Contact, Email, CalendarItem, Task, Policy, DeviceInfo

### `pkg/activesync`

The public embeddable library. Import this in your project.

- `backend.go` — `Backend` interface definition
- `server.go` — `Server` struct: wraps Echo, registers routes, wires backend
- `device.go` — `DeviceState` struct for per-device sync key tracking
- `options.go` — `Options` struct for server configuration

### `internal/handlers`

Echo handler functions, one per command. Each handler:
1. Parses WBXML request body using `pkg/wbxml.Decoder`
2. Calls the `Backend` interface method
3. Encodes response using `pkg/wbxml.Encoder`

### `cmd/server`

Standalone server binary. Boots a demo in-memory backend with sample data. Accepts flags: `--addr`, `--tls-cert`, `--tls-key`, `--log-level`.

### `cmd/client`

Test client CLI. Sends real WBXML requests and pretty-prints responses. Subcommands: `options`, `provision`, `foldersync`, `sync`, `ping`, `sendmail`.

---

## Security Considerations

- All endpoints require HTTP Basic Authentication (TLS mandatory in production)
- Device policy enforcement via Provision command
- Wipe commands supported (RemoteWipe)
- No SQL or shell injection vectors (no database queries, all data goes through Backend interface)
- WBXML parser has max-loop guards to prevent malformed-input DoS

---

## Protocol Version Negotiation

Server advertises: `MS-ASProtocolVersions: 2.0,2.1,2.5,12.0,12.1,14.0,14.1`

Clients send: `MS-ASProtocolVersion: 14.1` (or lower)

This implementation fully supports version **14.1**. Partial support for 16.0/16.1 is possible through the Backend interface.

---

## Folder Types

| Code | Type |
|------|------|
| 1 | Generic |
| 2 | Default Inbox |
| 3 | Default Drafts |
| 4 | Default Deleted Items |
| 5 | Default Sent |
| 6 | Default Outbox |
| 7 | Default Tasks |
| 8 | Default Calendar |
| 9 | Default Contacts |
| 10 | Default Notes |
| 11 | Default Journal |
| 12 | User-created Mail |
| 13 | User-created Calendar |
| 14 | User-created Contacts |
| 15 | User-created Tasks |
| 16 | User-created Journal |
| 17 | User-created Notes |
| 18 | Unknown |
| 19 | Recipient information cache |

---

## Sync Filter Types

| Value | Description |
|-------|-------------|
| 0 | All items (no filter) |
| 1 | 1 day |
| 2 | 3 days |
| 3 | 1 week |
| 4 | 2 weeks |
| 5 | 1 month |
| 6 | 3 months |
| 7 | 6 months |

---

## State Management

Each device+folder pair has a `SyncKey`. The initial key is always `0`. After each successful sync, the server returns a new key. The `DeviceState` struct persists:

- `SyncKeys`: map[folderID]→syncKey
- `FolderSyncKey`: current folder hierarchy sync key
- `PolicyKey`: current provisioning policy key
- `DeviceType`, `DeviceID`, `UserAgent`

In the reference implementation (`cmd/server`), state is stored in memory. Production deployments should implement persistent storage via the `StateMachine` interface (see `pkg/activesync/statemachine.go`).

---

## Extending / Embedding

```go
import "github.com/jniltinho/Go-ActiveSync/pkg/activesync"

// Implement the Backend interface
type MyBackend struct{ ... }
func (b *MyBackend) Logon(user, domain, pass string) bool { ... }
// ... implement all methods

// Start the server
srv := activesync.NewServer(activesync.Options{
    Addr:    ":443",
    TLSCert: "/etc/ssl/cert.pem",
    TLSKey:  "/etc/ssl/key.pem",
})
srv.SetBackend(&MyBackend{})
srv.Start()
```

---

## References

- [MS-ASHTTP] Exchange ActiveSync: HTTP Protocol
- [MS-ASWBXML] Exchange ActiveSync: WAP Binary XML (WBXML) Algorithm
- [MS-ASCMD] Exchange ActiveSync: Command Reference Protocol
- [MS-ASDTYPE] Exchange ActiveSync: Data Types
- Z-Push source: `Z-Push/src/lib/`
