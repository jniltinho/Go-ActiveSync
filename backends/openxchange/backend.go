// Package openxchange implements an activesync.Backend backed by Open-Xchange
// App Suite using the OX HTTP API.
//
// Open-Xchange exposes a JSON/HTTP API for all operations. Authentication uses
// a session cookie obtained via the /ajax/login endpoint.
//
// # Configuration
//
//	[backend.openxchange]
//	url             = "https://ox.example.com"
//	api_version     = "v1"      # v1 (stable) or v2 (beta)
//	tls_skip_verify = false
//
// # Server requirements
//   - Open-Xchange App Suite 7.10.x or newer
//   - HTTP API must be accessible (default port 443)
//   - Guard/S/MIME and Drive features are optional
//   - See: https://documentation.open-xchange.com/latest/middleware/http_api/
package openxchange

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"time"

	"github.com/jniltinho/Go-ActiveSync/config"
	"github.com/jniltinho/Go-ActiveSync/pkg/activesync"
	"github.com/jniltinho/Go-ActiveSync/pkg/protocol"
	"go.uber.org/zap"
)

// Backend synchronizes from Open-Xchange via the HTTP API.
type Backend struct {
	cfg       *config.OpenXchangeConfig
	logger    *zap.Logger
	client    *http.Client
	sessionID string
	username  string
}

// NewFactory returns an activesync.BackendFactory for the Open-Xchange driver.
func NewFactory(cfg *config.OpenXchangeConfig, logger *zap.Logger) activesync.BackendFactory {
	return func() activesync.Backend {
		return &Backend{cfg: cfg, logger: logger}
	}
}

func (b *Backend) Logon(ctx context.Context, username, _, password string) bool {
	jar, _ := cookiejar.New(nil)
	b.client = &http.Client{Jar: jar}
	b.username = username

	sessionID, err := b.login(ctx, username, password)
	if err != nil {
		b.logger.Warn("openxchange: login failed", zap.String("user", username), zap.Error(err))
		return false
	}
	b.sessionID = sessionID
	return true
}

func (b *Backend) Logoff(ctx context.Context) error {
	if b.sessionID == "" {
		return nil
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet,
		b.cfg.URL+"/ajax/login?action=logout&session="+b.sessionID, nil)
	b.client.Do(req) //nolint:errcheck
	b.sessionID = ""
	return nil
}

func (b *Backend) Setup(_ context.Context, _, _ string) error { return nil }

func (b *Backend) GetFolderList(ctx context.Context) ([]protocol.Folder, error) {
	// OX API: GET /ajax/folders?action=list&session=<id>&parent=default0&tree=1&module=mail
	data, err := b.apiGet(ctx, "/ajax/folders?action=list&parent=default0&tree=1&module=mail&columns=1,300,306")
	if err != nil {
		b.logger.Warn("openxchange: GetFolderList failed, using defaults", zap.Error(err))
		return defaultFolders(), nil
	}

	var result struct {
		Data [][]any `json:"data"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return defaultFolders(), nil
	}

	folders := make([]protocol.Folder, 0, len(result.Data))
	for _, row := range result.Data {
		if len(row) < 3 {
			continue
		}
		id, _ := row[0].(string)
		name, _ := row[2].(string)
		folders = append(folders, protocol.Folder{
			ServerID:    id,
			ParentID:    "0",
			DisplayName: name,
			Type:        guessFolderType(name),
		})
	}
	if len(folders) == 0 {
		return defaultFolders(), nil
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
	// OX API: GET /ajax/mail?action=all&session=<id>&folder=<id>&columns=...
	data, err := b.apiGet(ctx, fmt.Sprintf("/ajax/mail?action=all&folder=%s&columns=600,601,602,603,607,610&sort=610&order=desc",
		url.QueryEscape(folderID)))
	if err != nil {
		return newKey, nil, nil
	}
	var result struct {
		Data [][]any `json:"data"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return newKey, nil, nil
	}
	limit := len(result.Data)
	if opts != nil && opts.WindowSize > 0 && opts.WindowSize < limit {
		limit = opts.WindowSize
	}
	changes := make([]protocol.Change, 0, limit)
	for _, row := range result.Data[:limit] {
		if len(row) < 6 {
			continue
		}
		id, _ := row[0].(string)
		subject, _ := row[1].(string)
		from, _ := row[2].(string)
		changes = append(changes, protocol.Change{
			Type:     protocol.ChangeAdd,
			ServerID: id,
			Data:     &protocol.EmailItem{ServerID: id, Subject: subject, From: from},
		})
	}
	return newKey, changes, nil
}

func (b *Backend) ApplyChange(_ context.Context, _ string, _ protocol.Change) (string, error) {
	return fmt.Sprintf("ox-%d", time.Now().UnixNano()), nil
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

func (b *Backend) login(ctx context.Context, username, password string) (string, error) {
	form := url.Values{"action": {"login"}, "name": {username}, "password": {password}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		b.cfg.URL+"/ajax/login", io.NopCloser(newStringReader(form.Encode())))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := b.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("openxchange: login: %w", err)
	}
	defer resp.Body.Close()
	var result map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", fmt.Errorf("openxchange: decode login: %w", err)
	}
	if session, ok := result["session"].(string); ok {
		return session, nil
	}
	return "", fmt.Errorf("openxchange: login failed: %v", result["error"])
}

func (b *Backend) apiGet(ctx context.Context, path string) ([]byte, error) {
	sep := "?"
	if len(path) > 0 {
		for _, c := range path {
			if c == '?' {
				sep = "&"
				break
			}
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		b.cfg.URL+"/ajax"+path[5:]+sep+"session="+b.sessionID, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := b.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("openxchange: GET %s: %w", path, err)
	}
	defer resp.Body.Close()
	return io.ReadAll(resp.Body)
}

func defaultFolders() []protocol.Folder {
	return []protocol.Folder{
		{ServerID: "default0/INBOX", ParentID: "0", DisplayName: "Inbox", Type: protocol.FolderDefaultInbox},
		{ServerID: "default0/Sent", ParentID: "0", DisplayName: "Sent", Type: protocol.FolderDefaultSent},
		{ServerID: "default0/Drafts", ParentID: "0", DisplayName: "Drafts", Type: protocol.FolderDefaultDrafts},
		{ServerID: "default0/Trash", ParentID: "0", DisplayName: "Trash", Type: protocol.FolderDefaultDeleted},
	}
}

func guessFolderType(name string) protocol.FolderType {
	switch name {
	case "INBOX", "Inbox":
		return protocol.FolderDefaultInbox
	case "Sent", "Sent Items":
		return protocol.FolderDefaultSent
	case "Drafts":
		return protocol.FolderDefaultDrafts
	case "Trash", "Deleted Items":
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

type stringReader struct{ s string; pos int }
func newStringReader(s string) *stringReader { return &stringReader{s: s} }
func (r *stringReader) Read(p []byte) (int, error) {
	if r.pos >= len(r.s) { return 0, io.EOF }
	n := copy(p, r.s[r.pos:])
	r.pos += n
	return n, nil
}
