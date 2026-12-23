package vault

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEnvs(t *testing.T) {
	v := fresh(t)
	if e := v.Envs(); len(e) != 1 || e[0].Name != "Prod" {
		t.Fatalf("a new vault starts with %v", e)
	}
	qa, err := v.SaveEnv(Env{Name: " QA ", Color: "green"})
	if err != nil || qa.ID == "" || qa.Name != "QA" {
		t.Fatalf("%v %v", qa, err)
	}
	for _, bad := range []Env{{Name: "", Color: "red"}, {Name: "qa", Color: "red"}, {Name: "x", Color: "url(evil)"},
		{Name: "a\nb", Color: "red"}, {Name: "this name is far too long to show", Color: "red"}, {ID: "nope", Name: "x", Color: "red"}} {
		if _, err := v.SaveEnv(bad); err == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
	it, err := v.Save(Item{Kind: "server", Name: "a", Env: qa.ID}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v.Save(Item{Kind: "server", Name: "b", Env: "nope"}, nil); err == nil {
		t.Error("saved an item in an environment that does not exist")
	}
	if _, err := v.SaveEnv(Env{ID: qa.ID, Name: "Quality", Color: "blue"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := v.Item(it.ID); got.Env != qa.ID {
		t.Error("renaming moved the item")
	}
	if err := v.DeleteEnv(qa.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := v.Item(it.ID); got.Env != "" {
		t.Error("the item kept a deleted environment")
	}
	// Someone who deletes them all does not get the old three back.
	if err := v.DeleteEnv("prod"); err != nil {
		t.Fatal(err)
	}
	v.Lock()
	if len(v.Envs()) != 0 {
		t.Error("readable while locked")
	}
	if err := v.Unlock(pw); err != nil || len(v.Envs()) != 0 {
		t.Fatalf("%v %v", v.Envs(), err)
	}
}

func TestOldVaultKeepsItsEnvs(t *testing.T) {
	v := fresh(t)
	v.mu.Lock()
	v.body.Envs = nil // as an older version wrote it
	v.body.Items = []Item{{ID: "1", Name: "db", Env: "staging"}}
	err := v.write(v.body)
	v.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	v.Lock()
	if err := v.Unlock(pw); err != nil {
		t.Fatal(err)
	}
	it, _ := v.Item("1")
	if len(v.Envs()) != 3 || it.Env != "staging" {
		t.Fatalf("%v %v", v.Envs(), it)
	}
	it.Name = "db2"
	if _, err := v.Save(it, nil); err != nil {
		t.Fatal(err)
	}
}

func TestDestroy(t *testing.T) {
	v := fresh(t)
	add(t, v, "a", "x") // also makes a daily backup
	if err := v.CheckPassword("not the password"); err == nil {
		t.Error("accepted a wrong password")
	}
	if err := v.CheckPassword(pw); err != nil {
		t.Error(err)
	}
	other := filepath.Join(v.dir, "notes.txt")
	if err := os.WriteFile(other, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := v.Destroy(); err != nil {
		t.Fatal(err)
	}
	left, _ := os.ReadDir(v.dir)
	if len(left) != 1 || left[0].Name() != "notes.txt" {
		t.Fatalf("left %v", left)
	}
}
