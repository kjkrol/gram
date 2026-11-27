package engine

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/kjkrol/goke/v3"
)

type stateA struct{ N int }
type stateB struct{ S string }

func TestSaveLoad_RoundTrip(t *testing.T) {
	basePath := t.TempDir() + "/save"

	ecs := goke.New()
	a := &stateA{N: 42}
	b := &stateB{S: "hello"}

	if err := save(ecs, basePath, "", map[string][]any{"a": {a}, "b": {b}}); err != nil {
		t.Fatalf("Save: %v", err)
	}

	wantPath := basePath + ".game.save"
	if _, err := os.Stat(wantPath); err != nil {
		t.Fatalf("expected %s to exist: %v", wantPath, err)
	}
	if tmps, _ := filepath.Glob(filepath.Join(os.TempDir(), "gram-ecs-*.tmp")); len(tmps) != 0 {
		t.Errorf("expected no leftover temp files after Save, got %v", tmps)
	}

	ecs2 := goke.New()
	a2 := &stateA{}
	b2 := &stateB{}
	if _, err := load(ecs2, basePath, "", nil, map[string][]any{"a": {a2}, "b": {b2}}); err != nil {
		t.Fatalf("Load: %v", err)
	}
	if tmps, _ := filepath.Glob(filepath.Join(os.TempDir(), "gram-ecs-*.tmp")); len(tmps) != 0 {
		t.Errorf("expected no leftover temp files after Load, got %v", tmps)
	}

	if a2.N != 42 {
		t.Errorf("a2.N = %d, want 42", a2.N)
	}
	if b2.S != "hello" {
		t.Errorf("b2.S = %q, want %q", b2.S, "hello")
	}
}

func TestSaveLoad_ToleratesResourceAddedAfterSave(t *testing.T) {
	basePath := t.TempDir() + "/save"

	ecs := goke.New()
	if err := save(ecs, basePath, "", map[string][]any{"a": {&stateA{N: 42}}}); err != nil {
		t.Fatalf("Save: %v", err)
	}

	ecs2 := goke.New()
	a2 := &stateA{}
	c2 := &stateB{S: "default"}
	if _, err := load(ecs2, basePath, "", nil, map[string][]any{"a": {a2}, "c": {c2}}); err != nil {
		t.Fatalf("Load: %v", err)
	}

	if a2.N != 42 {
		t.Errorf("a2.N = %d, want 42 (present in the save)", a2.N)
	}
	if c2.S != "default" {
		t.Errorf("c2.S = %q, want unchanged %q (absent from the save)", c2.S, "default")
	}
}

func TestListSaves_QuicksaveAndNamed(t *testing.T) {
	basePath := t.TempDir() + "/save"
	ecs := goke.New()

	if err := save(ecs, basePath, "", map[string][]any{"a": {&stateA{N: 1}}}); err != nil {
		t.Fatalf("Save(quicksave): %v", err)
	}
	if err := save(ecs, basePath, "checkpoint",
		map[string][]any{"a": {&stateA{N: 2}}}); err != nil {
		t.Fatalf("Save(checkpoint): %v", err)
	}

	labels, err := listSaves(basePath)
	if err != nil {
		t.Fatalf("ListSaves: %v", err)
	}
	want := []string{"", "checkpoint"}
	if len(labels) != len(want) {
		t.Fatalf("ListSaves() = %v, want %v", labels, want)
	}
	for i := range want {
		if labels[i] != want[i] {
			t.Errorf("ListSaves()[%d] = %q, want %q", i, labels[i], want[i])
		}
	}
}

func TestLoad_ASaveFromBeforeALaterValueWasKeptLeavesIt(t *testing.T) {
	basePath := t.TempDir() + "/save"
	if err := save(goke.New(), basePath, "", map[string][]any{"a": {&stateA{N: 42}}}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	a, b := &stateA{}, &stateB{S: "start"}
	if _, err := load(goke.New(), basePath, "", nil, map[string][]any{"a": {a, b}}); err != nil {
		t.Fatalf("Load: %v", err)
	}
	if a.N != 42 || b.S != "start" {
		t.Errorf("loaded a %+v and b %+v, want a as saved and b as it started", a, b)
	}
}

func TestWorded_TheRefusalsGokeGivesAndNothingElse(t *testing.T) {
	cases := []struct {
		err   error
		words string
	}{
		{
			&goke.FormatError{Version: 3, Supported: 2},
			"gram: the game was saved in a newer format (3, 2 now): it is played by the version " +
				"that saved it",
		},
		{
			&goke.LayoutError{Component: "a.T", Field: "Z", Now: "Z float32"},
			"gram: the game was saved when component a.T held nothing where it holds Z float32 " +
				"now: a game saved before is played from its start",
		},
		{
			&goke.LayoutError{Component: "a.T", Field: "Z", Saved: "Z float32"},
			"gram: the game was saved when component a.T held Z float32 where it holds nothing " +
				"now: a game saved before is played from its start",
		},
		{errors.New("goke: Load: a disk failed"), "goke: Load: a disk failed"},
	}
	for _, c := range cases {
		got := worded(c.err)
		if got.Error() != c.words {
			t.Errorf("%v worded as\n%q, want\n%q", c.err, got, c.words)
		}
		if !errors.Is(got, c.err) {
			t.Errorf("%v lost beneath its words", c.err)
		}
	}
}
