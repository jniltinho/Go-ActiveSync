// Package protocol defines Microsoft ActiveSync protocol constants, command codes,
// status codes, and shared data types used across the server and client.
package protocol

// CommandCode identifies an ActiveSync command.
type CommandCode int

const (
	CmdUnknown          CommandCode = -1
	CmdSync             CommandCode = 0
	CmdSendMail         CommandCode = 1
	CmdSmartForward     CommandCode = 2
	CmdSmartReply       CommandCode = 3
	CmdGetAttachment    CommandCode = 4
	CmdFolderSync       CommandCode = 9
	CmdFolderCreate     CommandCode = 10
	CmdFolderDelete     CommandCode = 11
	CmdFolderUpdate     CommandCode = 12
	CmdMoveItems        CommandCode = 14
	CmdGetItemEstimate  CommandCode = 15
	CmdMeetingResponse  CommandCode = 16
	CmdSearch           CommandCode = 17
	CmdSettings         CommandCode = 18
	CmdPing             CommandCode = 19
	CmdItemOperations   CommandCode = 20
	CmdProvision        CommandCode = 21
	CmdResolveRecipients CommandCode = 22
	CmdValidateCert     CommandCode = 23
	CmdFind             CommandCode = 32
	CmdOptions          CommandCode = 100 // HTTP OPTIONS, not a WBXML command
	CmdAutodiscover     CommandCode = 101
)

// commandNames maps command name strings to CommandCodes.
var commandNames = map[string]CommandCode{
	"Sync":             CmdSync,
	"SendMail":         CmdSendMail,
	"SmartForward":     CmdSmartForward,
	"SmartReply":       CmdSmartReply,
	"GetAttachment":    CmdGetAttachment,
	"FolderSync":       CmdFolderSync,
	"FolderCreate":     CmdFolderCreate,
	"FolderDelete":     CmdFolderDelete,
	"FolderUpdate":     CmdFolderUpdate,
	"MoveItems":        CmdMoveItems,
	"GetItemEstimate":  CmdGetItemEstimate,
	"MeetingResponse":  CmdMeetingResponse,
	"Search":           CmdSearch,
	"Settings":         CmdSettings,
	"Ping":             CmdPing,
	"ItemOperations":   CmdItemOperations,
	"Provision":        CmdProvision,
	"ResolveRecipients": CmdResolveRecipients,
	"ValidateCert":     CmdValidateCert,
	"Find":             CmdFind,
}

// ParseCommand converts a command name string to its CommandCode.
func ParseCommand(name string) CommandCode {
	if c, ok := commandNames[name]; ok {
		return c
	}
	return CmdUnknown
}

// String returns the string name for a CommandCode.
func (c CommandCode) String() string {
	for name, code := range commandNames {
		if code == c {
			return name
		}
	}
	return "Unknown"
}

// NeedsAuth returns true if the command requires an authenticated user.
func (c CommandCode) NeedsAuth() bool {
	switch c {
	case CmdAutodiscover:
		return false
	default:
		return true
	}
}

// NeedsProvisioning returns true if the command requires a valid policy key.
func (c CommandCode) NeedsProvisioning() bool {
	switch c {
	case CmdProvision, CmdAutodiscover, CmdValidateCert, CmdResolveRecipients:
		return false
	default:
		return true
	}
}

// NeedsWBXMLBody returns true if the command body is WBXML (vs plain MIME).
func (c CommandCode) NeedsWBXMLBody() bool {
	switch c {
	case CmdSendMail, CmdSmartForward, CmdSmartReply:
		return false
	default:
		return true
	}
}

// SupportedVersions lists the AS protocol versions advertised by this server.
const SupportedVersions = "2.0,2.1,2.5,12.0,12.1,14.0,14.1"

// SupportedCommands lists the commands advertised in the OPTIONS response.
const SupportedCommands = "Sync,SendMail,SmartForward,SmartReply,GetAttachment,GetHierarchy,CreateCollection,DeleteCollection,MoveCollection,FolderSync,FolderCreate,FolderDelete,FolderUpdate,MoveItems,GetItemEstimate,MeetingResponse,Search,Settings,Ping,ItemOperations,Provision,ResolveRecipients,ValidateCert"

// ServerHeader is the X-MS-Server-ActiveSync header value.
const ServerHeader = "Microsoft-ActiveSync/14.1"
