// Package demo provides a minimal in-memory Backend implementation for testing
// and demonstration purposes. It is not suitable for production use.
package demo

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/jniltinho/Go-ActiveSync/pkg/activesync"
	"github.com/jniltinho/Go-ActiveSync/pkg/protocol"
)

// Backend is an in-memory ActiveSync backend with sample data.
// All users with any non-empty password are accepted.
type Backend struct {
	mu       sync.RWMutex
	username string

	folders []protocol.Folder
	emails  []*protocol.EmailItem
}

// New returns a new demo Backend with sample data pre-loaded.
func New() *Backend {
	b := &Backend{}
	b.loadSampleData()
	return b
}

func (b *Backend) loadSampleData() {
	b.folders = []protocol.Folder{
		{ServerID: "inbox", ParentID: "0", DisplayName: "Inbox", Type: protocol.FolderDefaultInbox},
		{ServerID: "sent", ParentID: "0", DisplayName: "Sent Items", Type: protocol.FolderDefaultSent},
		{ServerID: "drafts", ParentID: "0", DisplayName: "Drafts", Type: protocol.FolderDefaultDrafts},
		{ServerID: "deleted", ParentID: "0", DisplayName: "Deleted Items", Type: protocol.FolderDefaultDeleted},
		{ServerID: "calendar", ParentID: "0", DisplayName: "Calendar", Type: protocol.FolderDefaultCalendar},
		{ServerID: "contacts", ParentID: "0", DisplayName: "Contacts", Type: protocol.FolderDefaultContacts},
		{ServerID: "tasks", ParentID: "0", DisplayName: "Tasks", Type: protocol.FolderDefaultTasks},
	}
	b.emails = []*protocol.EmailItem{
		{
			ServerID:     "msg-001",
			Subject:      "Welcome to Go-ActiveSync",
			From:         "noreply@go-activesync.example",
			To:           "user@example.com",
			DateReceived: time.Now().Add(-24 * time.Hour),
			Read:         false,
			Importance:   1,
			Body:         "This is a demo email from the Go-ActiveSync server.",
			BodyType:     protocol.BodyTypePlainText,
		},
		{
			ServerID:     "msg-002",
			Subject:      "Test Message",
			From:         "sender@example.com",
			To:           "user@example.com",
			DateReceived: time.Now().Add(-1 * time.Hour),
			Read:         true,
			Importance:   0,
			Body:         "Hello! This is another test message.",
			BodyType:     protocol.BodyTypePlainText,
		},
	}
}

// Logon accepts any username with a non-empty password.
func (b *Backend) Logon(_ context.Context, username, _, password string) bool {
	if username == "" || password == "" {
		return false
	}
	b.username = username
	return true
}

// Logoff is a no-op for the in-memory backend.
func (b *Backend) Logoff(_ context.Context) error { return nil }

// Setup is a no-op for the in-memory backend.
func (b *Backend) Setup(_ context.Context, _, _ string) error { return nil }

// GetFolderList returns the static folder list.
func (b *Backend) GetFolderList(_ context.Context) ([]protocol.Folder, error) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	out := make([]protocol.Folder, len(b.folders))
	copy(out, b.folders)
	return out, nil
}

// GetFolderSyncKey returns "0" (triggers full sync).
func (b *Backend) GetFolderSyncKey(_ context.Context) (string, error) { return "0", nil }

// SetFolderSyncKey is a no-op.
func (b *Backend) SetFolderSyncKey(_ context.Context, _ string) error { return nil }

// GetChanges returns items for the inbox or empty for other folders.
func (b *Backend) GetChanges(_ context.Context, folderID, syncKey string, opts *activesync.SyncOptions) (string, []protocol.Change, error) {
	b.mu.RLock()
	defer b.mu.RUnlock()

	newKey := fmt.Sprintf("key-%d", time.Now().UnixNano())

	// Only return items on initial sync (syncKey == "0") and only for inbox
	if syncKey != "0" || !strings.EqualFold(folderID, "inbox") {
		return newKey, nil, nil
	}

	var changes []protocol.Change
	for _, email := range b.emails {
		changes = append(changes, protocol.Change{
			Type:     protocol.ChangeAdd,
			ServerID: email.ServerID,
			Data:     email,
		})
	}
	return newKey, changes, nil
}

// ApplyChange accepts and ignores client-originated changes.
func (b *Backend) ApplyChange(_ context.Context, _ string, change protocol.Change) (string, error) {
	return fmt.Sprintf("server-%d", time.Now().UnixNano()), nil
}

// GetItemCount returns the item count for a folder.
func (b *Backend) GetItemCount(_ context.Context, folderID, _ string) (int, error) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	if strings.EqualFold(folderID, "inbox") {
		return len(b.emails), nil
	}
	return 0, nil
}

// SendMail logs the MIME data and returns nil.
func (b *Backend) SendMail(_ context.Context, mime []byte, _ bool) error {
	fmt.Printf("[demo] SendMail: %d bytes\n", len(mime))
	return nil
}

// SmartForward is a no-op.
func (b *Backend) SmartForward(_ context.Context, _, _ string, _ []byte) error { return nil }

// SmartReply is a no-op.
func (b *Backend) SmartReply(_ context.Context, _, _ string, _ []byte) error { return nil }

// GetAttachment returns a stub attachment.
func (b *Backend) GetAttachment(_ context.Context, _ string) ([]byte, string, error) {
	return []byte("stub attachment"), "application/octet-stream", nil
}

// MoveItems performs a no-op move and returns success.
func (b *Backend) MoveItems(_ context.Context, moves []protocol.MoveRequest) ([]protocol.MoveResult, error) {
	results := make([]protocol.MoveResult, len(moves))
	for i, m := range moves {
		results[i] = protocol.MoveResult{
			SrcMsgID: m.SrcMsgID,
			DstMsgID: fmt.Sprintf("moved-%d", i),
			Status:   protocol.MoveItemsSuccess,
		}
	}
	return results, nil
}

// MeetingResponse accepts all meetings.
func (b *Backend) MeetingResponse(_ context.Context, requestID, _ string, _ protocol.MeetingResponseStatus) (string, error) {
	return fmt.Sprintf("cal-%s", requestID), nil
}

// Search returns an empty result set.
func (b *Backend) Search(_ context.Context, _ *activesync.SearchQuery) ([]protocol.SearchResult, int, error) {
	return nil, 0, nil
}

// GetDevicePolicy returns the default permissive policy.
func (b *Backend) GetDevicePolicy(_ context.Context) (*protocol.Policy, error) {
	return protocol.DefaultPolicy(), nil
}

// AcknowledgePolicy is a no-op.
func (b *Backend) AcknowledgePolicy(_ context.Context, _ string) error { return nil }

// GetDeviceInfo returns nil (no stored info).
func (b *Backend) GetDeviceInfo(_ context.Context, _ string) (*protocol.DeviceInfo, error) {
	return nil, nil
}

// SaveDeviceInfo logs the device info.
func (b *Backend) SaveDeviceInfo(_ context.Context, info *protocol.DeviceInfo) error {
	fmt.Printf("[demo] SaveDeviceInfo: device=%s type=%s model=%s\n", info.DeviceID, info.DeviceType, info.Model)
	return nil
}
