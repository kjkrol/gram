package topography

// SurfaceLooks is the second row of the looks of a mapped level's kinds of ground, a kind's
// detail none where detailed is false.
func (p *Plugin) SurfaceLooks(detailed bool) []byte { return p.surfaceLooks(detailed) }
