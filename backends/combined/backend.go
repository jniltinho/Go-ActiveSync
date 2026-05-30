// Package combined implements an activesync.Backend that wires three
// specialized backends together:
//
//   - IMAP  → email folders and messages
//   - CardDAV → contact folders and vCard records
//   - CalDAV  → calendar and task folders
//
// This is the recommended backend for general-purpose deployments.
// The user's credentials from Basic Auth are forwarded to all three servers.
package combined

import (
	"context"
	"fmt"

	caldavdrv "github.com/jniltinho/Go-ActiveSync/backends/caldav"
	carddavdrv "github.com/jniltinho/Go-ActiveSync/backends/carddav"
	imapdrv "github.com/jniltinho/Go-ActiveSync/backends/imap"
	"github.com/jniltinho/Go-ActiveSync/config"
	"github.com/jniltinho/Go-ActiveSync/pkg/activesync"
	"github.com/jniltinho/Go-ActiveSync/pkg/protocol"
	"go.uber.org/zap"
)

// Backend combines IMAP + CardDAV + CalDAV into a single ActiveSync backend.
type Backend struct {
	imap    activesync.Backend
	carddav activesync.Backend
	caldav  activesync.Backend
}

// NewFactory returns an activesync.BackendFactory for the combined driver.
func NewFactory(cfg *config.CombinedConfig, logger *zap.Logger) activesync.BackendFactory {
	imapFactory := imapdrv.NewFactory(&cfg.IMAP, logger)
	carddavFactory := carddavdrv.NewFactory(&cfg.CardDAV, logger)
	caldavFactory := caldavdrv.NewFactory(&cfg.CalDAV, logger)

	return func() activesync.Backend {
		return &Backend{
			imap:    imapFactory(),
			carddav: carddavFactory(),
			caldav:  caldavFactory(),
		}
	}
}

func (b *Backend) Logon(ctx context.Context, username, domain, password string) bool {
	// All three backends must accept the credentials
	if !b.imap.Logon(ctx, username, domain, password) {
		return false
	}
	// CardDAV and CalDAV failures are non-fatal — they may use different auth
	_ = b.carddav.Logon(ctx, username, domain, password)
	_ = b.caldav.Logon(ctx, username, domain, password)
	return true
}

func (b *Backend) Logoff(ctx context.Context) error {
	var errs []error
	if err := b.imap.Logoff(ctx); err != nil {
		errs = append(errs, err)
	}
	_ = b.carddav.Logoff(ctx)
	_ = b.caldav.Logoff(ctx)
	if len(errs) > 0 {
		return errs[0]
	}
	return nil
}

func (b *Backend) Setup(ctx context.Context, username, impersonated string) error {
	if err := b.imap.Setup(ctx, username, impersonated); err != nil {
		return err
	}
	_ = b.carddav.Setup(ctx, username, impersonated)
	_ = b.caldav.Setup(ctx, username, impersonated)
	return nil
}

func (b *Backend) GetFolderList(ctx context.Context) ([]protocol.Folder, error) {
	folders, err := b.imap.GetFolderList(ctx)
	if err != nil {
		return nil, err
	}
	if cf, err := b.carddav.GetFolderList(ctx); err == nil {
		folders = append(folders, cf...)
	}
	if calf, err := b.caldav.GetFolderList(ctx); err == nil {
		folders = append(folders, calf...)
	}
	return folders, nil
}

func (b *Backend) GetFolderSyncKey(ctx context.Context) (string, error) {
	return b.imap.GetFolderSyncKey(ctx)
}

func (b *Backend) SetFolderSyncKey(ctx context.Context, key string) error {
	return b.imap.SetFolderSyncKey(ctx, key)
}

