package roads

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/ceremony/command"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/roads/site"
)

// carryOutLines carries out the commands of the hands over a level whose roads lie as bands of
// their own: a road laid along a line through the points marked, or a road razed
func (p *Plugin) carryOutLines() {
	p.kinds.Drain(func(i command.Issued[Kind]) { p.choose(p.handOf(i.Issuer), i.Command.Name) })
	p.curves.Drain(func(i command.Issued[Curved]) { p.curve(p.handOf(i.Issuer), i.Command.On) })
	p.razes.Drain(func(i command.Issued[Raze]) { p.razeAt(p.handOf(i.Issuer), i.Command) })
	p.aims.Drain(func(i command.Issued[Aim]) { p.aimLine(p.handOf(i.Issuer), i.Command.At) })
	p.marks.Drain(func(i command.Issued[Mark]) { p.markLine(p.handOf(i.Issuer), i.Command.At) })
	p.pieces.Drain(func(command.Issued[Piece]) {})
}

// highways are the highways a road in hand may lay: the Config's Kinds of the level's table, or
// all of the table's by name
func (p *Plugin) highways() []string {
	var out []string
	for _, name := range p.cfg.Kinds {
		if _, ok := p.mapped.table.Sections[name]; ok {
			out = append(out, name)
		}
	}
	if len(out) == 0 {
		out = slices.Sorted(maps.Keys(p.mapped.table.Sections))
	}
	return out
}

// highwayOf is the highway a hand lays: its own, the Config's Kind or the first it may lay
func (p *Plugin) highwayOf(h *hand) string {
	ways := p.highways()
	switch {
	case slices.Contains(ways, h.highway):
		return h.highway
	case slices.Contains(ways, p.cfg.Kind):
		return p.cfg.Kind
	case len(ways) > 0:
		return ways[0]
	}
	return ""
}

func (p *Plugin) choose(h *hand, name string) {
	if !slices.Contains(p.highways(), name) || h.asked || p.highwayOf(h) == name {
		return
	}
	h.highway = name
	p.replanLine(h)
}

func (p *Plugin) curve(h *hand, on bool) {
	if h.asked || h.curved == on {
		return
	}
	h.curved = on
	p.replanLine(h)
}

// laying reports whether a hand lays a road and is not asked about it
func laying(h *hand) bool { return !h.razing && !h.asked }

// cornered reports whether the next point a hand marks is a corner its curve rounds, which
// snaps to no road
func cornered(h *hand) bool { return h.curved && len(h.line)%2 == 1 }

// whole reports whether the points a hand marked end its road: two or more, or in curves a
// corner and an end after every point but the first
func whole(h *hand) bool {
	if h.curved {
		return len(h.line) >= 3 && len(h.line)%2 == 1
	}
	return len(h.line) > 1
}

func (p *Plugin) aimLine(h *hand, at geom.Vec) {
	if h.razing {
		h.razing, h.razed = false, mapfile.Road{}
		p.replanLine(h)
	}
	if h.asked || len(h.line) == 0 {
		return
	}
	to := at
	if !cornered(h) {
		to, _ = p.mapped.snapped(at)
	}
	if h.aimed && dist(to, h.aimAt) < 0.5 {
		return
	}
	h.aimAt, h.aimed = to, true
	p.replanLine(h)
}

func (p *Plugin) markLine(h *hand, at geom.Vec) {
	if h.asked {
		return
	}
	h.razing = false
	pt := at
	if !cornered(h) {
		pt, _ = p.mapped.snapped(at)
	}
	if n := len(h.line); n > 0 && dist(pt, h.line[n-1]) < snapEnd {
		h.line = h.line[:n-1]
	} else {
		h.line = append(h.line, pt)
	}
	h.aimed = false
	p.replanLine(h)
	h.asked = h.planned && whole(h)
}

func (p *Plugin) razeAt(h *hand, cmd Raze) {
	if h.asked {
		return
	}
	r, ok := p.mapped.roadAt(cmd.At)
	if h.razing && ok == (len(h.razed.Path) > 0) && slices.Equal(r.Path, h.razed.Path) &&
		!cmd.Pick {
		return
	}
	h.razing, h.razed, h.line, h.aimed = true, r, h.line[:0], false
	p.replanLine(h)
	h.asked = cmd.Pick && h.planned
}

