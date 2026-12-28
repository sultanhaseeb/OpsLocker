package main

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/sultanhaseeb/OpsLocker/internal/s3"
	"github.com/sultanhaseeb/OpsLocker/internal/s3/s3test"
	"github.com/sultanhaseeb/OpsLocker/internal/vault"
)

func TestS3Backup(t *testing.T) {
	s := s3test.Start(t)
	ctx, to := t.Context(), s3.Target{Bucket: s.Bucket, Profile: "test"}
	a := open(t)
	save(t, a, "very-unique-name")
	if err := a.BackupS3(ctx); err == nil || a.State().S3 != nil {
		t.Fatalf("backed up without a bucket: %v", err)
	}
	s.Versioning("Suspended")
	if err := a.SetS3(ctx, to); err == nil || a.State().S3 != nil {
		t.Fatalf("took a bucket that keeps no old versions: %v", err)
	}
	s.Versioning("Enabled")
	if err := a.SetS3(ctx, to); err != nil {
		t.Fatal(err)
	}
	if err := a.BackupS3(ctx); err != nil {
		t.Fatal(err)
	}
	c := a.State().S3
	if c == nil || c.SavedAt.IsZero() || !strings.HasPrefix(c.Key, "opslocker/Test-") {
		t.Fatalf("got %+v", c)
	}
	if err := a.SetS3(ctx, to); err != nil || a.State().S3.Key != c.Key || a.State().S3.SavedAt.IsZero() {
		t.Fatalf("saving the same bucket again changed something: %v", err)
	}
	for _, o := range s.Objects() {
		if bytes.Contains(o.Data, []byte("very-unique")) || !bytes.Contains(o.Data, []byte("opslocker-vault")) {
			t.Fatal("the bucket should have the encrypted file")
		}
	}
	if err := a.RestoreS3(ctx, to, c.Key, "v1", ""); !errors.Is(err, errLockFirst) {
		t.Fatalf("restored over an open vault: %v", err)
	}
	a.Lock()
	if a.State().S3 != nil || a.SetS3(ctx, to) != vault.ErrLocked {
		t.Fatal("the bucket is known while locked")
	}

	// A new computer.
	b := NewAPI(t.TempDir())
	b.screenLocked = a.screenLocked
	list, err := b.S3Copies(ctx, to)
	if err != nil || len(list) != 1 || list[0].Name != "Test" {
		t.Fatalf("got %+v, %v", list, err)
	}
	if err := b.RestoreS3(ctx, to, list[0].Key, list[0].Version, "Test"); err != nil {
		t.Fatal(err)
	}
	if err := b.Unlock(pw); err != nil {
		t.Fatal(err)
	}
	if names(t, b) != "very-unique-name" {
		t.Fatal("the item is missing")
	}
	// It goes on in the same place, as a new version.
	if err := b.BackupS3(ctx); err != nil {
		t.Fatal(err)
	}
	if o := s.Objects(); len(o) != 2 || o[1].Key != c.Key {
		t.Fatalf("got %d objects", len(o))
	}
	if err := b.StopS3(); err != nil || b.State().S3 != nil || len(s.Objects()) != 2 {
		t.Fatalf("turning it off: %v", err)
	}
}
