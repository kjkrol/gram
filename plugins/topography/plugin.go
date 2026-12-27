package topography

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"
	"time"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/ceremony/command"
	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/camera"
	"github.com/kjkrol/gram/control"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/plugin"
	"github.com/kjkrol/gram/plugins/atmosphere/air"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/board/ground"
	"github.com/kjkrol/gram/plugins/board/look"
	"github.com/kjkrol/gram/plugins/light"
	"github.com/kjkrol/gram/plugins/topography/internal/billboards"
	"github.com/kjkrol/gram/plugins/topography/internal/hexes"
	"github.com/kjkrol/gram/plugins/topography/internal/mesh"
	ipainter "github.com/kjkrol/gram/plugins/topography/internal/painter"
	irelief "github.com/kjkrol/gram/plugins/topography/internal/relief"
	"github.com/kjkrol/gram/plugins/topography/internal/terrain"
	"github.com/kjkrol/gram/plugins/topography/internal/water"
	"github.com/kjkrol/gram/plugins/topography/painter"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/gram/render"
)

// Atmosphere is the weather over the relief as the frame drawn reads it, what leans what sways,
// hazes the far off and casts the clouds' shadows: plugins/atmosphere's Read. Given none the
// relief stands in still, clear air. The light is the light plugin's; given none, light.White,
// which the relief hands the frame itself.
type Atmosphere interface {
	DrawnAir() air.Weather
}

// clear air seen as far as the world's scale lets one see
type stillSky struct{ sight float32 }

func (s stillSky) DrawnAir() air.Weather { return air.Weather{Sight: s.sight} }

// stillFrame hands the frame the default sun and the still air while no plugin gives them, giving
// way to what some other source has put on the frame, whichever composes first
type stillFrame struct{ p *Plugin }

func (s stillFrame) Compose(f *render.Frame, _ camera.Camera) {
	if _, still := s.p.sky.(stillSky); !still || f.Uniformed("LightWay") {
		return
	}
	if s.p.light == nil {
		light.White.Frame(f)
	}
	air.Weather{}.Frame(f, light.White, 0, 0)
}

// Config is the topography: Shaping zero is a quarter of a cell a step and any slope.
type Config struct {
	Shaping Shaping
	// Under is the roof over what of a level's ground lies under the ground, a road's floor in a
	// tunnel: the light that gets in by its Sky's share and its Lamp, its openings aside; zero, the
	// sky's light alone.
	Under light.Shelter
}

// Plugin is a map in relief over a board: the ground's heights, lit and shaded. It is the board's
// Map, the world's Ground and the cameras' Cage.
type Plugin struct {
	*world.Self

	Res Resources

	cfg         Config
	worldPlugin *world.Plugin
	cellBoxes   []geom.AABB
	boardPlugin *board.Plugin
	board       *board.BoardRead // the board's main read
	drawnBoard  board.Drawn      // the board as the frame drawn holds it
	light       *light.Plugin
	relief      *irelief.Relief
	painter     *ipainter.Painter
	sky         Atmosphere
	shaper      *shaper
	seeded      func(p geom.Vec) float32

	// nil off a square grid, where hexes draws the ground, or off a lattice, where meshes do
	ground *terrain.Renderer
	hexes  *hexes.Ground
	meshes *mesh.Renderer
	// a level's ground kept in tiles, nil off a level's meshes
	tiles *mesh.Ground
	// how each kind of a mapped level's ground looks, made once the board's atlas is, its
	// details laid as the painter's sheet was last baked (one more than its count; 0 none)
	kinds   *render.Image
	kindsAt uint64
	// whether one of those kinds takes a far picture (a mottle, a steep colour, the photograph)
	// and whether one lays a close tier
	far, close bool

	hazing  command.Queue[Haze]
	kept    *plugin.Kept[Settings]
	look    billboards.Look
	taking  []render.Taking // by cell, as the kinds last stood
	swaying []float32
	takesAt uint64
	// the relief and the settings as the frame drawn holds them
	drawn   render.Buffered[drawnTopography]
	swapped bool
	// the sectors the last frame drawn drew at each level, handed over as it is swapped
	levels [lod.Levels]int
	module *module
	read   Read
	reads  []*Read
	write  Write
}

