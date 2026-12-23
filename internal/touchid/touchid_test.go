//go:build unix

package touchid

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sultanhaseeb/OpsLocker/internal/vault"
)

// script makes a stand-in helper, to test how its answers are read.
func script(t *testing.T, body string) Helper {
	t.Helper()
	p := filepath.Join(t.TempDir(), "helper")
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+body), 0o700); err != nil {
		t.Fatal(err)
	}
	return Helper{Path: p}
}

func TestAnswers(t *testing.T) {
	if (Helper{}).Available() {
		t.Fatal("available without a helper")
	}
	if !script(t, `[ "$1" = status ] && echo '{}'`).Available() {
		t.Fatal("not available")
	}
	h, p, err := script(t, `[ "$1" = create ] && echo '{"key":"AQI=","publicKey":"AwQ="}'`).Create()
	if err != nil || string(h) != "\x01\x02" || string(p) != "\x03\x04" {
		t.Fatalf("%v %v %v", h, p, err)
	}
	secret := "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="
	got, err := script(t, `[ "$1" = agree ] && [ "$(cat)" = '{"key":"AQI=","peer":"AwQ="}' ] && echo '{"secret":"`+secret+`"}'`).
		Agree([]byte{1, 2}, []byte{3, 4})
	if err != nil || len(got) != 32 {
		t.Fatalf("%v %v", got, err)
	}
	for code, want := range map[string]error{"cancelled": ErrCancelled, "stale": vault.ErrQuickStale} {
		if _, err := script(t, `echo '{"error":"`+code+`"}'; exit 1`).Agree(nil, nil); !errors.Is(err, want) {
			t.Errorf("%s: %v", code, err)
		}
	}
	for _, body := range []string{"exit 1", "echo nonsense", `echo '{}'`, `echo '{"secret":"AQI="}'`} {
		if _, err := script(t, body).Agree(nil, nil); err == nil || !strings.Contains(err.Error(), "did not work") {
			t.Errorf("%q: %v", body, err)
		}
	}
}
