package settings

import (
	"strings"
	"testing"
)

// TestProfileNormalize: a profile is trimmed, a name is required, and a
// command may not hold a control character.
func TestProfileNormalize(t *testing.T) {
	p, err := Profile{Name: "  my project  ", Dir: " /tmp/x ", Run: "npm run dev\r\n", Env: []string{"A=1", "  ", "B=2"}}.Normalize()
	if err != nil {
		t.Fatalf("normalize: %v", err)
	}
	if p.Name != "my project" || p.Dir != "/tmp/x" || p.Run != "npm run dev" {
		t.Fatalf("trimmed %+v", p)
	}
	if len(p.Env) != 2 || p.Env[0] != "A=1" || p.Env[1] != "B=2" {
		t.Fatalf("env %q", p.Env)
	}

	if _, err := (Profile{Name: "   "}).Normalize(); err != ErrProfileName {
		t.Fatalf("no name: %v", err)
	}
	if _, err := (Profile{Name: "x", Run: "a\x00b"}).Normalize(); err == nil {
		t.Fatal("a control character was accepted")
	}
	if _, err := (Profile{Name: "x", Run: "a\tb"}).Normalize(); err != nil {
		t.Fatalf("a tab was refused: %v", err)
	}
	if _, err := (Profile{Name: "x", Env: []string{"NOEQUALS"}}).Normalize(); err == nil {
		t.Fatal("an env entry without = was accepted")
	}
	if _, err := (Profile{Name: strings.Repeat("x", MaxProfileName+1)}).Normalize(); err == nil {
		t.Fatal("an over-long name was accepted")
	}
}

// TestProfileByID: a profile is found by its ID, and a missing one is not.
func TestProfileByID(t *testing.T) {
	s := Settings{Profiles: []Profile{{ID: "a", Name: "A"}, {ID: "b", Name: "B"}}}
	if p, ok := s.ProfileByID("b"); !ok || p.Name != "B" {
		t.Fatalf("found %+v %v", p, ok)
	}
	if _, ok := s.ProfileByID("zz"); ok {
		t.Fatal("found a profile that is not there")
	}
}