var _ plugin.Plugin = (*Plugin)(nil)
var _ plugin.Populator = (*Plugin)(nil)
var _ plugin.CommandHandler = (*Plugin)(nil)
var _ plugin.Tunable = (*Plugin)(nil)
var _ plugin.Restorer = (*Plugin)(nil)
var _ board.Map = (*Plugin)(nil)
var _ plugin.Publisher = (*Plugin)(nil)

// drawnTopography is the relief and the settings a frame is drawn by
type drawnTopography struct {
	relief   irelief.Relief
	settings Settings
	grid     look.RenderState // the board's
	// where the floors sunk under the ground come out, as the board's passage last had them
	mouths   []terrain.Mouth
	mouthsAt uint64 // one more than that passage; 0 none
}

// Publish hands the frame drawn next the relief as it stands, its heights copied as they change,
// and the topography's settings.
func (p *Plugin) Publish() {
	b := p.drawn.Back()
	p.relief.CopyInto(&b.relief)
	b.settings = p.Res.Settings
	b.grid = look.RenderState{}
	if r := p.boardPlugin.Res.Render; r != nil {
		b.grid = *r
	}
	if v := p.board.Passage() + 1; b.mouthsAt != v {
		b.mouthsAt = v
		b.mouths = p.mouths(b.mouths[:0])
	}
}

// how far past its cell's middle the ground over a mouth is cut away, in the way to the middle
const mouthClimb = 1.2

// mouths appends to dst where the floors sunk under the board's cells come out, every link of a
// band running on to a neighbour no floor of its storey lies under, and the cells rooms stand on
func (p *Plugin) mouths(dst []terrain.Mouth) []terrain.Mouth {
	brd := p.board
	shape, ok := grid.ShapeOf(brd.Grid)
	l, lattice := brd.Lattice()
	if !ok || !lattice || shape.Hex || !brd.Dug() && !brd.Housed() {
		return dst
	}
	for y := range shape.Rows {
		for x := range shape.Cols {
			c := l.At(x, y)
			b := brd.Built(c)
			for s := range uint8(cell.Storeys) {
				f := b.Storey(s)
				if f.Room() && f.Standing && f.Width == 0 {
					_, level := brd.Map().Top(c)
					dst = append(dst, terrain.Mouth{X: int(x), Y: int(y), Clear: f.Clear,
						Floor: level + f.Height})
					continue
				}
				if !f.Dug() || f.Width <= 0 {
					continue
				}
				for way := range brd.Directions() {
					n, ok := brd.Toward(c, way)
					if !f.Links.Has(way) || !ok {
						continue
					}
					if nb := brd.Built(n); nb.Storey(s).Room() {
						continue
					}
					// a floor climbing in from its mouth has its roof higher past the cell's
					// middle than at the edge the cut is counted from
					_, level := brd.Map().Top(c)
					_, before := brd.Map().Top(n)
					climbs := max(level+f.Height-before, 0)
					dx, dy := l.Offset(way)
					dst = append(dst, terrain.Mouth{X: int(x), Y: int(y), Dx: int8(dx),
						Dy: int8(dy), Half: f.Width / 2, Clear: f.Clear + mouthClimb*climbs})
				}
			}
		}
	}
	return dst
}

// Swap has the relief and the settings published last drawn.
func (p *Plugin) Swap() {
	p.drawn.Swap()
	p.swapped = true
	switch {
	case p.ground != nil:
		p.levels = p.ground.Levels()
	case p.meshes != nil:
		p.levels = p.meshes.Levels()
	default:
		p.levels = p.hexes.Levels()
	}
}

// drawnRelief is the relief the frame drawn holds, the live one before any was published
func (p *Plugin) drawnRelief() *irelief.Relief {
	if !p.swapped {
		return p.relief
	}
	return &p.drawn.Front().relief
}

// drawnSettings are the settings the frame drawn holds
func (p *Plugin) drawnSettings() Settings {
	if !p.swapped {
		return p.Res.Settings
	}
	return p.drawn.Front().settings
}

