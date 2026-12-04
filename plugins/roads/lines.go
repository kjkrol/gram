package roads

import (
	"fmt"
	"maps"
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

// laying reports whether a hand lays a road and is not asked about it
func laying(h *hand) bool { return !h.razing && !h.asked }

func (p *Plugin) aimLine(h *hand, at geom.Vec) {
	if h.razing {
		h.razing, h.razed = false, mapfile.Road{}
		p.replanLine(h)
	}
	if h.asked || len(h.line) == 0 {
		return
	}
	to, _ := p.mapped.snapped(at)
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
	pt, _ := p.mapped.snapped(at)
	if n := len(h.line); n > 0 && dist(pt, h.line[n-1]) < snapEnd {
		h.line = h.line[:n-1]
	} else {
		h.line = append(h.line, pt)
	}
	h.aimed = false
	p.replanLine(h)
	h.asked = h.planned && len(h.line) > 1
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
	h.refused, h.stale = "", true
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
		line := h.line
		if h.aimed {
			line = append(slices.Clone(line), h.aimAt)
		}
		h.drawn = line
		if len(line) < 2 {
			h.asked = false
			return
		}
		e, err = p.mapped.estimate(line, p.highwayOf(h), h.level)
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
			level: h.level}
	}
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