// GetChanges routes to the correct sub-backend based on folder type.
func (b *Backend) GetChanges(ctx context.Context, folderID, syncKey string, opts *activesync.SyncOptions) (string, []protocol.Change, error) {
	// Detect folder type from folderID naming (CardDAV/CalDAV paths contain "/carddav/" or "/caldav/")
	// More robust: lookup folder type from GetFolderList result (left as an extension point)
	backend := b.routeFolder(ctx, folderID)
	return backend.GetChanges(ctx, folderID, syncKey, opts)
}

func (b *Backend) ApplyChange(ctx context.Context, folderID string, ch protocol.Change) (string, error) {
	return b.routeFolder(ctx, folderID).ApplyChange(ctx, folderID, ch)
}

func (b *Backend) GetItemCount(ctx context.Context, folderID, syncKey string) (int, error) {
	return b.routeFolder(ctx, folderID).GetItemCount(ctx, folderID, syncKey)
}

func (b *Backend) SendMail(ctx context.Context, mime []byte, save bool) error {
	return b.imap.SendMail(ctx, mime, save)
}

func (b *Backend) SmartForward(ctx context.Context, itemID, folderID string, mime []byte) error {
	return b.imap.SmartForward(ctx, itemID, folderID, mime)
}

func (b *Backend) SmartReply(ctx context.Context, itemID, folderID string, mime []byte) error {
	return b.imap.SmartReply(ctx, itemID, folderID, mime)
}

func (b *Backend) GetAttachment(ctx context.Context, ref string) ([]byte, string, error) {
	return b.imap.GetAttachment(ctx, ref)
}

func (b *Backend) MoveItems(ctx context.Context, moves []protocol.MoveRequest) ([]protocol.MoveResult, error) {
	return b.imap.MoveItems(ctx, moves)
}

func (b *Backend) MeetingResponse(ctx context.Context, reqID, folderID string, resp protocol.MeetingResponseStatus) (string, error) {
	return b.caldav.MeetingResponse(ctx, reqID, folderID, resp)
}

func (b *Backend) Search(ctx context.Context, query *activesync.SearchQuery) ([]protocol.SearchResult, int, error) {
	return b.imap.Search(ctx, query)
}

func (b *Backend) GetDevicePolicy(ctx context.Context) (*protocol.Policy, error) {
	return b.imap.GetDevicePolicy(ctx)
}

func (b *Backend) AcknowledgePolicy(ctx context.Context, key string) error {
	return b.imap.AcknowledgePolicy(ctx, key)
}

func (b *Backend) GetDeviceInfo(ctx context.Context, deviceID string) (*protocol.DeviceInfo, error) {
	return b.imap.GetDeviceInfo(ctx, deviceID)
}

func (b *Backend) SaveDeviceInfo(ctx context.Context, info *protocol.DeviceInfo) error {
	return b.imap.SaveDeviceInfo(ctx, info)
}

// routeFolder selects the sub-backend responsible for the given folder ID.
// CardDAV and CalDAV paths are typically distinguished from IMAP mailbox names.
func (b *Backend) routeFolder(_ context.Context, folderID string) activesync.Backend {
	// Simple heuristic: if the folderID looks like a URL path (starts with /),
	// check for known CalDAV or CardDAV path patterns.
	// A more complete implementation would cache the folder list at Setup time.
	if len(folderID) > 0 && folderID[0] == '/' {
		if containsAny(folderID, "carddav", "addressbook", "contacts") {
			return b.carddav
		}
		if containsAny(folderID, "caldav", "calendar", "tasks") {
			return b.caldav
		}
	}
	return b.imap
}

func containsAny(s string, substrs ...string) bool {
	lower := toLower(s)
	for _, sub := range substrs {
		if contains(lower, sub) {
			return true
		}
	}
	return false
}

func toLower(s string) string {
	out := make([]byte, len(s))
	for i := range s {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		out[i] = c
	}
	return string(out)
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && func() bool {
		for i := 0; i <= len(s)-len(sub); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
		return false
	}()
}

// ensure fmt is used
var _ = fmt.Sprintf
