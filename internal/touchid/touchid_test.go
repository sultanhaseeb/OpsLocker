package touchid

import (
	"errors"
	"strings"
	"testing"
	"unsafe"

	"github.com/sultanhaseeb/OpsLocker/internal/vault"
)

// fake answers in place of touchid.swift, to test how its answers are read.
func fake(t *testing.T, command, input, output string) Sensor {
	return Sensor{call: func(c string, in []byte, _ unsafe.Pointer) []byte {
		if c != command || string(in) != input {
			t.Errorf("got %s %s, want %s %s", c, in, command, input)
		}
		return []byte(output)
	}}
}

func TestAnswers(t *testing.T) {
	if (Sensor{}).Available() {
		t.Fatal("available without Touch ID in the build")
	}
	if !fake(t, "status", "null", `{}`).Available() {
		t.Fatal("not available")
	}
	h, p, err := fake(t, "create", "null", `{"key":"AQI=","publicKey":"AwQ="}`).Create()
	if err != nil || string(h) != "\x01\x02" || string(p) != "\x03\x04" {
		t.Fatalf("%v %v %v", h, p, err)
	}
	secret := `{"secret":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="}`
	got, err := fake(t, "agree", `{"key":"AQI=","peer":"AwQ="}`, secret).Agree([]byte{1, 2}, []byte{3, 4})
	if err != nil || len(got) != 32 {
		t.Fatalf("%v %v", got, err)
	}
	got, err = fake(t, "agree", `{"key":"AQI=","peer":"AwQ=","spot":{"x":10,"y":20.5}}`, secret).
		In(nil, Spot{10, 20.5}).Agree([]byte{1, 2}, []byte{3, 4})
	if err != nil || len(got) != 32 {
		t.Fatalf("in a window: %v %v", got, err)
	}
	const ask = `{"key":null,"peer":null}`
	for code, want := range map[string]error{"cancelled": ErrCancelled, "interrupted": ErrInterrupted, "stale": vault.ErrQuickStale} {
		if _, err := fake(t, "agree", ask, `{"error":"`+code+`"}`).Agree(nil, nil); !errors.Is(err, want) {
			t.Errorf("%s: %v", code, err)
		}
	}
	if errors.Is(ErrCancelled, ErrInterrupted) || !errors.Is(ErrInterrupted, ErrCancelled) {
		t.Error("an interruption counts as cancelled, but not the other way round")
	}
	for _, out := range []string{"", "nonsense", `{}`, `{"secret":"AQI="}`} {
		if _, err := fake(t, "agree", ask, out).Agree(nil, nil); err == nil || !strings.Contains(err.Error(), "did not work") {
			t.Errorf("%q: %v", out, err)
		}
	}
}
