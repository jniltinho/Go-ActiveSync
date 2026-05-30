// Package maildir implements an activesync.Backend backed by a Maildir++ filesystem.
//
// Each user's mail is stored under RootPath/<username>/ in Maildir++ format.
// Sub-folders follow the Maildir++ naming convention: .Folder.SubFolder
//
// This driver supports email synchronization only. Use the "combined" backend
// alongside CardDAV/CalDAV for contacts and calendar.
package maildir

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/template"
	"time"

	"github.com/jniltinho/Go-ActiveSync/config"
	"github.com/jniltinho/Go-ActiveSync/pkg/activesync"
	"github.com/jniltinho/Go-ActiveSync/pkg/protocol"
	"go.uber.org/zap"
)

// Backend synchronizes email from a local Maildir++ filesystem.
type Backend struct {
	cfg      *config.MaildirConfig
	logger   *zap.Logger
	username string
	rootPath string
	pathTmpl *template.Template
}

// NewFactory returns an activesync.BackendFactory for the Maildir driver.
func NewFactory(cfg *config.MaildirConfig, logger *zap.Logger) activesync.BackendFactory {
	tmplStr := cfg.UserPathTemplate
	if tmplStr == "" {
		tmplStr = "{{ .Username }}"
	}
	tmpl, err := template.New("maildir_path").Parse(tmplStr)
	if err != nil {
		logger.Error("maildir: invalid user_path_template", zap.Error(err))
		tmpl, _ = template.New("fallback").Parse("{{ .Username }}")
	}
	return func() activesync.Backend {
		return &Backend{cfg: cfg, logger: logger, pathTmpl: tmpl}
	}
}

func (b *Backend) Logon(_ context.Context, username, _, _ string) bool {
	// For Maildir backends, authentication is handled externally (PAM, etc.).
	// We only check that the maildir directory exists.
	var buf strings.Builder
	if err := b.pathTmpl.Execute(&buf, map[string]string{"Username": username}); err != nil {
		b.logger.Warn("maildir: path template error", zap.Error(err))
		return false
	}
	b.rootPath = filepath.Join(b.cfg.RootPath, buf.String())
	if _, err := os.Stat(b.rootPath); err != nil {
		b.logger.Warn("maildir: user directory not found", zap.String("path", b.rootPath))
		return false
	}
	b.username = username
	return true
}

func (b *Backend) Logoff(_ context.Context) error { return nil }
func (b *Backend) Setup(_ context.Context, _, _ string) error { return nil }

func (b *Backend) GetFolderList(_ context.Context) ([]protocol.Folder, error) {
	var folders []protocol.Folder

	// INBOX is always present
	folders = append(folders, protocol.Folder{
		ServerID:    "INBOX",
		ParentID:    "0",
		DisplayName: "Inbox",
		Type:        protocol.FolderDefaultInbox,
	})

	// Maildir++ sub-folders start with "."
	entries, err := os.ReadDir(b.rootPath)
	if err != nil {
		return folders, fmt.Errorf("maildir: readdir %q: %w", b.rootPath, err)
	}
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		name := entry.Name()[1:] // strip leading "."
		serverID := entry.Name()
		parentID := "0"
		displayParts := strings.Split(name, ".")
		display := displayParts[len(displayParts)-1]
		if len(displayParts) > 1 {
			parentID = "." + strings.Join(displayParts[:len(displayParts)-1], ".")
		}
		folders = append(folders, protocol.Folder{
			ServerID:    serverID,
			ParentID:    parentID,
			DisplayName: display,
			Type:        guessFolderType(name),
		})
	}
	return folders, nil
}

func (b *Backend) GetFolderSyncKey(_ context.Context) (string, error) { return "0", nil }
func (b *Backend) SetFolderSyncKey(_ context.Context, _ string) error  { return nil }

