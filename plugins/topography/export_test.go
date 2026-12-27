package topography

// SurfaceLooks is the second row of the looks of a mapped level's kinds of ground and those
// under it, a kind's detail none where detailed is false.
func (p *Plugin) SurfaceLooks(detailed bool) []byte {
	rows, _, _ := p.surfaceLooks(detailed)
	return rows
}
