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
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/roads/site"
	"github.com/kjkrol/uid"
)

// carryOutLines carries out the commands of the hands over a level whose roads lie as bands of
// their own: a road laid along a line through the points marked, or a road razed
func (p *Plugin) carryOutLines() {
	p.kinds.Drain(func(i command.Issued[Kind]) { p.choose(p.handOf(i.Issuer), i.Command.Name) })
	p.razes.Drain(func(i command.Issued[Raze]) { p.razeAt(p.handOf(i.Issuer), i.Command) })
	p.aims.Drain(func(i command.Issued[Aim]) { p.aimLine(p.handOf(i.Issuer), i.Command.At) })
	p.marks.Drain(func(i command.Issued[Mark]) { p.markLine(p.handOf(i.Issuer), i.Command.At) })
	p.dones.Drain(func(i command.Issued[Done]) {
		if h := p.handFor(i.Issuer); h != nil {
			p.done(h)
		}
	})
	p.pieces.Drain(func(command.Issued[Piece]) {})
	for _, h := range p.hands {
		if h.aimed && !h.asked && p.tick-h.aimTick > aimLapse {
			h.aimed = false
			p.replanLine(h)
		}
	}
}

// aimLapse is the ticks a point aimed at is kept with no aim after it: the cursor over a window
// or off the picture
const aimLapse = 3