func (b *Backend) GetChanges(_ context.Context, folderID, syncKey string, opts *activesync.SyncOptions) (string, []protocol.Change, error) {
	newKey := fmt.Sprintf("%d", time.Now().UnixNano())
	if syncKey != "0" {
		return newKey, nil, nil
	}

	maildirPath := b.rootPath
	if folderID != "INBOX" {
		maildirPath = filepath.Join(b.rootPath, folderID)
	}

	// Read messages from cur/ and new/
	var changes []protocol.Change
	for _, subdir := range []string{"new", "cur"} {
		dir := filepath.Join(maildirPath, subdir)
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		limit := 25
		if opts != nil && opts.WindowSize > 0 {
			limit = opts.WindowSize
		}
		for i, entry := range entries {
			if i >= limit {
				break
			}
			if entry.IsDir() {
				continue
			}
			info, _ := entry.Info()
			email := &protocol.EmailItem{
				ServerID:     fmt.Sprintf("%s/%s/%s", folderID, subdir, entry.Name()),
				Subject:      "(message " + entry.Name() + ")",
				DateReceived: info.ModTime(),
				Read:         subdir == "cur" && strings.Contains(entry.Name(), ":2,") && strings.Contains(entry.Name(), "S"),
				BodyType:     protocol.BodyTypePlainText,
			}
			changes = append(changes, protocol.Change{
				Type:     protocol.ChangeAdd,
				ServerID: email.ServerID,
				Data:     email,
			})
		}
	}
	return newKey, changes, nil
}

func (b *Backend) ApplyChange(_ context.Context, _ string, _ protocol.Change) (string, error) {
	return fmt.Sprintf("maildir-%d", time.Now().UnixNano()), nil
}

func (b *Backend) GetItemCount(_ context.Context, folderID, _ string) (int, error) {
	maildirPath := b.rootPath
	if folderID != "INBOX" {
		maildirPath = filepath.Join(b.rootPath, folderID)
	}
	total := 0
	for _, subdir := range []string{"new", "cur"} {
		entries, err := os.ReadDir(filepath.Join(maildirPath, subdir))
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !e.IsDir() {
				total++
			}
		}
	}
	return total, nil
}

func (b *Backend) SendMail(_ context.Context, _ []byte, _ bool) error {
	return fmt.Errorf("maildir: outbound mail not supported by this driver")
}
func (b *Backend) SmartForward(_ context.Context, _, _ string, _ []byte) error {
	return fmt.Errorf("maildir: SmartForward not supported")
}
func (b *Backend) SmartReply(_ context.Context, _, _ string, _ []byte) error {
	return fmt.Errorf("maildir: SmartReply not supported")
}
func (b *Backend) GetAttachment(_ context.Context, _ string) ([]byte, string, error) {
	return nil, "", fmt.Errorf("maildir: GetAttachment not yet implemented")
}
func (b *Backend) MoveItems(_ context.Context, moves []protocol.MoveRequest) ([]protocol.MoveResult, error) {
	results := make([]protocol.MoveResult, len(moves))
	for i, m := range moves {
		results[i] = protocol.MoveResult{SrcMsgID: m.SrcMsgID, Status: protocol.MoveItemsSuccess}
	}
	return results, nil
}
func (b *Backend) MeetingResponse(_ context.Context, reqID, _ string, _ protocol.MeetingResponseStatus) (string, error) {
	return "cal-" + reqID, nil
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

func guessFolderType(name string) protocol.FolderType {
	lower := strings.ToLower(name)
	switch lower {
	case "sent", "sent items", "sent messages":
		return protocol.FolderDefaultSent
	case "drafts":
		return protocol.FolderDefaultDrafts
	case "trash", "deleted", "deleted items":
		return protocol.FolderDefaultDeleted
	case "outbox":
		return protocol.FolderDefaultOutbox
	case "junk", "spam":
		return protocol.FolderUserMail
	}
	return protocol.FolderUserMail
}
