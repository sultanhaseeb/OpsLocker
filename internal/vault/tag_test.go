package vault

import (
	"slices"
	"strings"
	"testing"
)

func TestTags(t *testing.T) {
	v := fresh(t)
	save := func(it Item) Item {
		t.Helper()
		out, err := v.Save(it, nil)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	a := save(Item{Kind: "login", Name: "ArgoCD", Tags: []string{" Zurich ", "ArgoCD", "argocd"}})
	if !slices.Equal(a.Tags, []string{"Zurich", "ArgoCD"}) {
		t.Fatalf("%q", a.Tags)
	}
	b := save(Item{Kind: "login", Name: "ArgoCD", Tags: []string{"singapore", "ARGOCD"}})
	if !slices.Equal(b.Tags, []string{"singapore", "ArgoCD"}) {
		t.Fatalf("a second spelling of one tag: %q", b.Tags)
	}
	b.Tags = []string{"Singapore"} // no other item has it, so its spelling can change
	if b = save(b); !slices.Equal(b.Tags, []string{"Singapore"}) {
		t.Fatalf("%q", b.Tags)
	}
	many := strings.Split("a b c d e f g h i j k l m", " ")
	for _, bad := range [][]string{{""}, {"a\nb"}, {strings.Repeat("x", 25)}, many} {
		if _, err := v.Save(Item{Kind: "login", Name: "x", Tags: bad}, nil); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	if err := v.ChangePassword(pw, "another long password"); err != nil {
		t.Fatal(err)
	}
	v.Lock()
	if err := v.Unlock("another long password"); err != nil {
		t.Fatal(err)
	}
	if got, _ := v.Item(a.ID); !slices.Equal(got.Tags, a.Tags) {
		t.Fatalf("%q", got.Tags)
	}
}