// replanLine plans what a hand over a level whose roads lie as bands holds anew: the road
// razed, or the road through the points marked and on to where it is aimed
func (p *Plugin) replanLine(h *hand) {
	h.plan, h.planned, h.price, h.drawn = site.Estimate{}, false, 0, nil
	h.refused, h.stale, h.changed = "", true, p.tick
	h.fail(nil)
	var e site.Estimate
	var err error
	switch {
	case h.razing:
		if len(h.razed.Path) < 2 {
			h.asked = false
			return
		}
		e = site.Estimate{Line: h.razed.Path, Highway: h.razed.Highway,
			Level: levelOf(h.razed.Tags), Razes: true, Length: lengthOf(h.razed.Path)}
	default:
		marks := h.line
		if h.aimed {
			marks = append(slices.Clone(marks), h.aimAt)
		}
		line := lineOf(marks, h.curved)
		h.drawn = line
		if len(line) < 2 {
			h.asked = false
			return
		}
		if h.curved {
			err = p.mapped.bends(marks, p.highwayOf(h), h.level)
		}
		if err == nil {
			e, err = p.mapped.estimate(line, p.highwayOf(h), h.level)
		}
	}
	if err != nil {
		h.fail(fmt.Errorf("the road %w", err))
		h.asked = false
		return
	}
	h.plan, h.planned = e, true
	if p.cfg.Tariff != nil {
		h.price = p.cfg.Tariff(e)
	}
}

// buildLine has what a hand was asked about ordered, planned anew first: a plan the roads
// changed under is shown again and waits for a second Build
func (p *Plugin) buildLine(h *hand) {
	if h.refused != "" {
		return
	}
	shown := h.plan
	p.replanLine(h)
	switch {
	case !h.planned:
	case !sameLine(shown, h.plan):
		h.fail(errChanged)
	default:
		p.Res.Orders = append(p.Res.Orders,
			Order{Issuer: h.issuer, Estimate: h.plan, Price: h.price})
		*h = hand{issuer: h.issuer, way: -1, seen: h.seen, stale: true, highway: h.highway,
			level: h.level, curved: h.curved}
	}
}

// shownPlan is what is shown on the ground before it is built or razed: the last road ordered
// and not yet built, else what the hand changed last would build or raze, a road laid out and
// planned or one picked to raze and asked about, neither refused; nil none
func (p *Plugin) shownPlan() *site.Edit {
	for i := len(p.Res.Orders) - 1; i >= 0; i-- {
		if e := p.Res.Orders[i].Estimate; e.Line != nil {
			return &site.Edit{Line: e.Line, Highway: e.Highway, Level: e.Level, Raze: e.Razes}
		}
	}
	var last *hand
	for _, h := range p.hands {
		shown := h.planned && h.err == nil && h.refused == "" && (!h.razing || h.asked)
		if shown && (last == nil || h.changed >= last.changed) {
			last = h
		}
	}
	if last == nil {
		return nil
	}
	e := last.plan
	return &site.Edit{Line: e.Line, Highway: e.Highway, Level: e.Level, Raze: e.Razes}
}

// sameLine reports whether b is the plan a was: its line, what it lays or razes and its earth
func sameLine(a, b site.Estimate) bool {
	return slices.Equal(a.Line, b.Line) && a.Highway == b.Highway && a.Level == b.Level &&
		a.Razes == b.Razes && a.Cut == b.Cut && a.Fill == b.Fill
}

// layLine builds or razes the road o ordered over a level whose roads lie as bands, tells Built
// or Razed and keeps its receipt: the ground it reaches is baked anew from the next step on
func (p *Plugin) layLine(o Order, step time.Duration) {
	e := o.Estimate
	p.Res.Edits = append(p.Res.Edits, site.Edit{Line: e.Line, Highway: e.Highway,
		Level: e.Level, Raze: e.Razes})
	switch {
	case e.Razes && !p.razed.Empty():
		p.razed.Run(p.worldPlugin.Read(0).Tick(step),
			Razed{Self: p.Entity(), Estimate: e, Price: o.Price})
	case !e.Razes && !p.built.Empty():
		p.built.Run(p.worldPlugin.Read(0).Tick(step),
			Built{Self: p.Entity(), Estimate: e, Price: o.Price})
	}
	p.Res.Receipts = append(p.Res.Receipts, Receipt(o))
}

