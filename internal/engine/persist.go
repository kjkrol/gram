package engine

import (
	"bytes"
	"encoding/binary"
	"encoding/gob"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/kjkrol/goke/v3"
)

func listSaves(basePath string) ([]string, error) {
	var labels []string
	if _, err := os.Stat(filePath(basePath, "")); err == nil {
		labels = append(labels, "")
	}

	matches, err := filepath.Glob(basePath + ".game.*.save")
	if err != nil {
		return nil, err
	}
	prefix, suffix := basePath+".game.", ".save"
	var named []string
	for _, m := range matches {
		named = append(named, strings.TrimSuffix(strings.TrimPrefix(m, prefix), suffix))
	}
	sort.Strings(named)

	return append(labels, named...), nil
}

func save(ecs *goke.ECS, basePath, label string, groups map[string][]any) error {
	ecs.Pause()
	defer ecs.Resume()

	tmp, err := os.CreateTemp("", "gram-ecs-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	tmp.Close()
	defer os.Remove(tmpPath)

	if err := ecs.Save(tmpPath); err != nil {
		return err
	}

	out, err := os.Create(filePath(basePath, label))
	if err != nil {
		return err
	}
	defer out.Close()

	if err := saveResources(out, groups); err != nil {
		return err
	}

	ecsData, err := os.Open(tmpPath)
	if err != nil {
		return err
	}
	defer ecsData.Close()
	_, err = io.Copy(out, ecsData)
	return err
}

func load(
	ecs *goke.ECS,
	basePath, label string,
	comps []goke.CompToken,
	groups map[string][]any,
) (map[string][]byte, error) {
	in, err := os.Open(filePath(basePath, label))
	if err != nil {
		return nil, err
	}
	defer in.Close()

	encoded, err := loadResources(in, groups)
	if err != nil {
		return nil, err
	}

	tmp, err := os.CreateTemp("", "gram-ecs-*.tmp")
	if err != nil {
		return nil, err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if _, err := io.Copy(tmp, in); err != nil {
		tmp.Close()
		return nil, err
	}
	if err := tmp.Close(); err != nil {
		return nil, err
	}

	if err := ecs.Load(tmpPath, comps...); err != nil {
		return nil, worded(err)
	}
	return encoded, nil
}

// refusal is goke's refusal of a save in the player's words, the refusal beneath them.
type refusal struct {
	words string
	err   error
}

func (r *refusal) Error() string { return r.words }
func (r *refusal) Unwrap() error { return r.err }

// worded words goke's refusal of a save of another format, or of one holding a component in
// another layout than its type has now, for the player; any other error stays as it is.
func worded(err error) error {
	var format *goke.FormatError
	if errors.As(err, &format) {
		if format.Version > format.Supported {
			return &refusal{fmt.Sprintf("gram: the game was saved in a newer format (%d, %d "+
				"now): it is played by the version that saved it",
				format.Version, format.Supported), err}
		}
		return &refusal{fmt.Sprintf("gram: the game was saved in an older format (%d, %d now) "+
			"that cannot be checked against the game's components: a game saved before is "+
			"played from its start", format.Version, format.Supported), err}
	}
	var layout *goke.LayoutError
	if errors.As(err, &layout) {
		return &refusal{fmt.Sprintf("gram: the game was saved when component %s held %s where "+
			"it holds %s now: a game saved before is played from its start", layout.Component,
			orNothing(layout.Saved), orNothing(layout.Now)), err}
	}
	return err
}

func orNothing(s string) string {
	if s == "" {
		return "nothing"
	}
	return s
}

func filePath(basePath, label string) string {
	if label == "" {
		return basePath + ".game.save"
	}
	return basePath + ".game." + label + ".save"
}

func saveResources(w io.Writer, groups map[string][]any) error {
	encoded := make(map[string][]byte, len(groups))
	for name, targets := range groups {
		var buf bytes.Buffer
		enc := gob.NewEncoder(&buf)
		for _, t := range targets {
			if err := enc.Encode(t); err != nil {
				return fmt.Errorf("gram: encode resource %q: %w", name, err)
			}
		}
		encoded[name] = buf.Bytes()
	}

	var outer bytes.Buffer
	if err := gob.NewEncoder(&outer).Encode(encoded); err != nil {
		return err
	}
	if err := binary.Write(w, binary.BigEndian, uint32(outer.Len())); err != nil {
		return err
	}
	_, err := w.Write(outer.Bytes())
	return err
}

func loadResources(r io.Reader, groups map[string][]any) (map[string][]byte, error) {
	var n uint32
	if err := binary.Read(r, binary.BigEndian, &n); err != nil {
		return nil, err
	}
	data := make([]byte, n)
	if _, err := io.ReadFull(r, data); err != nil {
		return nil, err
	}

	var encoded map[string][]byte
	if err := gob.NewDecoder(bytes.NewReader(data)).Decode(&encoded); err != nil {
		return nil, err
	}

	for name, targets := range groups {
		if err := decodeGroup(encoded, name, targets); err != nil {
			return nil, err
		}
	}
	return encoded, nil
}

func decodeGroup(encoded map[string][]byte, name string, targets []any) error {
	blob, ok := encoded[name]
	if !ok {
		return nil
	}
	dec := gob.NewDecoder(bytes.NewReader(blob))
	for k, t := range targets {
		if err := dec.Decode(t); err != nil {
			// a save from before the later values were kept leaves them as they are
			if k > 0 && errors.Is(err, io.EOF) {
				return nil
			}
			return fmt.Errorf("gram: decode resource %q: %w", name, err)
		}
	}
	return nil
}