// drawnGrid is the board's grid as the frame drawn holds it
func (p *Plugin) drawnGrid() look.RenderState {
	if !p.swapped {
		if r := p.boardPlugin.Res.Render; r != nil {
			return *r
		}
		return look.RenderState{}
	}
	return p.drawn.Front().grid
}

// drawnMap is the board's cells standing on the relief as the frame drawn holds them
type drawnMap struct{ p *Plugin }

func (m drawnMap) Look() look.Look         { return m.p.Look() }
func (m drawnMap) Heights() ground.Heights { return m.p.drawnRelief() }
func (m drawnMap) Dressing() look.Dressing { return m.p.painter }

func (m drawnMap) Top(c cell.ID) (corners [4]float32, level float32) {
	return m.p.drawnRelief().Top(c, m.p.drawnBoard.Kind(c).Height)
}

// DrawnHeights is the ground's height as the frame drawn holds it (board.Read.DrawnHeights).
func (p *Plugin) DrawnHeights() ground.Heights { return drawnHeights{p} }

// drawnHeights is the frame's relief, for what draws on it
type drawnHeights struct{ p *Plugin }

func (h drawnHeights) At(at geom.Vec) float32 { return h.p.drawnRelief().At(at) }
func (h drawnHeights) Step() float32          { return h.p.drawnRelief().Step() }

// drawnGround is the relief the terrain draws, the frame's
type drawnGround struct{ p *Plugin }

func (g drawnGround) Lattice() (cols, rows int, cell float32, heights []float32, ok bool) {
	return g.p.drawnRelief().Lattice()
}

func (g drawnGround) Version() uint64 { return g.p.drawnRelief().Version() }

// lightRelief is the relief as the light takes it: its heights as they stand, for the shade it
// bakes as it publishes, and the ground the frame drawn holds, under the shadows cast in it
type lightRelief struct{ p *Plugin }

func (r lightRelief) Lattice() (cols, rows int, cell float32, heights []float32, ok bool) {
	if r.p.tiles != nil {
		cols, rows, cell, heights = r.p.tiles.Lattice()
		return cols, rows, cell, heights, true
	}
	return r.p.relief.Lattice()
}

func (r lightRelief) Version() uint64 {
	if r.p.tiles != nil {
		return r.p.relief.Version() + r.p.tiles.FarChanges()
	}
	return r.p.relief.Version()
}

func (r lightRelief) GroundAt(at geom.Vec) float32 { return r.p.drawnRelief().GroundAt(at) }

