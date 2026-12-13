package bridges

import (
	"errors"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/entity/kind"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/bridges/site"
)

// Write changes the bridges standing, on the game's goroutine.
type Write struct{ p *Plugin }

// Write changes the bridges standing, on the game's goroutine.
func (p *Plugin) Write() *Write { return &p.write }

// Spawn builds every bridge a level's file has, a line `{kind: <a kind of bridge>, from: [x, y],
// to: [x, y]}`, its deck at its first head's level. One the Rules refuse fails Populate with its
// line. On a board of a map's own cells a line `{kind: <a kind of bridge>, storeys: true}` lays
// the map's decks as pieces of that kind, a whole a complex.
func (w *Write) Spawn(level *board.Level) error {
	p := w.p
	heights := level.Heights()
	g := newGround(p.board.Read(0).Board(), heights, 0)
	gr := g.Grid()
	return board.Each(level, func(name string, r Row, at string) error {
		t := p.types.Named(name)
		if r.Storeys {
			return p.storeys(t)
		}
		way, spans, err := site.Line(gr, r.From, r.To, p.cfg.Rules.Longest)
		if err != nil {
			return err
		}
		b := site.Bridge{From: r.From, To: r.To, Way: way, Deck: g.level(r.From), Spans: spans}
		if level.Heights() != nil {
			b.Piers = site.Piers(gr, spans)
		}
		p.laid = append(p.laid, laid{t: t, plan: b, at: at, heights: heights})
		whole, pieces := p.parts(t, b, g)
		p.worldPlugin.Write().SeedWhole(whole, pieces...)
		return nil
	})
}

// storeys lays the decks of the map's storeys as pieces of t, the storeys whose ways run more
// under the ground than over it left to the underground
func (p *Plugin) storeys(t Type) error {
	pieces := board.StoreyPieces(p.board.Read(0).Board().Grid)
	if pieces == nil {
		return errors.New("bridges: storeys of a board of no map's own cells")
	}
	p.Res.Storeys = t.name
	for _, complex := range board.Complexes(decked(pieces)) {
		whole, parts := complexOf(t, complex)
		p.worldPlugin.Write().SeedWhole(whole, parts...)
	}
	return nil
}

// decked are the pieces of the storeys that are decks: their ways run more over the ground
func decked(pieces []board.StoreyPiece) []board.StoreyPiece {
	return slices.DeleteFunc(pieces, func(s board.StoreyPiece) bool { return s.Under })
}

// complexOf is a complex of a map's decks as a whole of t and its pieces
func complexOf(t Type, complex []board.StoreyPiece) (kind.Entry, []kind.Entry) {
	box := complex[0].Box
	var deck float32
	parts := make([]kind.Entry, 0, len(complex))
	for _, s := range complex {
		lo := geom.NewVec(min(box.TopLeft.X, s.Box.TopLeft.X),
			min(box.TopLeft.Y, s.Box.TopLeft.Y))
		hi := geom.NewVec(max(box.BottomRight.X, s.Box.BottomRight.X),
			max(box.BottomRight.Y, s.Box.BottomRight.Y))
		box = geom.NewAABB(lo, hi)
		deck = max(deck, s.Top)
		parts = append(parts, t.deck.Entry(deckRow{At: s.Cell, Links: s.Links,
			Height: s.Height, Dir: s.Dir, Storey: s.Storey, Width: s.Width}))
	}
	mid := (box.TopLeft.Y + box.BottomRight.Y) / 2
	whole := wholeRow{
		From:   geom.NewVec(box.TopLeft.X, mid),
		To:     geom.NewVec(box.BottomRight.X, mid),
		Dir:    geom.NewVec(1, 0),
		Deck:   deck,
		Across: box.BottomRight.Y - box.TopLeft.Y,
	}
	return t.whole.Entry(whole), parts
}