// lineWords are a hand's plan over a level whose roads lie as bands, in words
func (p *Plugin) lineWords(h *hand) string {
	e := h.plan
	var b strings.Builder
	switch {
	case e.Razes:
		fmt.Fprintf(&b, "The %s of %.0f m is razed", e.Highway, e.Length)
	default:
		fmt.Fprintf(&b, "A %s of %.0f m", e.Highway, e.Length)
		if e.Cut > 0 || e.Fill > 0 {
			fmt.Fprintf(&b, ", digging %.0f and raising %.0f m³ of earth", e.Cut, e.Fill)
		}
	}
	b.WriteString(".")
	if p.cfg.Tariff != nil {
		fmt.Fprintf(&b, " It costs %.0f.", h.price)
	}
	if h.refused != "" {
		fmt.Fprintf(&b, " Refused: %s.", strings.TrimSuffix(h.refused, "."))
	}
	return b.String()
}

// lineOf is the line of a road through the points marked: straight from point to point, or in
// curves, every second point a corner its curve rounds and a last corner aimed at straight
func lineOf(marks []geom.Vec, curved bool) []geom.Vec {
	if !curved || len(marks) < 3 {
		return slices.Clone(marks)
	}
	line := []geom.Vec{marks[0]}
	k := 1
	for ; k+1 < len(marks); k += 2 {
		line = append(line, bowed(marks[k-1], marks[k], marks[k+1])[1:]...)
	}
	if k < len(marks) {
		line = append(line, marks[k])
	}
	return line
}

// bendStep is how far a curve's way turns from one of its points to the next, radians: 4°, so
// no piece of its line turns more than 5° from the one before
const bendStep = math.Pi / 45

// bowed is the curve from one point to another rounding a corner, a Bézier curve of the second
// degree: its points where its way has turned by equal steps of at most bendStep
func bowed(from, corner, to geom.Vec) []geom.Vec {
	ax, ay := float64(corner.X-from.X), float64(corner.Y-from.Y)
	bx, by := float64(to.X-corner.X), float64(to.Y-corner.Y)
	a0 := math.Atan2(ay, ax)
	turn := math.Remainder(math.Atan2(by, bx)-a0, 2*math.Pi)
	if ax*ax+ay*ay == 0 || bx*bx+by*by == 0 || math.Abs(turn) < 1e-9 ||
		math.Abs(turn) > math.Pi-1e-6 {
		return []geom.Vec{from, to}
	}
	n := max(2, int(math.Ceil(math.Abs(turn)/bendStep)))
	line := make([]geom.Vec, 0, n+1)
	line = append(line, from)
	for k := 1; k < n; k++ {
		// where the way (1-t)·a + t·b points along phi
		phi := a0 + turn*float64(k)/float64(n)
		dx, dy := math.Cos(phi), math.Sin(phi)
		ca, cb := ax*dy-ay*dx, bx*dy-by*dx
		t := ca / (ca - cb)
		u := 1 - t
		line = append(line, geom.NewVec(
			float32(u*u*float64(from.X)+2*u*t*float64(corner.X)+t*t*float64(to.X)),
			float32(u*u*float64(from.Y)+2*u*t*float64(corner.Y)+t*t*float64(to.Y))))
	}
	return append(line, to)
}

// tightest is the least radius of the curve from one point to another rounding a corner,
// metres: where its way (1-t)·a + t·b is shortest, its curvature |a×b| / (2|way|³) the most
func tightest(from, corner, to geom.Vec) float32 {
	ax, ay := float64(corner.X-from.X), float64(corner.Y-from.Y)
	bx, by := float64(to.X-corner.X), float64(to.Y-corner.Y)
	cross := math.Abs(ax*by - ay*bx)
	switch {
	case cross == 0 && ax*bx+ay*by < 0:
		// the corner behind: the curve folds back on itself
		return 0
	case cross == 0:
		return math.MaxFloat32
	}
	dx, dy := ax-bx, ay-by
	t := 0.0
	if l := dx*dx + dy*dy; l > 0 {
		t = min(max((ax*dx+ay*dy)/l, 0), 1)
	}
	wx, wy := (1-t)*ax+t*bx, (1-t)*ay+t*by
	way := math.Sqrt(wx*wx + wy*wy)
	return float32(min(2*way*way*way/cross, math.MaxFloat32))
}
