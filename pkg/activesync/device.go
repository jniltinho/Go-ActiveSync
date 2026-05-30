package activesync

import (
	"crypto/rand"
	"encoding/hex"
	"sync"
	"time"
)

// DeviceState holds per-device synchronization state.
// In production, persist this via a StateMachine implementation.
type DeviceState struct {
	mu sync.RWMutex

	DeviceID   string
	DeviceType string
	UserAgent  string
	Username   string

	PolicyKey      string
	PolicyAcked    bool
	FolderSyncKey  string
	ItemSyncKeys   map[string]string // folderID → syncKey
	LastSyncTime   map[string]time.Time

	CreatedAt time.Time
	UpdatedAt time.Time
}

// NewDeviceState creates an empty DeviceState for the given device.
func NewDeviceState(deviceID, deviceType, username string) *DeviceState {
	return &DeviceState{
		DeviceID:    deviceID,
		DeviceType:  deviceType,
		Username:    username,
		ItemSyncKeys: make(map[string]string),
		LastSyncTime: make(map[string]time.Time),
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}
}

// GetSyncKey returns the current sync key for a folder.
// Returns "0" if no key has been assigned yet.
func (d *DeviceState) GetSyncKey(folderID string) string {
	d.mu.RLock()
	defer d.mu.RUnlock()
	if key, ok := d.ItemSyncKeys[folderID]; ok {
		return key
	}
	return "0"
}

// SetSyncKey updates the sync key for a folder.
func (d *DeviceState) SetSyncKey(folderID, key string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.ItemSyncKeys[folderID] = key
	d.LastSyncTime[folderID] = time.Now()
	d.UpdatedAt = time.Now()
}

// GeneratePolicyKey creates a new random policy key.
func GeneratePolicyKey() (string, error) {
	b := make([]byte, 4)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// GenerateSyncKey creates a new random sync key.
func GenerateSyncKey() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// DeviceStore is a thread-safe in-memory store for DeviceState objects.
// Replace with a persistent implementation for production use.
type DeviceStore struct {
	mu      sync.RWMutex
	devices map[string]*DeviceState // key: deviceID+":"+username
}

// NewDeviceStore creates an empty in-memory device store.
func NewDeviceStore() *DeviceStore {
	return &DeviceStore{
		devices: make(map[string]*DeviceState),
	}
}

func (s *DeviceStore) key(deviceID, username string) string {
	return deviceID + ":" + username
}

// Get retrieves or creates a DeviceState for the given device/user pair.
func (s *DeviceStore) Get(deviceID, deviceType, username string) *DeviceState {
	k := s.key(deviceID, username)
	s.mu.RLock()
	d, ok := s.devices[k]
	s.mu.RUnlock()
	if ok {
		return d
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	// Double-check after acquiring write lock
	if d, ok = s.devices[k]; ok {
		return d
	}
	d = NewDeviceState(deviceID, deviceType, username)
	s.devices[k] = d
	return d
}

// Save persists an updated DeviceState (no-op in the in-memory implementation).
func (s *DeviceStore) Save(d *DeviceState) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	k := s.key(d.DeviceID, d.Username)
	s.devices[k] = d
	return nil
}
