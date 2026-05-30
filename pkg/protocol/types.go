package protocol

import "time"

// FolderType identifies the type of an Exchange folder.
type FolderType int

const (
	FolderGeneric          FolderType = 1
	FolderDefaultInbox     FolderType = 2
	FolderDefaultDrafts    FolderType = 3
	FolderDefaultDeleted   FolderType = 4
	FolderDefaultSent      FolderType = 5
	FolderDefaultOutbox    FolderType = 6
	FolderDefaultTasks     FolderType = 7
	FolderDefaultCalendar  FolderType = 8
	FolderDefaultContacts  FolderType = 9
	FolderDefaultNotes     FolderType = 10
	FolderDefaultJournal   FolderType = 11
	FolderUserMail         FolderType = 12
	FolderUserCalendar     FolderType = 13
	FolderUserContacts     FolderType = 14
	FolderUserTasks        FolderType = 15
	FolderUserJournal      FolderType = 16
	FolderUserNotes        FolderType = 17
	FolderUnknown          FolderType = 18
	FolderRecipientCache   FolderType = 19
)

// FolderClass returns the AS sync class string for a folder type.
func (ft FolderType) FolderClass() string {
	switch ft {
	case FolderDefaultCalendar, FolderUserCalendar:
		return "Calendar"
	case FolderDefaultContacts, FolderUserContacts:
		return "Contacts"
	case FolderDefaultTasks, FolderUserTasks:
		return "Tasks"
	case FolderDefaultNotes, FolderUserNotes:
		return "Notes"
	default:
		return "Email"
	}
}

// FilterType defines the time window for synchronization.
type FilterType int

const (
	FilterAll      FilterType = 0
	Filter1Day     FilterType = 1
	Filter3Days    FilterType = 2
	Filter1Week    FilterType = 3
	Filter2Weeks   FilterType = 4
	Filter1Month   FilterType = 5
	Filter3Months  FilterType = 6
	Filter6Months  FilterType = 7
)

// BodyType identifies the format of the email body.
type BodyType int

const (
	BodyTypePlainText BodyType = 1
	BodyTypeHTML      BodyType = 2
	BodyTypeRTF       BodyType = 3
	BodyTypeMIME      BodyType = 4
)

// Folder represents an Exchange mailbox folder.
type Folder struct {
	ServerID    string
	ParentID    string
	DisplayName string
	Type        FolderType
}

// SyncState holds the synchronization state for a folder/collection.
type SyncState struct {
	SyncKey  string
	FolderID string
	Filter   FilterType
}

// Change describes a server-side item change returned during sync.
type Change struct {
	Type     ChangeType
	ServerID string
	Data     any // *EmailItem, *ContactItem, *CalendarItem, or *TaskItem
}

// ChangeType classifies a sync change.
type ChangeType int

const (
	ChangeAdd    ChangeType = 1
	ChangeModify ChangeType = 2
	ChangeDelete ChangeType = 3
	ChangeSoftDelete ChangeType = 4
)

// EmailItem represents an email message for synchronization.
type EmailItem struct {
	ServerID    string
	Subject     string
	From        string
	To          string
	Cc          string
	DateReceived time.Time
	Read        bool
	Importance  int
	Body        string
	BodyType    BodyType
	Attachments []Attachment
	Categories  []string
	Flag        *Flag
}

// ContactItem represents a contact for synchronization.
type ContactItem struct {
	ServerID        string
	FirstName       string
	LastName        string
	DisplayName     string
	Email1Address   string
	Email2Address   string
	BusinessPhone   string
	MobilePhone     string
	HomePhone       string
	CompanyName     string
	JobTitle        string
	BusinessCity    string
	BusinessStreet  string
	BusinessCountry string
	Categories      []string
}

// CalendarItem represents a calendar appointment for synchronization.
type CalendarItem struct {
	ServerID    string
	Subject     string
	StartTime   time.Time
	EndTime     time.Time
	AllDayEvent bool
	Location    string
	Body        string
	BusyStatus  int
	Sensitivity int
	Attendees   []Attendee
	Categories  []string
	UID         string
}

// Attendee represents a meeting attendee.
type Attendee struct {
	Email  string
	Name   string
	Status int
	Type   int
}

// TaskItem represents a task for synchronization.
type TaskItem struct {
	ServerID    string
	Subject     string
	DueDate     *time.Time
	StartDate   *time.Time
	Complete    bool
	Importance  int
	Categories  []string
	Body        string
}

// Attachment represents an email attachment.
type Attachment struct {
	FileReference string
	DisplayName   string
	ContentType   string
	EstimatedSize int64
	IsInline      bool
	ContentID     string
	Method        int
}

// Flag represents an email flag (follow-up).
type Flag struct {
	Status    int
	FlagType  string
	StartDate *time.Time
	DueDate   *time.Time
}

// Policy represents a device security policy exchanged during Provision.
type Policy struct {
	PolicyKey                          string
	PolicyType                         string
	DevicePasswordEnabled              bool
	AlphanumericDevicePasswordRequired bool
	RequireDeviceEncryption            bool
	MinDevicePasswordLength            int
	MaxInactivityTimeDeviceLock        int
	MaxDevicePasswordFailedAttempts    int
	MaxAttachmentSize                  int
	AllowSimpleDevicePassword          bool
	DevicePasswordExpiration           int
	DevicePasswordHistory              int
	AllowStorageCard                   bool
	AllowCamera                        bool
	AllowWiFi                          bool
	AllowBrowser                       bool
	AttachmentsEnabled                 bool
	AllowHTMLEmail                     bool
	MaxEmailAgeFilter                  FilterType
}

// DefaultPolicy returns a permissive default policy.
func DefaultPolicy() *Policy {
	return &Policy{
		PolicyType:                  "MS-EAS-Provisioning-WBXML",
		DevicePasswordEnabled:       false,
		AllowStorageCard:            true,
		AllowCamera:                 true,
		AllowWiFi:                   true,
		AllowBrowser:                true,
		AttachmentsEnabled:          true,
		AllowHTMLEmail:              true,
		AllowSimpleDevicePassword:   true,
		MaxEmailAgeFilter:           FilterAll,
		MaxDevicePasswordFailedAttempts: 8,
		MaxInactivityTimeDeviceLock: 900,
	}
}

// DeviceInfo holds information about the syncing device.
type DeviceInfo struct {
	DeviceID      string
	DeviceType    string
	FriendlyName  string
	Model         string
	IMEI          string
	OS            string
	OSLanguage    string
	PhoneNumber   string
	UserAgent     string
	MobileOperator string
	SmtpAddress   string
}

// SearchResult holds a single search result.
type SearchResult struct {
	LongID     string
	FolderID   string
	Properties any
}

// MoveRequest is a request to move an item between folders.
type MoveRequest struct {
	SrcMsgID string
	SrcFldID string
	DstFldID string
}

// MoveResult holds the result of a move operation.
type MoveResult struct {
	SrcMsgID string
	DstMsgID string
	Status   MoveItemsStatus
}
