package underground

import (
	"errors"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/entity/kind"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/underground/site"
)

// Write changes what lies under the ground, on the game's goroutine.
type Write struct{ p *Plugin }

// Write changes what lies under the ground, on the game's goroutine.
func (p *Plugin) Write() *Write { return &p.write }

// Spawn digs every structure a level's file has: a tunnel, a line `{kind: <a kind of tunnel>,
// from: [x, y], to: [x, y], via: [[x, y], ...]}`, and a chamber, a line `{kind: <a kind of
// chamber>, from: [x, y], to: [x, y], depth: <units>}`. One the Rules refuse fails with its
// line, here or in Populate; the chambers are dug first, so a tunnel opens into one wherever the
// file has it.
func (w *Write) Spawn(level *board.Level) error {
	p := w.p
	heights := level.Heights()
	g := newGround(p.board.Read(0).Board(), heights, 0)
	// the board's cells are laid after: what a head's ground takes is Populate's to hold
	g.unlaid = true
	rules := p.cfg.Rules
	rules.Reshape = 1e-3 * g.Grid().CellSpan()
	err := board.Each(level, func(name string, r RoomRow, at string) error {
		t := p.types.Named(name)
		g.allows = t.spec.Allows
		ch, err := site.Room(g, rules, t.spec.Clear, r.Depth, r.From, r.To)
		if err != nil {
			return err
		}
		l := laid{t: t, chamber: ch, depth: r.Depth, at: at, heights: heights}
		p.laid = append(p.laid, l)
		whole, pieces := p.chamber(t, ch, g)
		p.worldPlugin.Write().SeedWhole(whole, pieces...)
		l.note(g)
		return nil
	})
	if err != nil {
		return err
	}
	return board.Each(level, func(name string, r Row, at string) error {
		t := p.types.Named(name)
		if r.Storeys {
			return p.storeys(t)
		}
		g.allows = t.spec.Allows
		rules.Width = t.spec.Width
		tn, err := site.Plan(g, rules, t.spec.Clear, r.From, r.To, r.Via...)
		if err != nil {
			return err
		}
		l := laid{t: t, tunnel: tn, via: r.Via, at: at, heights: heights}
		p.laid = append(p.laid, l)
		whole, pieces := p.tunnel(t, tn, g)
		p.worldPlugin.Write().SeedWhole(whole, pieces...)
		l.note(g)
		return nil
	})
}

// storeys lays the tubes of the map's storeys as pieces of t, the storeys whose ways run more
// over the ground than under it left to the bridges
func (p *Plugin) storeys(t Type) error {
	pieces := board.StoreyPieces(p.board.Read(0).Board().Grid)
	if pieces == nil {
		return errors.New("underground: storeys of a board of no map's own cells")
	}
	p.Res.Storeys = t.name
	for _, complex := range board.Complexes(tubed(pieces)) {
		whole, parts := complexOf(t, complex)
		p.worldPlugin.Write().SeedWhole(whole, parts...)
	}
	return nil
}

// tubed are the pieces of the storeys that are tubes: their ways run more under the ground
func tubed(pieces []board.StoreyPiece) []board.StoreyPiece {
	return slices.DeleteFunc(pieces, func(s board.StoreyPiece) bool { return !s.Under })
}

// complexOf is a complex of a map's tubes as a whole of t and its pieces
func complexOf(t Type, complex []board.StoreyPiece) (kind.Entry, []kind.Entry) {
	lo, hi, floor := complex[0].Box.TopLeft, complex[0].Box.BottomRight, f32.Inf(1)
	parts := make([]kind.Entry, 0, len(complex))
	for _, s := range complex {
		lo = geom.NewVec(min(lo.X, s.Box.TopLeft.X), min(lo.Y, s.Box.TopLeft.Y))
		hi = geom.NewVec(max(hi.X, s.Box.BottomRight.X), max(hi.Y, s.Box.BottomRight.Y))
		floor = min(floor, s.Top)
		parts = append(parts, t.bore.Entry(boreRow{At: s.Cell, Links: s.Links,
			Height: s.Height, Storey: s.Storey, Width: s.Width}))
	}
	return t.whole.Entry(wholeRow{At: lo, Size: hi.Sub(lo), Floor: floor}), parts
}