// NewPlugin puts boardPlugin, over worldPlugin, in relief as cfg says, lit by lightPlugin (nil,
// light.White), whose shadows fall on the relief from then on: the topography is the
// board's Map and the world's Ground and Look. It panics for a world that wraps.
func NewPlugin(worldPlugin *world.Plugin, boardPlugin *board.Plugin, lightPlugin *light.Plugin,
	cfg Config) *Plugin {
	if edges := worldPlugin.Res.Config.Space.Edges; edges.WrapsX() || edges.WrapsY() {
		panic("topography: a world that wraps cannot be seen in relief")
	}
	brd := boardPlugin.Read(0).Board()
	p := &Plugin{cfg: cfg, worldPlugin: worldPlugin, boardPlugin: boardPlugin, board: brd,
		drawnBoard: boardPlugin.Read(0).Drawn(),
		light:      lightPlugin,
		sky:        stillSky{sight: air.Sight(worldPlugin.Read(0).Scale())}}
	p.kept = plugin.Keep(&p.Res.Settings)
	p.read, p.write = Read{p: p}, Write{p: p}
	p.reads = []*Read{&p.read}
	p.Self = world.NewSelf(worldPlugin, p)
	shaping := cfg.Shaping
	if shaping.Step == 0 {
		w, h := brd.CellBounds()
		shaping.Step = min(w, h) / 4
	}
	var ground *mesh.Ground
	if mapped, ok := brd.Grid.(grid.Mapped); ok {
		var err error
		if ground, err = mesh.New(mapped.File()); err != nil {
			panic(err)
		}
		p.relief = irelief.Over(brd, ground, mapped)
		p.tiles = ground
	} else {
		p.relief = irelief.New(brd, p.touched)
	}
	p.shaper = &shaper{relief: p.relief, cfg: shaping}
	p.painter = ipainter.New(p.drawnBoard, p.drawnRelief, true, map[cell.Name]painter.Style{}).
		WithKinds(boardPlugin.Read(0).CellKinds())
	boardPlugin.WithMap(p)
	// the lattice's grounds lay the sheets of what stands from L4; a level's meshes lay none
	if ground == nil {
		worldPlugin.Sheets()
	}
	if ground != nil {
		p.meshes = mesh.NewRenderer(ground, mesh.Config{
			Seen:  worldPlugin.Read(0).ViewFor,
			Air:   func() air.Weather { return p.sky.DrawnAir() },
			Hazed: func() bool { return p.drawnSettings().Haze },
			Kinds: p.surfaceKinds,
			Photo: p.painter.Photo,
			Far:   func() bool { return p.far },
			Close: func() bool { return p.close },
			Cells: brd.Grid.(grid.Mapped),
			Under: under(cfg.Under),
			Lines: func() ([4]float32, float32, bool) {
				g := p.drawnGrid()
				return g.Grid()
			},
		})
	} else if _, _, _, _, square := p.relief.Lattice(); square {
		grain := worldPlugin.Feature(lod.Feature{
			Name:   GrainFeature,
			Shows:  terrain.GrainForms,
			Yields: 1,
		})
		p.ground = terrain.New(drawnGround{p}, boardSurface{p}, liveSky{p}, terrain.Config{
			Scale:   worldPlugin.Read(0).Scale(),
			Seen:    worldPlugin.Read(0).ViewFor,
			Hazed:   func() bool { return p.drawnSettings().Haze },
			Sheet:   worldPlugin.Read(0).Sheet,
			Painted: worldPlugin.Read(0).Painted,
			Grain:   grain.Form,
		})
	} else {
		p.hexes = hexes.New(worldPlugin, boardPlugin, p.drawnBoard, drawnMap{p}, p.drawnRelief,
			func() (bool, look.RenderState) { return p.drawnSettings().Haze, p.drawnGrid() },
			liveSky{p}, p.painter)
	}
	p.look = billboards.New(worldPlugin.Read(0).FlatLook(), liveSky{p},
		func() (*irelief.Relief, bool) { return p.drawnRelief(), p.drawnSettings().Haze })
	worldPlugin.Write().SetLook(p.look)
	worldPlugin.Write().SetGround(p.relief.GroundAt)
	if lightPlugin != nil {
		lightPlugin.OverRelief(lightRelief{p})
	}
	return p
}

// under is the roof s, the sky's light alone getting in under a zero one
func under(s light.Shelter) light.Shelter {
	if s.Sky == 0 && s.Lamp == [3]float32{} {
		s.Sky = 1
	}
	return s
}

// surfaceKinds is how each kind of a mapped level's ground looks (mesh.Config.Kinds), its
// kind of cell's: its look's middle pixel on the board's atlas, black for a kind of none, its
// painter.Detail's tile and side and its kind's Sway, its Style's Shine where its water is
// still, else its Shine, Flow, Ripple and Least, its Steep from SteepFrom and how much it is
// Photographed; and the painter's details with their copies at their own size and smaller. Nil
// till the atlas is closed.
func (p *Plugin) surfaceKinds() (kinds, copies *render.Image) {
	b := p.boardPlugin.Read(0)
	atlas := b.Atlas()
	if atlas == nil || atlas.Atlas() == nil {
		return nil, nil
	}
	if p.kinds == nil {
		p.kinds = render.NewImage(256, 5)
		// a kind of none opaque black, a kind's own as its look is, clear where it is clear
		none := make([]byte, 4*256)
		for k := range 256 {
			if _, ok := b.Surface(uint8(k)); !ok {
				none[4*k+3] = 255
			}
		}
		p.kinds.SubImage(image.Rect(0, 0, 256, 1)).WritePixels(none)
		for k := range 256 {
			name, ok := b.Surface(uint8(k))
			if !ok {
				continue
			}
			x0, y0, x1, y1 := atlas.UV(b.CellKinds().Named(name).SpriteID())
			x, y := int((x0+x1)/2), int((y0+y1)/2)
			var op render.DrawImageOptions
			op.GeoM.Translate(float64(k), 0)
			p.kinds.SubImage(image.Rect(k, 0, k+1, 1)).
				DrawImage(atlas.Atlas().SubImage(image.Rect(x, y, x+1, y+1)), &op)
		}
	}
	details, baked := p.painter.Details()
	if p.kindsAt != baked+1 {
		p.kindsAt = baked + 1
		var rows []byte
		rows, p.far, p.close = p.surfaceLooks(details != nil)
		p.kinds.SubImage(image.Rect(0, 1, 256, 5)).WritePixels(rows)
	}
	return p.kinds, details
}

