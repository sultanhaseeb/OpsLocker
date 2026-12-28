package vault

import (
	"time"

	"github.com/sultanhaseeb/OpsLocker/internal/s3"
)

// Cloud says where the user keeps copies of this vault. It holds no AWS keys.
type Cloud struct {
	s3.Target
	Key     string    `json:"key"`              // where the copies go in the bucket
	SavedAt time.Time `json:"savedAt,omitzero"` // of the last copy
}

// Cloud returns nil when there is no S3 backup, or while the vault is locked.
func (v *Vault) Cloud() *Cloud {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.body == nil || v.body.Cloud == nil {
		return nil
	}
	c := *v.body.Cloud
	return &c
}

// SetCloud turns S3 backup on, or off with nil.
func (v *Vault) SetCloud(c *Cloud) error {
	return v.change(func(b *body) error { b.Cloud = c; return nil })
}
