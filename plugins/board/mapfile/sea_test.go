package mapfile_test

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kjkrol/gram/plugins/board/mapfile"
)

// seaLevel is a level of 384 m flat at zero whose sea's depths are told every 128 m in steps of
// half a metre: 0 m along the north edge, 10 m deeper a row south, 20 m deeper at the east edge
func seaLevel(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	img := image.NewGray(image.Rect(0, 0, 4, 4))
	for j := range 4 {
		for i := range 4 {
			img.SetGray(i, j, color.Gray{Y: uint8(20*j + (40*i)/3)})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{
		"sea.png": buf.Bytes(),
		"level.yaml": []byte("size: [384, 384]\n" +
			"sea: {file: sea.png, pixel: 128, step: 0.5}\n"),
	} {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestALevelTellsHowDeepItsSeaLiesEvenBetweenItsCorners(t *testing.T) {
	dir := seaLevel(t)
	whole, err := mapfile.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	if err := mapfile.Cut(os.DirFS(dir), "level.yaml", out,
		mapfile.Cutting{Tile: 128}); err != nil {
		t.Fatal(err)
	}
	tiled, err := mapfile.Load(os.DirFS(out), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	for name, l := range map[string]*mapfile.File{"whole": whole, "in tiles": tiled} {
		if l.Sea == nil {
			t.Fatalf("%s: no sea told", name)
		}
		for _, c := range []struct{ x, y, want float32 }{
			{0, 0, 0}, {128, 0, 6.5}, {0, 128, 10}, {384, 384, 50}, {64, 0, 3.25},
			{0, 64, 5}, {64, 64, 8.25}, {-50, 500, 30}, {384, 0, 20},
		} {
			if got := l.Sea.At(c.x, c.y); math.Abs(float64(got-c.want)) > 1e-4 {
				t.Errorf("%s: the sea at (%g, %g) %g m deep, want %g", name, c.x, c.y, got,
					c.want)
			}
		}
	}
	none, err := mapfile.Load(os.DirFS("testdata"), "level/level.yaml")
	if err != nil || none.Sea != nil {
		t.Errorf("a level telling no sea read %v, %v", none.Sea, err)
	}
}

func TestALevelKeepsItsSeaBesideItsManifestTouchingNothingElse(t *testing.T) {
	dir := t.TempDir()
	manifest := "# a comment kept\nsize: [384, 384]\nseed: 7\n"
	if err := os.WriteFile(filepath.Join(dir, "level.yaml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, step := range []float32{0.5, 0.25} {
		sea := &mapfile.Sea{Columns: 2, Rows: 3, Pixel: 384, Step: step,
			Values: []uint8{0, 10, 20, 30, 40, 250}}
		if err := mapfile.KeepSea(dir, "level.yaml", sea); err != nil {
			t.Fatal(err)
		}
		l, err := mapfile.Load(os.DirFS(dir), "level.yaml")
		if err != nil {
			t.Fatal(err)
		}
		if l.Sea == nil || l.Sea.Step != step || l.Sea.Pixel != 384 || l.Seed != 7 ||
			string(l.Sea.Values) != string(sea.Values) {
			t.Fatalf("kept %+v, read %+v (seed %d)", sea, l.Sea, l.Seed)
		}
	}
	raw, err := os.ReadFile(filepath.Join(dir, "level.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if text := string(raw); !strings.HasPrefix(text, "# a comment kept\nsize: [384, 384]\n") ||
		strings.Count(text, "sea:") != 1 {
		t.Errorf("the manifest kept as\n%s", text)
	}
	if err := mapfile.KeepSea(dir, "level.yaml", &mapfile.Sea{Columns: 2, Rows: 2, Pixel: 1,
		Step: 1, Values: []uint8{1}}); err == nil {
		t.Error("a sea of fewer values than its pixels kept")
	}
}
