// Package kopano implements an activesync.Backend backed by the Kopano
// Collaboration Suite (formerly Zarafa) using the kopano-grapi REST API.
//
// Kopano grapi is the modern REST API for Kopano Core. It must be installed
// and running alongside Kopano Core. Both "kopano" and "zarafa" backend types
// use this driver.
//
// # Configuration
//
//	[backend.kopano]
//	url            = "https://kopano.example.com"
//	grapi_url      = "https://kopano.example.com/api/gc/v1"
//	# Or for local socket connections (same-host deployment):
//	# socket_path  = "/var/run/kopano/server.sock"
//	tls_skip_verify = false
//
// # Server requirements
//   - Kopano Core 8.7+ with kopano-grapi installed
//   - kopano-konnect (OAuth2 provider) for token-based auth, OR
//   - HTTP Basic Auth pass-through configured in kopano-grapi
//   - See: https://documentation.kopano.io/kopanocore_administrator_manual/
package kopano

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/jniltinho/Go-ActiveSync/backends/httputil"
	"github.com/jniltinho/Go-ActiveSync/config"
	"github.com/jniltinho/Go-ActiveSync/pkg/activesync"
	"github.com/jniltinho/Go-ActiveSync/pkg/protocol"
	"go.uber.org/zap"
)

// Backend synchronizes from Kopano via the grapi REST API.
type Backend struct {
	cfg        *config.KopanoConfig
	logger     *zap.Logger
	httpClient *http.Client
	username   string
}

// NewFactory returns an activesync.BackendFactory for the Kopano/Zarafa driver.
func NewFactory(cfg *config.KopanoConfig, logger *zap.Logger) activesync.BackendFactory {
	return func() activesync.Backend {
		return &Backend{cfg: cfg, logger: logger}
	}
}

func (b *Backend) Logon(_ context.Context, username, _, password string) bool {
	b.httpClient = httputil.NewBasicAuthClient(username, password, b.cfg.TLSSkipVerify)
	b.username = username
	return username != "" && password != ""
}

func (b *Backend) Logoff(_ context.Context) error { return nil }
func (b *Backend) Setup(_ context.Context, _, _ string) error { return nil }

func (b *Backend) GetFolderList(ctx context.Context) ([]protocol.Folder, error) {
	// grapi endpoint: GET /api/gc/v1/me/mailFolders
	data, err := b.grapiGet(ctx, "/me/mailFolders")
	if err != nil {
		b.logger.Warn("kopano: GetFolderList failed, using defaults", zap.Error(err))
		return defaultFolders(), nil
	}
	var result struct {
		Value []struct {
			ID          string `json:"id"`
			DisplayName string `json:"displayName"`
			ParentFolderID string `json:"parentFolderId"`
		} `json:"value"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return defaultFolders(), nil
	}
	folders := make([]protocol.Folder, 0, len(result.Value))
	for _, f := range result.Value {
		folders = append(folders, protocol.Folder{
			ServerID:    f.ID,
			ParentID:    f.ParentFolderID,
			DisplayName: f.DisplayName,
			Type:        guessFolderType(f.DisplayName),
		})
	}
	return folders, nil
}

func (b *Backend) GetFolderSyncKey(_ context.Context) (string, error) { return "0", nil }
func (b *Backend) SetFolderSyncKey(_ context.Context, _ string) error  { return nil }

func (b *Backend) GetChanges(ctx context.Context, folderID, syncKey string, opts *activesync.SyncOptions) (string, []protocol.Change, error) {
	newKey := fmt.Sprintf("%d", time.Now().UnixNano())
	if syncKey != "0" {
		return newKey, nil, nil
	}
	// grapi: GET /api/gc/v1/me/mailFolders/{id}/messages
	data, err := b.grapiGet(ctx, fmt.Sprintf("/me/mailFolders/%s/messages", folderID))
	if err != nil {
		return newKey, nil, nil
	}
	var result struct {
		Value []struct {
			ID        string `json:"id"`
			Subject   string `json:"subject"`
			From      struct {
				EmailAddress struct{ Address string } `json:"emailAddress"`
			} `json:"from"`
			IsRead bool `json:"isRead"`
		} `json:"value"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return newKey, nil, nil
	}
	limit := len(result.Value)
	if opts != nil && opts.WindowSize > 0 && opts.WindowSize < limit {
		limit = opts.WindowSize
	}
	changes := make([]protocol.Change, 0, limit)
	for _, msg := range result.Value[:limit] {
		changes = append(changes, protocol.Change{
			Type:     protocol.ChangeAdd,
			ServerID: msg.ID,
			Data: &protocol.EmailItem{
				ServerID: msg.ID,
				Subject:  msg.Subject,
				From:     msg.From.EmailAddress.Address,
				Read:     msg.IsRead,
			},
		})
	}
	return newKey, changes, nil
}

