// Package caldav implements an activesync.Backend for calendar and task
// synchronization against a CalDAV server (RFC 4791).
//
// Compatible servers: Nextcloud, Radicale, SOGo, Fastmail, Google Calendar,
// Apple iCloud, Zimbra, Kopano, Open-Xchange.
package caldav

import (
	"context"
	"fmt"
	"time"

	"github.com/emersion/go-webdav/caldav"
	"github.com/jniltinho/Go-ActiveSync/backends/httputil"
	"github.com/jniltinho/Go-ActiveSync/config"
	"github.com/jniltinho/Go-ActiveSync/pkg/activesync"
	"github.com/jniltinho/Go-ActiveSync/pkg/protocol"
	"go.uber.org/zap"
)

// Backend synchronizes calendar items and tasks from a CalDAV server.
type Backend struct {
	cfg      *config.CalDAVConfig
	logger   *zap.Logger
	username string
	password string
	client   *caldav.Client
}

// NewFactory returns an activesync.BackendFactory for the CalDAV driver.
func NewFactory(cfg *config.CalDAVConfig, logger *zap.Logger) activesync.BackendFactory {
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
	client, err := caldav.NewClient(httpClient, b.cfg.URL)
	if err != nil {
		return fmt.Errorf("caldav: new client: %w", err)
	}
	b.client = client
	return nil
}

func (b *Backend) GetFolderList(ctx context.Context) ([]protocol.Folder, error) {
	if b.client == nil {
		return nil, fmt.Errorf("caldav: not set up")
	}
	principal, err := b.client.FindCurrentUserPrincipal(ctx)
	if err != nil {
		return nil, fmt.Errorf("caldav: FindCurrentUserPrincipal: %w", err)
	}
	homeSet, err := b.client.FindCalendarHomeSet(ctx, principal)
	if err != nil {
		return nil, fmt.Errorf("caldav: FindCalendarHomeSet: %w", err)
	}
	cals, err := b.client.FindCalendars(ctx, homeSet)
	if err != nil {
		return nil, fmt.Errorf("caldav: FindCalendars: %w", err)
	}
	folders := make([]protocol.Folder, 0, len(cals))
	for _, cal := range cals {
		ft := protocol.FolderDefaultCalendar
		// Tasks collections are identified by their supported component set
		for _, comp := range cal.SupportedComponentSet {
			if comp == "VTODO" {
				ft = protocol.FolderDefaultTasks
				break
			}
		}
		folders = append(folders, protocol.Folder{
			ServerID:    cal.Path,
			ParentID:    "0",
			DisplayName: cal.Name,
			Type:        ft,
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
	query := &caldav.CalendarQuery{
		CompRequest: caldav.CalendarCompRequest{
			Name:  "VCALENDAR",
			AllProps: true,
		},
	}
	objects, err := b.client.QueryCalendar(ctx, folderID, query)
	if err != nil {
		return "", nil, fmt.Errorf("caldav: QueryCalendar %q: %w", folderID, err)
	}
	limit := len(objects)
	if opts != nil && opts.WindowSize > 0 && opts.WindowSize < limit {
		limit = opts.WindowSize
	}
	changes := make([]protocol.Change, 0, limit)
	for _, obj := range objects[:limit] {
		item := icalToCalendar(obj)
		changes = append(changes, protocol.Change{
			Type:     protocol.ChangeAdd,
			ServerID: obj.Path,
			Data:     item,
		})
	}
	return newKey, changes, nil
}

func (b *Backend) ApplyChange(_ context.Context, _ string, _ protocol.Change) (string, error) {
	return fmt.Sprintf("caldav-%d", time.Now().UnixNano()), nil
}

func (b *Backend) GetItemCount(ctx context.Context, folderID, _ string) (int, error) {
	if b.client == nil {
		return 0, nil
	}
	query := &caldav.CalendarQuery{CompRequest: caldav.CalendarCompRequest{Name: "VCALENDAR"}}
	objects, err := b.client.QueryCalendar(ctx, folderID, query)
	if err != nil {
		return 0, nil
	}
	return len(objects), nil
}

func (b *Backend) SendMail(_ context.Context, _ []byte, _ bool) error {
	return fmt.Errorf("caldav: SendMail not supported")
}
func (b *Backend) SmartForward(_ context.Context, _, _ string, _ []byte) error {
	return fmt.Errorf("caldav: SmartForward not supported")
}
func (b *Backend) SmartReply(_ context.Context, _, _ string, _ []byte) error {
	return fmt.Errorf("caldav: SmartReply not supported")
}
func (b *Backend) GetAttachment(_ context.Context, _ string) ([]byte, string, error) {
	return nil, "", fmt.Errorf("caldav: no attachments")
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

func icalToCalendar(obj caldav.CalendarObject) *protocol.CalendarItem {
	item := &protocol.CalendarItem{ServerID: obj.Path}
	if obj.Data != nil {
		for _, comp := range obj.Data.Children {
			if comp.Name != "VEVENT" {
				continue
			}
			if s := comp.Props.Get("SUMMARY"); s != nil {
				item.Subject = s.Value
			}
			if u := comp.Props.Get("UID"); u != nil {
				item.UID = u.Value
			}
			if dtstart := comp.Props.Get("DTSTART"); dtstart != nil {
				t, err := time.Parse("20060102T150405Z", dtstart.Value)
				if err == nil {
					item.StartTime = t
				}
			}
			if dtend := comp.Props.Get("DTEND"); dtend != nil {
				t, err := time.Parse("20060102T150405Z", dtend.Value)
				if err == nil {
					item.EndTime = t
				}
			}
			if loc := comp.Props.Get("LOCATION"); loc != nil {
				item.Location = loc.Value
			}
		}
	}
	return item
}
