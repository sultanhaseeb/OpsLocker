package s3_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sultanhaseeb/OpsLocker/internal/s3"
	"github.com/sultanhaseeb/OpsLocker/internal/s3/s3test"
)

func TestBackupAndRestore(t *testing.T) {
	s := s3test.Start(t)
	to := s3.Target{Bucket: s.Bucket, Profile: "test"}
	if err := to.Ready(t.Context()); err != nil {
		t.Fatal(err)
	}
	if c, err := to.List(t.Context()); err != nil || len(c) != 0 {
		t.Fatalf("an empty bucket: %v, %v", c, err)
	}
	dir := t.TempDir()
	file, key := filepath.Join(dir, "a file.oplk"), s3.NewKey("Zürich / Work-1")
	if !strings.HasPrefix(key, "opslocker/Zürich - Work-1-") || key == s3.NewKey("Zürich / Work-1") {
		t.Fatalf("key %q", key)
	}
	for _, text := range []string{"first", "second"} {
		os.WriteFile(file, []byte(text), 0o600)
		if err := to.Upload(t.Context(), key, file); err != nil {
			t.Fatal(err)
		}
	}
	s.Put("opslocker/notes.txt", []byte("x"), time.Now())
	s.Put("other/Work-0123456789ab.oplk", []byte("x"), time.Now())
	old := "opslocker/Old-0123456789ab.oplk"
	for n := range 25 {
		s.Put(old, []byte("old"), time.Now().AddDate(0, 0, -30-n))
	}
	list, err := to.List(t.Context())
	if err != nil || len(list) != 22 {
		t.Fatalf("got %d, %v", len(list), err)
	}
	if list[0].Name != "Zürich - Work-1" || list[0].Size == 0 || list[21].Name != "Old" || list[21].At.After(list[2].At) {
		t.Fatalf("got %+v ... %+v", list[0], list[21])
	}
	out := filepath.Join(dir, "out.oplk")
	for _, c := range list[:2] {
		if err := to.Download(t.Context(), c.Key, c.Version, out); err != nil {
			t.Fatal(err)
		}
		got, _ := os.ReadFile(out)
		if want := map[string]string{"v1": "first", "v2": "second"}[c.Version]; !bytes.Equal(got, []byte(want)) {
			t.Fatalf("version %s has %q", c.Version, got)
		}
	}
	if err := to.Download(t.Context(), key, "v99", out); err == nil || !strings.Contains(err.Error(), "no longer") {
		t.Fatalf("a version that is gone: %v", err)
	}
}

func TestProblemsAreExplained(t *testing.T) {
	s := s3test.Start(t)
	to := s3.Target{Bucket: s.Bucket, Profile: "test"}
	want := func(err error, part string) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), part) {
			t.Errorf("got %v, want something with %q", err, part)
		}
	}
	for _, status := range []string{"", "Suspended"} {
		s.Versioning(status)
		want(to.Ready(t.Context()), "turn on versioning")
	}
	want(s3.Target{Bucket: "not-there", Profile: "test"}.Ready(t.Context()), "no bucket")
	want(s3.Target{Bucket: s.Bucket, Profile: "nobody"}.Ready(t.Context()), "does not have that profile")
	if err := (s3.Target{Bucket: s.Bucket, Profile: "expired"}).Ready(t.Context()); !errors.Is(err, s3.ErrSignIn) {
		t.Errorf("not signed in: %v", err)
	}
	want(s3.SignIn(t.Context(), "test"), "does not use SSO")
	s.Fail("AccessDenied")
	want(to.Ready(t.Context()), "AWS refused")
	s.Fail("ExpiredToken")
	if err := to.Ready(t.Context()); !errors.Is(err, s3.ErrSignIn) {
		t.Errorf("an expired sign-in: %v", err)
	}
	if names, err := s3.Profiles(t.Context()); err != nil || strings.Join(names, ",") != "test,expired" {
		t.Errorf("profiles %v, %v", names, err)
	}
}

// Nothing that the page or the bucket sends may turn into an option of the CLI.
func TestOnlyGoodNames(t *testing.T) {
	good := s3.NewKey("Work")
	for _, b := range []string{"", "s3://bucket", "a", "My-Bucket", "--profile=x", "a b", "bucket/folder"} {
		if (s3.Target{Bucket: b}).Check() == nil {
			t.Errorf("took the bucket %q", b)
		}
	}
	if (s3.Target{Bucket: "good", Region: "x --y"}).Check() == nil || (s3.Target{Bucket: "good", Profile: "a\nb"}).Check() == nil {
		t.Error("took a bad region or profile")
	}
	to := s3.Target{Bucket: "good"}
	for _, c := range [][2]string{{"../x", "v1"}, {"opslocker/x.oplk", "v1"}, {good, ""}, {good, "a b"}, {"file://" + good, "v1"}} {
		if err := to.Download(t.Context(), c[0], c[1], "x"); err == nil || !strings.Contains(err.Error(), "from the list") {
			t.Errorf("%q: %v", c, err)
		}
	}
	if err := to.Upload(t.Context(), "elsewhere", "x"); err == nil {
		t.Error("took a key outside the folder")
	}
}