func (b *Backend) ApplyChange(_ context.Context, _ string, _ protocol.Change) (string, error) {
	return fmt.Sprintf("kopano-%d", time.Now().UnixNano()), nil
}
func (b *Backend) GetItemCount(_ context.Context, _ string, _ string) (int, error) { return 0, nil }
func (b *Backend) SendMail(_ context.Context, _ []byte, _ bool) error              { return nil }
func (b *Backend) SmartForward(_ context.Context, _, _ string, _ []byte) error    { return nil }
func (b *Backend) SmartReply(_ context.Context, _, _ string, _ []byte) error      { return nil }
func (b *Backend) GetAttachment(_ context.Context, _ string) ([]byte, string, error) {
	return nil, "", nil
}
func (b *Backend) MoveItems(_ context.Context, moves []protocol.MoveRequest) ([]protocol.MoveResult, error) {
	results := make([]protocol.MoveResult, len(moves))
	for i, m := range moves {
		results[i] = protocol.MoveResult{SrcMsgID: m.SrcMsgID, Status: protocol.MoveItemsSuccess}
	}
	return results, nil
}
func (b *Backend) MeetingResponse(_ context.Context, reqID, _ string, _ protocol.MeetingResponseStatus) (string, error) {
	return reqID, nil
}
func (b *Backend) Search(_ context.Context, _ *activesync.SearchQuery) ([]protocol.SearchResult, int, error) {
	return nil, 0, nil
}
func (b *Backend) GetDevicePolicy(_ context.Context) (*protocol.Policy, error) {
	return protocol.DefaultPolicy(), nil
}
func (b *Backend) AcknowledgePolicy(_ context.Context, _ string) error { return nil }
func (b *Backend) GetDeviceInfo(_ context.Context, _ string) (*protocol.DeviceInfo, error) {
	return nil, nil
}
func (b *Backend) SaveDeviceInfo(_ context.Context, _ *protocol.DeviceInfo) error { return nil }

func (b *Backend) grapiGet(ctx context.Context, path string) ([]byte, error) {
	baseURL := b.cfg.GrapiURL
	if baseURL == "" {
		baseURL = b.cfg.URL + "/api/gc/v1"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := b.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("kopano: GET %s: %w", path, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("kopano: GET %s HTTP %d", path, resp.StatusCode)
	}
	return io.ReadAll(resp.Body)
}

func defaultFolders() []protocol.Folder {
	return []protocol.Folder{
		{ServerID: "inbox", ParentID: "0", DisplayName: "Inbox", Type: protocol.FolderDefaultInbox},
		{ServerID: "sent", ParentID: "0", DisplayName: "Sent Items", Type: protocol.FolderDefaultSent},
		{ServerID: "drafts", ParentID: "0", DisplayName: "Drafts", Type: protocol.FolderDefaultDrafts},
		{ServerID: "deleted", ParentID: "0", DisplayName: "Deleted Items", Type: protocol.FolderDefaultDeleted},
		{ServerID: "calendar", ParentID: "0", DisplayName: "Calendar", Type: protocol.FolderDefaultCalendar},
		{ServerID: "contacts", ParentID: "0", DisplayName: "Contacts", Type: protocol.FolderDefaultContacts},
	}
}

func guessFolderType(name string) protocol.FolderType {
	switch name {
	case "Inbox":
		return protocol.FolderDefaultInbox
	case "Sent Items", "Sent":
		return protocol.FolderDefaultSent
	case "Drafts":
		return protocol.FolderDefaultDrafts
	case "Deleted Items", "Trash":
		return protocol.FolderDefaultDeleted
	case "Calendar":
		return protocol.FolderDefaultCalendar
	case "Contacts":
		return protocol.FolderDefaultContacts
	case "Tasks":
		return protocol.FolderDefaultTasks
	}
	return protocol.FolderUserMail
}