// surfaceLooks is the second to the fifth row of surfaceKinds, a kind's detail none where
// detailed is false, whether a kind takes a far picture and whether one lays a close tier
func (p *Plugin) surfaceLooks(detailed bool) (rows []byte, far, close bool) {
	b := p.boardPlugin.Read(0)
	rows = make([]byte, 4*4*256)
	for k := range 256 {
		name, ok := b.Surface(uint8(k))
		if !ok {
			continue
		}
		kind := b.CellKinds().Named(name)
		style := p.painter.StyleOf(name)
		shine := byte(min(max(style.Shine, 0), 1)*255 + 0.5)
		if style.Flow <= 0 {
			rows[4*(256+k)] = shine
		} else {
			rows[4*(256+k)+1] = shine
			rows[4*(256+k)+2] = byte(min(style.Flow/water.FlowSpan, 1)*255 + 0.5)
			width := uint16(min(max(style.Ripple, 0)*mesh.RippleStep+0.5, 65535))
			least := uint16(min(max(style.Least, 0)/water.FlowSpan, 1)*65535 + 0.5)
			o := 4 * (512 + k)
			rows[o], rows[o+1] = byte(width), byte(width>>8)
			rows[o+2], rows[o+3] = byte(least), byte(least>>8)
		}
		// the share of the photograph in 127ths, its top bit whether the steep row is read
		told := byte(min(max(style.Photographed, 0), 1)*127 + 0.5)
		if style.Steep != (color.RGBA{}) {
			o := 4 * (768 + k)
			rows[o], rows[o+1], rows[o+2] = style.Steep.R, style.Steep.G, style.Steep.B
			rows[o+3] = byte(min(max(math.Round(float64(style.SteepFrom)*2), 0), 254)) + 1
			told |= 128
		}
		rows[4*(256+k)+3] = told
		far = far || told > 0
		o := 4 * k
		rows[o+3] = byte(min(max(kind.Kind().Sway, 0), 1)*255 + 0.5)
		tile := p.painter.DetailOf(kind.SpriteID())
		side := style.Detail.Middle.Side * mesh.SideStep
		if !detailed || tile == 0 || side < 1 {
			continue
		}
		steps := uint16(min(side+0.5, 65535))
		rows[o], rows[o+1], rows[o+2] = tile, byte(steps), byte(steps>>8)
		if style.Detail.Middle.Mottle > 0 {
			// the tile's top bit: its tier mottled
			rows[o] |= 128
			far = true
		}
		close = close || len(style.Detail.Close.Tiles) > 0
	}
	return rows, far, close
}

type boardSurface struct{ p *Plugin }

func (s boardSurface) Surface() terrain.Painted {
	var out terrain.Painted
	d := s.p.painter
	if atlas := s.p.boardPlugin.Read(0).Atlas(); atlas != nil {
		out.Albedo, out.Water, out.Px, out.WaterPx = d.Surface(atlas)
		if out.Albedo != nil {
			out.AlbedoHalf, out.AlbedoQuarter = d.Shrunk()
			out.Wet, out.Wetness = d.Wet()
			out.Kinds = d.Kinds()
			out.Details, _ = d.Details()
			out.DetailSide = d.DetailSide()
			out.CellDetails, out.CellDetailsAt = d.CellDetails()
		}
	}
	out.Shores, out.Reach, out.Coast = d.Shores(s.p.boardPlugin.Read(0).Atlas())
	out.Takes, out.Sway, out.Styled = s.p.takes()
	if s.p.swapped {
		d := s.p.drawn.Front()
		out.Mouths, out.MouthsAt = d.mouths, d.mouthsAt
	}
	grid := s.p.drawnGrid()
	if line, width, shown := grid.Grid(); shown {
		out.Grid, out.GridLine, out.GridWidth = look.MinGridCell, line, width
	}
	return out
}

