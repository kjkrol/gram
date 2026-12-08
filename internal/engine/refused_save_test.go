package engine_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/game"
	"github.com/kjkrol/gram/internal/engine"
	"github.com/kjkrol/gram/plugin"
)

func TestGame_Load_RefusesASaveOfAnOlderFormatInTheGamesWords(t *testing.T) {
	// testdata/format1.save is TestGame_SaveLoad_RoundTrip's first game saved (eng.Save("")) by
	// gram 1583881a built with goke v3.6.2, the last goke writing saves of format 1
	fixture, err := os.ReadFile(filepath.Join("testdata", "format1.save"))
	if err != nil {
		t.Fatal(err)
	}
	props := game.Props{Saves: t.TempDir()}
	err = os.WriteFile(filepath.Join(props.Saves, "stage.game.save"), fixture, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	g := &saveLoadTestGame{
		tracked: []plugin.Serializable{&saveTestState{}, &saveTestResourceB{}},
	}
	eng := engine.NewEngine(oneStageGame{stage: g, props: props})
	if err := eng.Load("", ""); err != nil {
		t.Fatalf("Load: %v", err)
	}
	err = eng.Init()
	var format *goke.FormatError
	if !errors.As(err, &format) || *format != (goke.FormatError{Version: 1, Supported: 2}) {
		t.Fatalf("Init of a save of format 1: %v, want goke's FormatError of 1 against 2", err)
	}
	const words = "gram: the game was saved in an older format (1, 2 now) that cannot be " +
		"checked against the game's components: a game saved before is played from its start"
	if err.Error() != words {
		t.Errorf("refused in words\n%q, want\n%q", err, words)
	}
}

func saveNarrowMarks(t *testing.T, props game.Props) {
	type mark struct {
		Links  uint8
		Allows uint32
	}
	var marks goke.Comp[mark]
	g := &saveLoadTestGame{setup: func(si *goke.SysInit) {
		f := si.NewFactory(&marks)
		f.Create(2)
		for f.Next() {
			for i := range marks.Slice(&f.Cursor) {
				marks.Slice(&f.Cursor)[i] = mark{Links: 0x0f, Allows: 7}
			}
		}
	}}
	eng := engine.NewEngine(oneStageGame{stage: g, props: props})
	if err := eng.Init(); err != nil {
		t.Fatalf("Init: %v", err)
	}
	if err := eng.Save(""); err != nil {
		t.Fatalf("Save: %v", err)
	}
}

// Two types of one name: a component saved as the mark of saveNarrowMarks and loaded as this one,
// its links widened in a struct whose size stayed.
func TestGame_Load_RefusesAComponentOfAnotherLayoutByItsNameAndField(t *testing.T) {
	type mark struct {
		Links  uint32
		Allows uint32
	}
	props := game.Props{Saves: t.TempDir()}
	saveNarrowMarks(t, props)

	g := &saveLoadTestGame{comps: []goke.CompToken{goke.LoadComp[mark]()}}
	eng := engine.NewEngine(oneStageGame{stage: g, props: props})
	if err := eng.Load("", ""); err != nil {
		t.Fatalf("Load: %v", err)
	}
	err := eng.Init()
	var layout *goke.LayoutError
	if !errors.As(err, &layout) {
		t.Fatalf("Init of a mark saved narrower: %v, want goke's LayoutError", err)
	}
	want := goke.LayoutError{
		Component: "engine_test.mark",
		Field:     "Links",
		Saved:     "Links uint8",
		Now:       "Links uint32",
	}
	if *layout != want {
		t.Errorf("refused as %+v, want %+v", *layout, want)
	}
	const words = "gram: the game was saved when component engine_test.mark held Links uint8 " +
		"where it holds Links uint32 now: a game saved before is played from its start"
	if err.Error() != words {
		t.Errorf("refused in words\n%q, want\n%q", err, words)
	}
}