// highways are the highways a road in hand may lay: the Config's Kinds of the level's table, or
// all of the table's by name, a square among them where it has a pedestrian section
func (p *Plugin) highways() []string {
	var out []string
	for _, name := range p.cfg.Kinds {
		if _, ok := p.net.table.Sections[sectionOf(name)]; ok {
			out = append(out, name)
		}
	}
	if len(out) == 0 {
		out = slices.Sorted(maps.Keys(p.net.table.Sections))
		if _, ok := p.net.table.Sections[pedestrian]; ok {
			out = append(out, site.AsSquare)
		}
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
	if classOf(p.highwayOf(h)) != classOf(name) {
		h.line, h.aimed = h.line[:0], false
	}
	h.highway = name
	p.replanLine(h)
}

// onLevel has a hand lay on a level, the tool it is held with's: what it had marked on another
// is let go
func (p *Plugin) onLevel(h *hand, level int) {
	if p.net == nil || h.level == level || h.asked {
		return
	}
	h.level, h.line, h.aimed = level, h.line[:0], false
	if !h.razing {
		p.replanLine(h)
	}
}

// classOf is how what a highway lays is marked: a road by its ends and the points it bends
// through, a footway and steps alike among what is walked, an outline by its corners, a
// crossing by one point
func classOf(highway string) int {
	switch {
	case outlined(highway):
		return 2
	case highway == site.AsCrossing:
		return 3
	case walked(highway):
		return 1
	}
	return 0
}

// snap is where a point marked of what a highway lays lies among the roads and what is walked
func (p *Plugin) snap(highway string, at geom.Vec) geom.Vec {
	switch {
	case highway == pedestrian:
		return p.net.snappedStreet(at)
	case walked(highway):
		return p.net.snappedWalk(at)
	}
	pt, _ := p.net.snapped(at)
	return pt
}

// nounOf is what a highway lays, in a word
func nounOf(highway string) string {
	switch highway {
	case site.AsSquare, site.AsFootway, site.AsCrossing:
		return highway
	case site.AsSteps:
		return "flight of steps"
	case site.AsParking:
		return "car park"
	}
	return "road"
}

// nounOn is what a highway lays on a level, in a word
func nounOn(highway string, level int) string {
	switch {
	case classOf(highway) != 0 || level == 0:
		return nounOf(highway)
	case level > 0:
		return "bridge"
	}
	return "tunnel"
}

// onOneCell reports whether both ends of a line lie on one cell of the board: a deck there
// has no cell beside its own to be stepped onto from
func (p *Plugin) onOneCell(line []geom.Vec) bool {
	brd := p.board.Read(0).Board()
	from, ok := brd.CellAt(line[0])
	to, also := brd.CellAt(line[len(line)-1])
	return ok && also && from == to
}

// stoodOn reports whether anyone stands on a storey of a road off the ground, half wide either
// side of its line
func (p *Plugin) stoodOn(line []geom.Vec, half float32) bool {
	m, ok := p.board.Read(0).Board().Mapped()
	if !ok {
		return false
	}
	stood := false
	on := func(c cell.ID, level uint8, _, _ float32) bool {
		p.board.Read(0).Occupancy().Holders(c,
			func(_ uid.UID64, _ cell.Domain, at cell.Level) {
				stood = stood || at == cell.Level(level)
			})
		return !stood
	}
	for k := 0; k+1 < len(line) && !stood; k++ {
		length := dist(line[k], line[k+1])
		if length == 0 {
			continue
		}
		wx, wy := (line[k+1].X-line[k].X)/length, (line[k+1].Y-line[k].Y)/length
		for s := float32(0); s <= length && !stood; s += stoodStep {
			for off := -half; off <= half && !stood; off += stoodStep {
				m.StoreysOn(geom.NewVec(line[k].X+wx*s-wy*off, line[k].Y+wy*s+wx*off), on)
			}
		}
	}
	return stood
}

// stoodStep is how far apart along and across a road off the ground those standing on it are
// looked for, metres
const stoodStep = 2

// laying reports whether a hand lays a road and is not asked about it
func laying(h *hand) bool { return !h.razing && !h.asked }

// aimLine aims a hand's road at a point: its end till the end is marked, then a point its curve
// would run through, none over a point marked; an outline's next corner
func (p *Plugin) aimLine(h *hand, at geom.Vec) {
	if h.razing {
		h.razing, h.razed = false, mapfile.Road{}
		p.replanLine(h)
	}
	highway := p.highwayOf(h)
	if h.asked || len(h.line) == 0 || highway == site.AsCrossing {
		return
	}
	h.aimTick = p.tick
	to := at
	switch {
	case len(h.line) == 1 || outlined(highway) && markedAt(h.line, at) < 0:
		to = p.snap(highway, at)
	case markedAt(h.line, at) >= 0:
		if h.aimed {
			h.aimed = false
			p.replanLine(h)
		}
		return
	}
	if h.aimed && dist(to, h.aimAt) < 0.5 {
		return
	}
	h.aimAt, h.aimed = to, true
	p.replanLine(h)
}

// markLine marks a point of a hand's road: its start, its end, then every next one a point its
// curve runs through, put among them where the road runs nearest it; a point marked again is
// taken back, the end once no point of the curve is left, the start before the end is marked.
// An outline's point is its next corner, a crossing's where it lies across its road, asked
// about at once.
func (p *Plugin) markLine(h *hand, at geom.Vec) {
	if h.asked {
		return
	}
	h.razing = false
	highway := p.highwayOf(h)
	switch n := len(h.line); {
	case highway == site.AsCrossing:
		line, ok := p.net.crossingAt(at)
		h.line, h.aimed = line, false
		p.replanLine(h)
		h.asked = h.planned
		if !ok {
			h.fail(fmt.Errorf("the crossing lies on no road of the ground"))
		}
		return
	case outlined(highway):
		if k := markedAt(h.line, at); k >= 0 {
			h.line = slices.Delete(h.line, k, k+1)
		} else {
			h.line = append(h.line, p.snap(highway, at))
		}
	case n < 2:
		pt := p.snap(highway, at)
		if n == 1 && dist(pt, h.line[0]) < snapEnd {
			h.line = h.line[:0]
		} else {
			h.line = append(h.line, pt)
		}
	default:
		switch k := markedAt(h.line, at); {
		case k < 0:
			h.line = slices.Insert(h.line, throughAt(h.line, at), at)
		case k > 0 && k < n-1:
			h.line = slices.Delete(h.line, k, k+1)
		case k == 1 && n == 2:
			h.line = h.line[:1]
		}
	}
	h.aimed = false
	p.replanLine(h)
}

// done asks a hand whose ends are marked whether to build its road as its points lay it out,
// the point it was aimed at let go
func (p *Plugin) done(h *hand) {
	if !laidOut(h) {
		return
	}
	if h.aimed {
		h.aimed = false
		p.replanLine(h)
	}
	h.asked = h.planned
}

// marks are the points a hand's road runs through: those marked, and the point aimed at, its
// end till the end is marked, then one more its curve runs through; an outline's next corner
func (h *hand) marks(outline bool) []geom.Vec {
	switch {
	case !h.aimed:
		return h.line
	case len(h.line) < 2 || outline:
		return append(slices.Clone(h.line), h.aimAt)
	}
	return slices.Insert(slices.Clone(h.line), throughAt(h.line, h.aimAt), h.aimAt)
}

// markedAt is the point of marks a point lies on, the nearest within a road end's reach; -1 for
// none
func markedAt(marks []geom.Vec, at geom.Vec) int {
	best, nearest := -1, float32(snapEnd)
	for k, m := range marks {
		if l := dist(at, m); l < nearest {
			best, nearest = k, l
		}
	}
	return best
}

// throughAt is where among marks a point the road's curve runs through goes: after every point
// the curve passes before it comes nearest the point, never before the start or past the end
func throughAt(marks []geom.Vec, at geom.Vec) int {
	c := curveOf(marks)
	best, nearest := 0, float32(math.MaxFloat32)
	for k := 0; k+1 < len(c.line); k++ {
		if l := dist(at, closest(at, c.line[k], c.line[k+1])); l < nearest {
			best, nearest = k, l
		}
	}
	i := 1
	for i < len(marks)-1 && c.marks[i] <= best {
		i++
	}
	return i
}

func (p *Plugin) razeAt(h *hand, cmd Raze) {
	if h.asked {
		return
	}
	r, ok := p.net.lyingAt(cmd.At)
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
	highway := p.highwayOf(h)
	switch {
	case h.razing:
		if len(h.razed.Path) < 2 {
			h.asked = false
			return
		}
		e = site.Estimate{Line: h.razed.Path, Highway: h.razed.Highway,
			Level: levelOf(h.razed.Tags), Razes: true,
			Length: lengthOf(shown(h.razed.Path, h.razed.Highway))}
		if outlined(e.Highway) {
			e.Area = areaOf(e.Line)
		}
		if e.Level != 0 && p.stoodOn(e.Line, p.net.wide(e.Highway, h.razed.Tags)) {
			highway, err = e.Highway, fmt.Errorf("is razed once nobody stands on it")
		}
	case h.level != 0 && classOf(highway) != 0:
		err = fmt.Errorf("lies on the ground alone")
	case outlined(highway):
		ring := h.marks(true)
		h.drawn = shown(ring, highway)
		if len(ring) < 3 {
			h.asked = false
			return
		}
		if e, err = p.net.estimateArea(ring, highway); err == nil {
			e.Over = p.net.overRing(p.worldPlugin.Read(0).Outlines(), ring)
		}
	case highway == site.AsCrossing:
		h.drawn = h.line
		if len(h.line) < 2 {
			h.asked = false
			return
		}
		e, err = p.net.estimateCrossing(h.line)
	case walked(highway):
		c := curveOf(h.marks(false))
		h.drawn = c.line
		if len(c.line) < 2 {
			h.asked = false
			return
		}
		if e, err = p.net.estimateWalk(c.line, highway); err == nil {
			e.Over = p.net.over(p.worldPlugin.Read(0).Outlines(), c.line,
				p.net.wide(highway, nil))
		}
	default:
		c := curveOf(h.marks(false))
		h.drawn = c.line
		if len(c.line) < 2 {
			h.asked = false
			return
		}
		if least := p.net.least(highway, h.level); c.tightest < least {
			err = fmt.Errorf("bends %.0f m round, where a %s bends %.0f m round at the least",
				c.tightest, highway, least)
		} else {
			e, err = p.net.estimate(c.line, highway, h.level)
			switch {
			case h.level == 0:
				e.Over = p.net.over(p.worldPlugin.Read(0).Outlines(), c.line,
					p.net.wide(highway, nil))
			case err == nil && h.level > 0 && p.onOneCell(c.line):
				err = fmt.Errorf("would stand on one cell of the ground from end to end: " +
					"too short to be walked onto")
			}
		}
	}
	if err != nil {
		level := h.level
		if h.razing {
			level = levelOf(h.razed.Tags)
		}
		h.fail(fmt.Errorf("the %s %w", nounOn(highway, level), err))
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
			level: h.level}
	}
}

