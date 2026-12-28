package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/sultanhaseeb/OpsLocker/internal/s3"
	"github.com/sultanhaseeb/OpsLocker/internal/vault"
)

// S3Profiles returns the profiles of the AWS CLI. It fails when there is no CLI.
func (a *API) S3Profiles(ctx context.Context) ([]string, error) { return s3.Profiles(ctx) }

// S3SignIn opens AWS's sign-in page in the browser and waits for the user.
func (a *API) S3SignIn(ctx context.Context, profile string) error {
	err := s3.SignIn(ctx, profile)
	a.Touch()
	return err
}

// SetS3 checks the bucket, and from then on BackupS3 saves this profile there.
func (a *API) SetS3(ctx context.Context, t s3.Target) error {
	p := a.current.Load()
	if !p.vault.Unlocked() {
		return vault.ErrLocked
	}
	if err := t.Ready(ctx); err != nil {
		return err
	}
	c := vault.Cloud{Target: t}
	if old := p.vault.Cloud(); old != nil {
		c.Key = old.Key
		if old.Bucket == t.Bucket {
			c.SavedAt = old.SavedAt
		}
	}
	if c.Key == "" {
		c.Key = s3.NewKey(a.profileName(p.id))
	}
	return p.vault.SetCloud(&c)
}

// StopS3 forgets the bucket. The copies in it stay.
func (a *API) StopS3() error { return a.vault().SetCloud(nil) }

func (a *API) profileName(id string) string {
	for _, p := range a.profiles.List() {
		if p.ID == id {
			return p.Name
		}
	}
	return "Profile"
}

// BackupS3 saves an encrypted copy of the open profile in the bucket.
func (a *API) BackupS3(ctx context.Context) error {
	v := a.vault()
	c := v.Cloud()
	if c == nil {
		return errors.New("set up the S3 backup first")
	}
	at := time.Now().UTC()
	// The upload reads a copy of its own, so saving something meanwhile is safe.
	dir, err := os.MkdirTemp("", "opslocker-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, vault.FileName)
	if err := v.Export(path); err != nil {
		return err
	}
	if err := c.Upload(ctx, c.Key, path); err != nil {
		return err
	}
	if now := v.Cloud(); now != nil && now.Key == c.Key && now.Bucket == c.Bucket {
		now.SavedAt = at
		_ = v.SetCloud(now) // only to show it; the vault may be locked by now
	}
	return nil
}

// S3Copies lists what is in a bucket. It works while locked, to restore on a new computer.
func (a *API) S3Copies(ctx context.Context, t s3.Target) ([]s3.Copy, error) { return t.List(ctx) }

// RestoreS3 does the same as RestoreBackup, with a copy from a bucket.
func (a *API) RestoreS3(ctx context.Context, t s3.Target, key, version, name string) error {
	p := a.current.Load()
	if p.vault.Unlocked() {
		return errLockFirst
	}
	dir, err := os.MkdirTemp("", "opslocker-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, vault.FileName)
	if err := t.Download(ctx, key, version, path); err != nil {
		return err
	}
	if a.current.Load() != p || p.vault.Unlocked() {
		return errLockFirst // the user went on without waiting for the download
	}
	return a.restore(p, name, path)
}
