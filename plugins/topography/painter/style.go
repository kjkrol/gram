package painter

import (
	"image"
	"image/color"
)

// Style is how a kind of the board looks in relief beyond its sprite, set by the kind's name.
// Shine (0 to 1) is how much of the sun it throws back, Flow how fast water runs as it falls
// (world units a second at a fall of 1 in 1, 0 still), Spread (0 to a half) how softly it runs
// into a spreading neighbour, Under whether it lies under the kinds round it, MixWith the kind
// a way of it takes the look of towards its mouth, Detail the texture laid over its cells.
type Style struct {
	Shine   float32
	Flow    float32
	Spread  float32
	Under   bool
	MixWith string
	Detail  Detail
	// Ripple is how wide its running water's ripples are over a level's meshes, in world units;
	// zero is a lattice's 7. They are as steep as a lattice's, and as rough, flecked and white at
	// as many of their widths a second.
	Ripple float32
	// Least is how fast its running water runs at the least over a level's meshes telling the way
	// it runs, in world units a second; zero lets it stand where it lies level.
	Least float32
	// Steep is the colour its ground takes from afar where steeper than SteepFrom degrees, blended
	// in over a few degrees past it (zero none): a mountain's flanks grey, its gentle slopes green.
	Steep     color.RGBA
	SteepFrom float32
	// Photographed is how much of a photograph of the place its ground takes from afar against its
	// own colour (0 to 1, after Mottle and Steep), where the topography has one.
	Photographed float32
}

// DetailPx is the side a Detail's tile is baked at, in pixels; an Image of another size is
// resampled to it. MaxDetails is how many tiles the board's kinds' Details may have in all, and
// MaxVariants how many a Tier may have.
// Dressed marks a cell whose pixels hold more than one kind, in the topography's own tables.
const (
	DetailPx    = 512
	MaxDetails  = 48
	MaxVariants = 4
	Dressed     = 255
)

// Detail is the texture of a kind's ground: Middle at the standard and close scales, Close laid
// over it at the close scale alone, the zero Detail none. Its tones vary round the kind's own
// colour, so the colour stays the kind's and the texture gives the grain.
type Detail struct {
	Middle Tier
	Close  Tier
}

// Tier is a texture laid at one scale: its tiles, up to MaxVariants, each Side world units
// across (none where 0), lying in patches some eight tiles across, each shifted and turned where
// it lies so that no tile is seen repeating. It grains the ground where a tile spans enough
// pixels and fades into the kind's colour as the tiles shrink.
type Tier struct {
	Tiles []Tile
	Side  float32
	// Mottle is how much of each of a middle tier's tiles' own mean colour, against its tiles',
	// the ground keeps from afar where its patch lies (0 to 1): a mosaic of drier and greener.
	Mottle float32
	// Relief stands a close tier's tiles in relief at the finest level, lit as the ground is:
	// how high a pixel twice as bright as its tile's mean stands, a black one as deep, in world
	// units up to half its Side (0 flat).
	Relief float32
}

// Tile is one picture of a tier, DetailPx pixels square once baked, its colours kept round its
// mean but for Muted (0 to 1) of them, which turns its tone that much toward a grey.
type Tile struct {
	Image image.Image
	Muted float32
}

// Shading is how the relief's light is styled: Bands quantises the sun's light into that many
// steps (0 smooth), ShadowTint is the colour what lies in shade is tinted with (zero none), Warmth
// (0 to 1) how far the sun's colour is turned towards a warm one.
type Shading struct {
	Bands      int
	ShadowTint color.RGBA
	Warmth     float32
}

// Sea is how the sea over ground lower than its level looks: Clear, world units, is how deep
// its water hides all but 1/e of the ground under it (zero: a metre of life), and Shallows the
// colour it turns to over shallow ground, all but 1/e of it gone Shoal world units deep (zero:
// none), over a level's meshes as deep as the level's sea's depths tell. Reach, world units, is
// how far off the shore its swell turns to it over a level's meshes (zero: nowhere, the surf
// still breaking); a lattice turns it three cells off.
type Sea struct {
	Clear    float32
	Shoal    float32
	Shallows color.RGBA
	Reach    float32
}

// Lines is how the lines of the roads and the open water a level keeps (board/mapfile's
// LinePiece) are drawn over a level's ground told from afar: in Road's colour and Water's, a
// clear one the colour of the surface each is drawn as, a road under the ground broken, in
// Under's, and never thinner than its rank says.
type Lines struct {
	Road, Water, Under color.RGBA
	Ranks              [4]LineRank
}

// LineRank is how thin a line of a rank is drawn at the least: Floor pixels, and from Held
// pixels a world unit down the line thins, floor and all, to none at Gone; Gone zero, never.
// Over its floor a line is as wide as life.
type LineRank struct {
	Floor      float32
	Held, Gone float32
}

// DefaultLines draws a line of the rank 3 never under 1.5 pixels, of the rank 2 never under 1
// down to 0.05 pixels a world unit and none past 0.02, and of the rank 1 as wide as life down
// to 0.3 pixels a world unit and none past 0.15.
var DefaultLines = Lines{
	Under: color.RGBA{R: 170, G: 170, B: 170, A: 255},
	Ranks: [4]LineRank{1: {Held: 0.3, Gone: 0.15}, 2: {Floor: 1, Held: 0.05, Gone: 0.02},
		3: {Floor: 1.5}},
}