// planAhead is the road whose ground is baked before it is built or razed, so that it is drawn
// at once when it is: the last road ordered and not yet built, else what the hand changed last
// would build as its points lay it out or raze once asked, neither refused; nil none. Kept is
// true while that hand is aimed past its points: the road baked ahead stays the one before.
func (p *Plugin) planAhead() (plan *site.Edit, kept bool) {
	for i := len(p.Res.Orders) - 1; i >= 0; i-- {
		if e := p.Res.Orders[i].Estimate; e.Line != nil {
			return &site.Edit{Line: e.Line, Highway: e.Highway, Level: e.Level,
				Raze: e.Razes}, false
		}
	}
	var last *hand
	for _, h := range p.hands {
		if last == nil || h.changed >= last.changed {
			last = h
		}
	}
	switch {
	case last == nil:
		return nil, false
	case last.aimed:
		return nil, laidOut(last)
	case !last.planned || last.err != nil || last.refused != "" || last.razing && !last.asked:
		return nil, false
	}
	e := last.plan
	return &site.Edit{Line: e.Line, Highway: e.Highway, Level: e.Level, Raze: e.Razes}, false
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
	name, size := e.Highway, fmt.Sprintf("%.0f m", e.Length)
	if walked(e.Highway) {
		name = nounOf(e.Highway)
	}
	if outlined(e.Highway) {
		size = fmt.Sprintf("%.0f m²", e.Area)
	}
	if e.Level != 0 {
		name = nounOn(e.Highway, e.Level) + " of a " + e.Highway
	}
	switch {
	case e.Razes:
		fmt.Fprintf(&b, "The %s of %s is razed", name, size)
	default:
		fmt.Fprintf(&b, "A %s of %s", name, size)
		switch {
		case e.Level > 0:
			fmt.Fprintf(&b, ", its deck %.0f m over the ground at the most", e.Lift)
		case e.Level < 0:
			fmt.Fprintf(&b, ", %.0f m under the ground at the most", e.Drop)
		}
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

// curve is the line of a road through points: straight from the first to the second, through
// more a curve; where each point lies in it, and the least radius it bends round, metres
type curve struct {
	line     []geom.Vec
	marks    []int
	tightest float32
}

// bendStep is how far a curve's way turns from one of its points to the next at the most,
// radians: 4°, so no piece of its line turns more than 5° from the one before
const bendStep = math.Pi / 45

// followStep is how far apart a curve is followed between two points it runs through, metres
const followStep = 0.25

// curveOf is the line of a road through marks: straight between two, through more a centripetal
// Catmull–Rom curve, its ends' ways as though the marks ran on past them as far again; its
// points where its way has turned by bendStep since the last, and the marks
func curveOf(marks []geom.Vec) curve {
	c := curve{tightest: math.MaxFloat32}
	if len(marks) < 3 {
		c.line = slices.Clone(marks)
		for k := range marks {
			c.marks = append(c.marks, k)
		}
		return c
	}
	n := len(marks)
	at := func(k int) vec64 {
		switch {
		case k < 0:
			return v64(marks[0]).scale(2).sub(v64(marks[1]))
		case k >= n:
			return v64(marks[n-1]).scale(2).sub(v64(marks[n-2]))
		}
		return v64(marks[k])
	}
	c.line, c.marks = []geom.Vec{marks[0]}, []int{0}
	// the last two points the curve was followed through, the way from the one to the other,
	// how far the way turned since the last point kept, and whether it was followed at all
	before, last := at(0), at(0)
	way, turned, followed := 0.0, 0.0, false
	for k := 0; k+1 < n; k++ {
		a, b, cc, d := at(k-1), at(k), at(k+1), at(k+2)
		t1 := knot(a, b)
		t2 := t1 + knot(b, cc)
		t3 := t2 + knot(cc, d)
		steps := max(8, int(math.Ceil(b.sub(cc).length()/followStep)))
		for s := 1; s <= steps; s++ {
			p := cc
			if s < steps {
				p = spline(a, b, cc, d, t1, t2, t3, t1+(t2-t1)*float64(s)/float64(steps))
			}
			step := p.sub(last)
			w := math.Atan2(step.y, step.x)
			if followed {
				c.tightest = min(c.tightest, radius(before, last, p))
				turn := math.Abs(math.Remainder(w-way, 2*math.Pi))
				if turned+turn > bendStep && s > 1 {
					c.line = append(c.line, last.vec())
					turned = 0
				}
				turned += turn
			}
			before, last, way, followed = last, p, w, true
		}
		c.line = append(c.line, cc.vec())
		c.marks = append(c.marks, len(c.line)-1)
		turned = 0
	}
	return c
}

// knot is how far a centripetal Catmull–Rom curve's parameter runs from one point to the next
func knot(a, b vec64) float64 { return math.Sqrt(max(b.sub(a).length(), 1e-6)) }

// spline is the point at t of the centripetal Catmull–Rom curve from b (t1) to c (t2), a before
// it (0) and d after it (t3)
func spline(a, b, c, d vec64, t1, t2, t3, t float64) vec64 {
	lerp := func(p, q vec64, ta, tb float64) vec64 {
		return p.scale((tb - t) / (tb - ta)).add(q.scale((t - ta) / (tb - ta)))
	}
	a1, a2, a3 := lerp(a, b, 0, t1), lerp(b, c, t1, t2), lerp(c, d, t2, t3)
	b1, b2 := lerp(a1, a2, 0, t2), lerp(a2, a3, t1, t3)
	return lerp(b1, b2, t1, t2)
}

// radius is the radius of the circle through three points, metres; the most a float32 holds
// for three in a line
func radius(a, b, c vec64) float32 {
	ab, ac := b.sub(a), c.sub(a)
	cross := math.Abs(ab.x*ac.y - ab.y*ac.x)
	if cross == 0 {
		return math.MaxFloat32
	}
	r := ab.length() * c.sub(b).length() * ac.length() / (2 * cross)
	return float32(min(r, math.MaxFloat32))
}

// vec64 is a point a curve is worked out with
type vec64 struct{ x, y float64 }

func v64(v geom.Vec) vec64 { return vec64{float64(v.X), float64(v.Y)} }

func (a vec64) add(b vec64) vec64     { return vec64{a.x + b.x, a.y + b.y} }
func (a vec64) sub(b vec64) vec64     { return vec64{a.x - b.x, a.y - b.y} }
func (a vec64) scale(k float64) vec64 { return vec64{a.x * k, a.y * k} }
func (a vec64) length() float64       { return math.Hypot(a.x, a.y) }
func (a vec64) vec() geom.Vec         { return geom.NewVec(float32(a.x), float32(a.y)) }
