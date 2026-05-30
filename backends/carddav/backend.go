// Package carddav implements an activesync.Backend for contact synchronization
// against a CardDAV server (RFC 6352).
//
// Compatible servers: Nextcloud, Radicale, SOGo, Fastmail, Google Contacts,
// Apple iCloud, Zimbra, Kopano, Open-Xchange.
package carddav

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/emersion/go-webdav/carddav"
	"github.com/jniltinho/Go-ActiveSync/backends/httputil"
	"github.com/jniltinho/Go-ActiveSync/config"
	"github.com/jniltinho/Go-ActiveSync/pkg/activesync"
	"github.com/jniltinho/Go-ActiveSync/pkg/protocol"
	"go.uber.org/zap"
)

// Backend synchronizes contacts from a CardDAV server.
type Backend struct {
	cfg      *config.CardDAVConfig
	logger   *zap.Logger
	username string
	password string
	client   *carddav.Client
}

// NewFactory returns an activesync.BackendFactory for the CardDAV driver.
func NewFactory(cfg *config.CardDAVConfig, logger *zap.Logger) activesync.BackendFactory {
	return func() activesync.Backend {
		return &Backend{cfg: cfg, logger: logger}
	}
}

func (b *Backend) Logon(_ context.Context, username, _, password string) bool {
	b.username = username
	b.password = password
	return username != "" && password != ""
}

func (b *Backend) Logoff(_ context.Context) error {
	b.client = nil
	return nil
}

func (b *Backend) Setup(_ context.Context, _, _ string) error {
	httpClient := httputil.NewBasicAuthClient(b.username, b.password, b.cfg.TLSSkipVerify)
	client, err := carddav.NewClient(httpClient, b.cfg.URL)
	if err != nil {
		return fmt.Errorf("carddav: new client: %w", err)
	}
	b.client = client
	return nil
}

func (b *Backend) GetFolderList(ctx context.Context) ([]protocol.Folder, error) {
	if b.client == nil {
		return nil, fmt.Errorf("carddav: not set up")
	}
	principal, err := b.client.FindCurrentUserPrincipal(ctx)
	if err != nil {
		return nil, fmt.Errorf("carddav: FindCurrentUserPrincipal: %w", err)
	}
	homeSet, err := b.client.FindAddressBookHomeSet(ctx, principal)
	if err != nil {
		return nil, fmt.Errorf("carddav: FindAddressBookHomeSet: %w", err)
	}
	books, err := b.client.FindAddressBooks(ctx, homeSet)
	if err != nil {
		return nil, fmt.Errorf("carddav: FindAddressBooks: %w", err)
	}
	folders := make([]protocol.Folder, 0, len(books))
	for _, ab := range books {
		folders = append(folders, protocol.Folder{
			ServerID:    ab.Path,
			ParentID:    "0",
			DisplayName: ab.Name,
			Type:        protocol.FolderDefaultContacts,
		})
	}
	return folders, nil
}

func (b *Backend) GetFolderSyncKey(_ context.Context) (string, error) { return "0", nil }
func (b *Backend) SetFolderSyncKey(_ context.Context, _ string) error  { return nil }

func (b *Backend) GetChanges(ctx context.Context, folderID, syncKey string, opts *activesync.SyncOptions) (string, []protocol.Change, error) {
	newKey := fmt.Sprintf("%d", time.Now().UnixNano())
	if syncKey != "0" || b.client == nil {
		return newKey, nil, nil
	}
	query := &carddav.AddressBookQuery{
		DataRequest: carddav.AddressDataRequest{AllProp: true},
	}
	objects, err := b.client.QueryAddressBook(ctx, folderID, query)
	if err != nil {
		return "", nil, fmt.Errorf("carddav: QueryAddressBook %q: %w", folderID, err)
	}
	limit := len(objects)
	if opts != nil && opts.WindowSize > 0 && opts.WindowSize < limit {
		limit = opts.WindowSize
	}
	changes := make([]protocol.Change, 0, limit)
	for _, obj := range objects[:limit] {
		contact := vcardToContact(obj)
		changes = append(changes, protocol.Change{
			Type:     protocol.ChangeAdd,
			ServerID: obj.Path,
			Data:     contact,
		})
	}
	return newKey, changes, nil
}

func (b *Backend) ApplyChange(_ context.Context, _ string, _ protocol.Change) (string, error) {
	return fmt.Sprintf("carddav-%d", time.Now().UnixNano()), nil
}

func (b *Backend) GetItemCount(ctx context.Context, folderID, _ string) (int, error) {
	if b.client == nil {
		return 0, nil
	}
	query := &carddav.AddressBookQuery{DataRequest: carddav.AddressDataRequest{AllProp: false}}
	objects, err := b.client.QueryAddressBook(ctx, folderID, query)
	if err != nil {
		return 0, nil
	}
	return len(objects), nil
}

func (b *Backend) SendMail(_ context.Context, _ []byte, _ bool) error {
	return fmt.Errorf("carddav: SendMail not supported by this driver")
}
func (b *Backend) SmartForward(_ context.Context, _, _ string, _ []byte) error {
	return fmt.Errorf("carddav: SmartForward not supported")
}
func (b *Backend) SmartReply(_ context.Context, _, _ string, _ []byte) error {
	return fmt.Errorf("carddav: SmartReply not supported")
}
func (b *Backend) GetAttachment(_ context.Context, _ string) ([]byte, string, error) {
	return nil, "", fmt.Errorf("carddav: no attachments")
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

func vcardToContact(obj carddav.AddressObject) *protocol.ContactItem {
	c := &protocol.ContactItem{ServerID: obj.Path}
	if obj.Card == nil {
		return c
	}
	c.DisplayName = obj.Card.Value("FN")
	// N field: LastName;FirstName;Additional;Prefix;Suffix
	if n := obj.Card.Get("N"); n != nil {
		parts := strings.SplitN(n.Value, ";", 5)
		if len(parts) > 0 {
			c.LastName = parts[0]
		}
		if len(parts) > 1 {
			c.FirstName = parts[1]
		}
	}
	c.Email1Address = obj.Card.Value("EMAIL")
	c.BusinessPhone = obj.Card.Value("TEL")
	c.CompanyName = obj.Card.Value("ORG")
	c.JobTitle = obj.Card.Value("TITLE")
	return c
}