// the shade every cell takes and how much it sways, by cell row by row, read anew as the kinds
// change, with the board's count of those changes
func (p *Plugin) takes() ([]render.Taking, []float32, uint64) {
	brd := p.drawnBoard
	if v := brd.Version() + 1; p.takesAt != v {
		p.takesAt = v
		p.taking, p.swaying = p.taking[:0], p.swaying[:0]
		l, lattice := brd.Lattice()
		if shape, ok := brd.Shape(); ok && lattice && !shape.Hex {
			for y := range shape.Rows {
				for x := range shape.Cols {
					k := brd.Kind(l.At(x, y))
					p.taking = append(p.taking, k.Takes)
					p.swaying = append(p.swaying, k.Sway)
				}
			}
		}
	}
	return p.taking, p.swaying, brd.Version()
}

// the sun the frame drawn is lit by, the light plugin's, and the weather the atmosphere gives
type liveSky struct{ p *Plugin }

func (s liveSky) Distant() light.Distant {
	if l := s.p.worldPlugin.Read(0).Lights(); l != nil {
		return l.Sun
	}
	return light.White
}
func (s liveSky) Air() air.Weather { return s.p.sky.DrawnAir() }

// WithAtmosphere puts the relief under a: its weather leans what sways, lays the clouds' shadows
// and hazes the far off. Call it before the first frame is drawn.
func (p *Plugin) WithAtmosphere(a Atmosphere) *Plugin {
	p.sky = a
	return p
}

// Relief is the ground's heights as a game reads and sets them: ground.Heights, a cell's level
// and all of them at once from a function.
type Relief interface {
	ground.Heights
	Altitude(c cell.ID) float32
	SetHeights(heights func(p geom.Vec) float32)
}

// Style sets how the kind named name looks in relief beyond its sprite; a kind without one is
// plain ground.
func (p *Plugin) Style(name string, s painter.Style) *Plugin {
	p.painter.Style(name, s)
	return p
}

// WithShading styles the light on the relief as s says: the sun's light in bands, the shade
// tinted, the sun warmed. Nothing on a hex board.
func (p *Plugin) WithShading(s painter.Shading) *Plugin {
	switch {
	case p.ground != nil:
		p.ground.SetShading(s)
	case p.meshes != nil:
		p.meshes.SetShading(s)
	}
	return p
}

// WithPhotograph lays a photograph of the whole board seen from above, its top-left corner the
// board's north-west one, under the ground's colour from afar; nil none. Each kind's ground takes
// as much of it as its Style's Photographed says, over a level's meshes where its pixels span
// but a few shown pixels, so it is best given at its own resolution.
func (p *Plugin) WithPhotograph(img image.Image) *Plugin {
	p.painter.WithPhotograph(img)
	return p
}

// WithSea styles the sea lying over ground lower than its level as s says: how deep it hides
// its bed and the colour of its shallows, over a level's meshes how far off the shore its swell
// turns to it, their sea drawn at one depth. Nothing on a hex board.
func (p *Plugin) WithSea(s painter.Sea) *Plugin {
	switch {
	case p.ground != nil:
		p.ground.SetSea(s)
	case p.meshes != nil:
		p.meshes.SetSea(s)
	}
	return p
}

// WithLines styles the lines of the roads and the open water a level's meshes keep, drawn over
// its ground told from afar, as l says; unstyled, painter.DefaultLines. Nothing elsewhere.
func (p *Plugin) WithLines(l painter.Lines) *Plugin {
	if p.meshes != nil {
		p.meshes.SetLines(l)
	}
	return p
}

type reporter struct{ p *Plugin }

