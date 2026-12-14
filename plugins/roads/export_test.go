package roads

import "github.com/kjkrol/gram/plugins/roads/site"

// Router routes a road's legs one by one, as site's Planner does.
type Router = router

// PlanWith has p route the legs of its roads with routers route makes, one for each levelling
// switched to, and plan them with plan, in place of package site's.
func (p *Plugin) PlanWith(route func(levelling bool) Router, plan planning) {
	p.newRouter = func(_ site.Ground, _ site.Rules, _, levelling bool) router {
		return route(levelling)
	}
	p.plan = plan
}

// Ground is the board as p plans its roads over it now.
func (p *Plugin) Ground() site.Ground { return p.readied() }

// Says is what the window and the reason say now: the window's title, its estimate and the
// reason, each empty where nothing is said.
func (p *Plugin) Says() (ask, estimate, reason string) {
	ask, _ = text{p: p, say: p.askText}.Text(0, false)
	estimate, _ = text{p: p, say: estimateText}.Text(0, false)
	reason, _ = text{p: p, say: reasonText}.Text(0, false)
	return ask, estimate, reason
}

// BakedAhead reports whether the ground of the road in hand is baked, to be drawn at once when
// it is built.
func (p *Plugin) BakedAhead() bool {
	d := p.mapped
	return d.wanted != nil && d.ready.of(d.wanted.edit, d.wanted.base)
}

// Waiting reports whether roads built or razed wait for their ground to be baked anew.
func (p *Plugin) Waiting() bool { return p.mapped.waiting }

// Bends is what the window of a road laid out says now: its title and its estimate, each empty
// where nothing is said.
func (p *Plugin) Bends() (title, estimate string) {
	title, _ = text{p: p, say: p.bendingText}.Text(0, false)
	estimate, _ = text{p: p, say: bentText}.Text(0, false)
	return title, estimate
}

// BandWords is how many words of triangles the network's roads over a board of squares or hexes
// are drawn in, as published last.
func (p *Plugin) BandWords() int {
	p.lattice.bands.Publish()
	return len(p.lattice.bands.drawn.Back().words)
}
