package protocol

// SyncStatus defines status codes for the Sync command.
type SyncStatus int

const (
	SyncSuccess              SyncStatus = 1
	SyncInvalidSyncKey       SyncStatus = 3
	SyncProtocolError        SyncStatus = 4
	SyncServerError          SyncStatus = 5
	SyncClientServerConflict SyncStatus = 6
	SyncObjectNotFound       SyncStatus = 7
	SyncOutOfDisk            SyncStatus = 8
	SyncConflict             SyncStatus = 9
	SyncFolderNotFound       SyncStatus = 12
	SyncEncryptionRequired   SyncStatus = 14
	SyncUnknownError         SyncStatus = 15
)

// FolderSyncStatus defines status codes for the FolderSync command.
type FolderSyncStatus int

const (
	FolderSyncSuccess           FolderSyncStatus = 1
	FolderSyncSystemFolderSync  FolderSyncStatus = 6
	FolderSyncFolderSyncRequired FolderSyncStatus = 9
	FolderSyncInvalidSyncKey    FolderSyncStatus = 9
	FolderSyncMalformedRequest  FolderSyncStatus = 10
	FolderSyncUnknownError      FolderSyncStatus = 11
)

// ProvisionStatus defines status codes for the Provision command.
type ProvisionStatus int

const (
	ProvisionSuccess         ProvisionStatus = 1
	ProvisionProtocolError   ProvisionStatus = 2
	ProvisionGeneralFailure  ProvisionStatus = 3
	ProvisionDeviceNotFullyProvisionable ProvisionStatus = 139
	ProvisionLegacyDeviceOnStrictPolicy  ProvisionStatus = 141
)

// PingStatus defines status codes for the Ping command.
type PingStatus int

const (
	PingNoChanges         PingStatus = 1
	PingChanges           PingStatus = 2
	PingMissingParams     PingStatus = 3
	PingIntervalOutOfRange PingStatus = 4
	PingFolderSyncRequired PingStatus = 5
	PingServerError       PingStatus = 6
	PingMissingFolders    PingStatus = 7
)

// SearchStatus defines status codes for the Search command.
type SearchStatus int

const (
	SearchSuccess       SearchStatus = 1
	SearchServerError   SearchStatus = 2
	SearchBadRequest    SearchStatus = 3
	SearchRetryRequired SearchStatus = 10
	SearchFolderSyncRequired SearchStatus = 11
	SearchEndOfRange    SearchStatus = 12
)

// MeetingResponseStatus defines user response values for MeetingResponse.
type MeetingResponseStatus int

const (
	MeetingAccepted  MeetingResponseStatus = 1
	MeetingTentative MeetingResponseStatus = 2
	MeetingDeclined  MeetingResponseStatus = 3
)

// MoveItemsStatus defines status codes for MoveItems.
type MoveItemsStatus int

const (
	MoveItemsInvalidSourceID      MoveItemsStatus = 1
	MoveItemsInvalidDestinationID MoveItemsStatus = 2
	MoveItemsSuccess              MoveItemsStatus = 3
	MoveItemsSrcEqualsDst         MoveItemsStatus = 4
	MoveItemsOneOrMoreMoved       MoveItemsStatus = 4
	MoveItemsPartialFailure       MoveItemsStatus = 5
	MoveItemsCollisionDestination MoveItemsStatus = 7
)

// GetItemEstimateStatus defines status codes for GetItemEstimate.
type GetItemEstimateStatus int

const (
	GetItemEstimateSuccess           GetItemEstimateStatus = 1
	GetItemEstimateCollectionInvalid GetItemEstimateStatus = 2
	GetItemEstimateSyncKeyInvalid    GetItemEstimateStatus = 3
	GetItemEstimateCollectionNotFound GetItemEstimateStatus = 4
)

// ItemOperationsStatus defines status codes for ItemOperations.
type ItemOperationsStatus int

const (
	ItemOperationsSuccess         ItemOperationsStatus = 1
	ItemOperationsProtocolError   ItemOperationsStatus = 2
	ItemOperationsServerError     ItemOperationsStatus = 3
	ItemOperationsObjectNotFound  ItemOperationsStatus = 6
	ItemOperationsConnectionFailed ItemOperationsStatus = 7
	ItemOperationsBytesError      ItemOperationsStatus = 8
	ItemOperationsAttachmentTooLarge ItemOperationsStatus = 9
	ItemOperationsAccessDenied    ItemOperationsStatus = 10
	ItemOperationsPartialFailure  ItemOperationsStatus = 11
	ItemOperationsCredRequired    ItemOperationsStatus = 12
	ItemOperationsRequestTooLarge ItemOperationsStatus = 14
	ItemOperationsRetryLater      ItemOperationsStatus = 15
	ItemOperationsNeedPassword    ItemOperationsStatus = 16
	ItemOperationsInvalidRequest  ItemOperationsStatus = 155
)

// SettingsStatus defines status codes for Settings.
type SettingsStatus int

const (
	SettingsSuccess       SettingsStatus = 1
	SettingsProtocolError SettingsStatus = 2
	SettingsAccessDenied  SettingsStatus = 3
)