func (r reporter) Report(line func(label, value string)) {
	if r.p.worldPlugin.Res.Config.Sectors.Buckets <= 0 {
		return
	}
	var b strings.Builder
	for k, n := range r.p.levels[:lod.Omitted] {
		if k > 0 {
			b.WriteByte('\n')
		}
		fmt.Fprintf(&b, "L%d %d", k, n)
	}
	line("Ground", b.String())
	if r.p.meshes != nil {
		read, asked := r.p.meshes.Counts()
		line("Meshes", fmt.Sprintf("read %d\nreading %d", read, asked))
	}
}

// Populate raises the seeded heights.
func (p *Plugin) Populate() error {
	if p.seeded != nil {
		p.relief.SetHeights(p.seeded)
		p.seeded = nil
	}
	return nil
}

// Look is look.Nothing: the ground is drawn on the GPU, not as tiles.
func (p *Plugin) Look() look.Look { return look.Nothing }

// Dressing is the painter: the light, the blends, the coasts, the water and the ways over the
// tiles.
func (p *Plugin) Dressing() look.Dressing { return p.painter }

// Heights is the relief: the ground's height at any point, for sight and navigation.
func (p *Plugin) Heights() ground.Heights { return p.relief }

// Top is c's corners with height standing on them, and its ground level.
func (p *Plugin) Top(c cell.ID, height float32) (corners [4]float32, level float32) {
	return p.relief.Top(c, height)
}

// Rise is how steep the step from one cell to its neighbour is: the relief's rise between their
// middles over the run, negative downhill.
func (p *Plugin) Rise(from, to cell.ID) float64 { return p.relief.Rise(from, to) }

func (p *Plugin) Name() string { return "gram.topography" }

// Install registers the plugin's systems, and has the heights on the topography's entities as
// each tick ends.
func (p *Plugin) Install(ctx plugin.Installer) error {
	pace := p.worldPlugin.Pace(lod.Steady)
	p.module = &module{
		heights: p.relief.HeightsSystem(),
		shaping: p.shaper.system(),
		altitude: p.relief.AltitudeSystem(p.boardPlugin.Read(0).Footing(), pace,
			p.worldPlugin.Write().Restill),
		clock: p.worldPlugin.Write().Clock(),
	}
	p.module.step = p.module.simulate
	ctx.UseModule(p.module)
	// the ground shaped after the heights ran, by a command or in a step of the simulation (a
	// road graded, a bridge's head levelled), is on the entities before a save between ticks
	p.worldPlugin.Write().Clock().Replayed(p.module.heights.Fill)
	switch {
	case p.ground != nil:
		ctx.Draws(p.ground)
	case p.meshes != nil:
		ctx.Draws(p.meshes)
	default:
		ctx.Draws(p.hexes)
	}
	ctx.Draws(stillFrame{p})
	for w := len(p.reads); w < ctx.Pool().Size(); w++ {
		p.reads = append(p.reads, &Read{p: p, w: w})
	}
	return nil
}

// RunPlan carries out the shaping commands at once, in the tactical pause too, and puts every
// unit at its altitude in the simulation. Call it after the world has moved and before the
// cameras' RunPlan.
func (p *Plugin) RunPlan(ctx goke.RunCtx, d time.Duration) {
	p.hazing.Drain(func(i command.Issued[Haze]) { p.write.SetHaze(i.Command.On) })
	p.module.RunPlan(ctx, d)
}

// touched counts a change to the corners of c: the board's passage there and the world's ground
func (p *Plugin) touched(c cell.ID) {
	p.boardPlugin.Write().Board().Touch(c)
	w := p.worldPlugin.Write()
	p.cellBoxes = p.board.CellBoxes(c, p.cellBoxes[:0])
	for _, box := range p.cellBoxes {
		w.GroundChanged(box)
	}
}

// EventHandler is nil: the topography takes commands, not input.
func (p *Plugin) EventHandler() control.EventHandler { return nil }

// Serializable is the topography's Settings, kept whole; the heights live on its entity.
func (p *Plugin) Serializable() plugin.Serializable { return p.kept }

// Restore takes the Settings loaded and shades as they say.
func (p *Plugin) Restore() {
	p.kept.Restore()
	p.write.SetHaze(p.Res.Settings.Haze)
}
