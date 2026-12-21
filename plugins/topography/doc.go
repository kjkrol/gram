// Package topography is a map in relief over a board: the ground's heights, the light and the
// water on them, drawn on the GPU.
//
// [NewPlugin] takes the world, the board and the [Config] and puts the board in relief at once:
// the plugin is the board's Map and the world's Ground and Look. Its state is read through
// [Plugin.Read] (Read(w) worker w's of the game's pool, 0 the game's own goroutine, with the
// board's read of the same worker) and changed through [Plugin.Write], the game's goroutine's.
// The world must have heights (world.Config.Heights) and may not wrap. What a game and the other
// plugins both name is in one small package, painter (Style); the rest is the plugin's own, in
// plugins/topography/internal.
//
// # Relief
//
// The ground's heights are [Write.Relief], standing at the cells' corners on a square board and
// a hex one alike, seeded by [Write.Seed] when a game starts fresh (board.Level.Heights, or
// ground.MeanOfCells from a height per cell) and shaped at play by [Raise], [Lower] and [Level]
// as the Config's [Shaping] says. Every step the plugin puts every unit at the surface under it,
// the ground or a deck carrying its domain within its step, plus its Mover's Lift; a unit
// carrying a motion.Drift is gravity's. A part of an aggregate standing for good (world.Fixed
// and world.PartOf, on no cell) is set on the ground under its middle too, and the world is given
// the ground's height (world.Write.SetGround) for what it previews and photographs without
// spawning. How steep a step from cell to cell is, is the relief's
// ([Plugin.Rise], the board's Map's); what the slope does to a unit is the board's mobility's,
// in the planner and on the move alike. [Write.Flatten] lays a cell flat and [Write.Grade] puts
// a cell's corners at heights of their own, the ground round following within the Shaping's
// MaxStep: the Write is a ground.Shaper. The heights live on the topography's own entities,
// saved with the game, and are there as each tick ends: a save between ticks holds the ground
// shaped in it, by a command or in a step of the simulation.
//
// Over a board whose grid a map laid (grid.Mapped, a level's cells round points) the relief is
// the level's own: its tiles' meshes of the ground drawn ahead (board/mapfile's ground.bin),
// the height at a place read through the triangle of the finest mesh read there, the ground
// from afar where none is, a cell's level the map's own height at its middle whatever mesh is
// read, a step's rise from middle to middle; nothing of it is worked out, seeded, shaped or
// saved. A tile of it may be told anew while the game runs ([Write.Patch], the Write a
// ground.Patcher: a road built or razed), a height read through it at once and the frame after
// drawing it, and told none the level's own again.
//
// # Cage
//
// Read(0) is a cameras.Cage for a game to hand its cameras (cameras.Config.Cage): a point is
// [Read.Free] over the ground, over the sea lying on it to its level, over the kind standing on
// its cell to its Height and out of a deck's slab, and under the ground in the room over a floor
// sunk there, and in every room standing on the ground at any height, a house's storeys one
// over another, solid under the lowest;
// [Read.Span] is the lowest and the highest the ground reaches, [Read.Grain] how finely a line
// of sight steps near a deck. The ground over the mouth of a floor sunk under it, lower than its
// roof, is not drawn, nor the ground rising into a room standing on its cell over its floor and
// under its roof; over a mapped grid a surface whose kind's look is clear is not drawn (a
// tunnel's mouth on its portal, where a game paints it so).
//
// # Light and shadows
//
// The relief is lit by the light plugin's sun and lamps per pixel (light.White given none) and
// shaded as the light bakes it: the relief's shadows, which fall on the relief from then on
// (light.Plugin.OverRelief), and the Baked blocks' (render.GroundShade); the live shadows the light
// lays over the ground's depth. What stands receives the shadows at its height as its light.Shadow
// says: the relief's and the clouds' wherever it is, the blocks' near the ground. A cell takes what
// its kind's Takes says. What of a level's ground lies under the ground, a road's floor in a
// tunnel, takes none of the sun nor the clouds' shadow: it is lit by the roof over it the Config
// says ([Config.Under], a light.Shelter). The relief stands under an [Atmosphere]
// ([Plugin.WithAtmosphere]; still, clear air given none): its weather leans what sways and lays the
// clouds' shadows; its air hazes the ground and what stands on it only when asked ([Write.SetHaze],
// [Haze]): far off from an eye, over the ground from above, all clear by default. How a kind looks
// beyond its sprite is its painter.Style ([Plugin.Style]): its shine, its flow, how it spreads, and
// its painter.Detail, a texture laid over its cells seen near as a grain round the kind's own
// colour: its middle tier, a tile every Tier.Side world units, and over it at the close scale
// its close tier, in relief at the finest level where the Tier asks, each tier's tiles laid in
// patches so that none is seen repeating, drawn as finely as a pixel lets them and fading out as
// they shrink on the screen (over a mapped grid one tile every Detail.Middle.Side and an eighth
// of that too where it is seen close, none where a pixel spans more than a texel of the wider);
// on a square board the grain is a feature on the ladder of levels ([GrainFeature]), yielding to
// the frame budget. Far off the ground is its kinds' colours mottled by their tiers' patches,
// steep ground in its kind's Steep colour and, where a game lays a photograph of the place
// ([Plugin.WithPhotograph]), the photograph's colours as far as each kind takes them, all baked
// once. What sways on a cell (cell.Kind.Sway) leans its grain with the weather's wind
// and lightens under its gusts, bands going over the ground with it; the sea's waves run with the
// wind and stand steeper under a gust.
// How the light is styled is a painter.Shading ([Plugin.WithShading]): the sun's light in bands,
// the shade tinted, the sun warmed.
//
// # Water
//
// Water lies on the ground it covers and is alive at every level short of the sheet: the sea's
// waves, its swell breaking into surf by the shore and the rivers running, what of them is
// finer than a pixel or two left out, the surf an even pale line far off. The sea over ground
// lower than its level, 0, is a surface of its own at that level, styled by a painter.Sea
// ([Plugin.WithSea]): the deeper the ground lies under it, the less of it shows through, its
// shallows of a colour of their own, its bed darker under the water. Over a mapped grid the sea
// is the level's ground at 0 turned to its shallows as deep as the level's sea's depths tell
// (board/mapfile's Sea), its bed unseen, and a kind whose style runs (painter.Style.Flow) runs
// lying level, its ripples as wide as its style says: the way its corners' ways up tell where
// they lean off the upright, never slower than its style's least, else down the slope of the
// ground's own triangles, level water lying still. Over the ground a mapped grid tells from
// afar the roads and the open water its level keeps lines of (board/mapfile's LinePiece) are
// drawn as a map draws them, as wide as life where that is wider than their rank's floor of
// pixels, a road under the ground a broken line, styled by a painter.Lines
// ([Plugin.WithLines]); a tile's lines may be told anew while the game runs
// ([Write.PatchLines]: a road built or razed), drawn from the next frame. A line painted on a
// road is drawn no narrower than a pixel.
//
// # Drawing and commands
//
// The plugin draws the ground, a render.Direct in the opaque pass of the world's picture, handing
// the frame its heights (render.GroundHeights), the board's grid on it in the board's line
// (board.Surface), and under no atmosphere hands the frame its still sky, giving way to a sky some
// other source hands it. In a world cut into sectors the ground drawn is that of the sectors a
// camera sees, each at the level it sees it at as the lod package's words for the ground say (on a
// hex board the cells' tops alone from L3, a quad a sector at L5; over a mapped grid the level's
// mesh of the sector's square drawn at the level, read as it is first seen, the coarser drawn till
// it is, at L5 by the frame budget's shift the strategic mesh where it is read (as a lattice draws
// such a sector in its own lattice, coarser), else the step of the ground from afar its scale asks
// for (view.View.Scale), a coarser one till that is read, the cells' edges the level
// keeps drawn on it from L2 in as the board's grid), the skirt to the horizon as at L5, turning
// into the fog before its sight's end; from L4 the sheet of what stands there (world.Read.Sheet)
// rises over the ground as relief in the frame's light, at L5 in half, the skirt bare; a camera
// with an eye, riding or free in the perspective, sees no sheet, a photograph from above where what
// stands hangs as discs in the air from the side: the world draws what stands there as points for
// it. The world's entities stand on the relief as billboards, upright or lying; a kind with a body
// (model.Body, or a model.Mesh, its triangles drawn) stands whole, each part met in the pixel,
// as far as the world's bodies reach, a mesh at L3 in its coarser one, and as a card of it beyond,
// both in the frame's light, leant with the wind's gusts and, a mesh that moves, in the pose the
// world says. What a look has
// uncovered (world.Slot.Uncovered) shows through what gives way before it (world.Slot.GivesWay), a
// billboard, a card, a body or what lies, left out in part round it, unless the ground hides it.
// [Read.Reporter] is the panel's line on how many sectors a frame drew at each level, and over a
// mapped grid how many tiles' meshes are read. [Write.Miniature] is the board painted flat as one
// picture, a minimap's ground. It is a plugin.CommandHandler for the shaping's and the haze's
// commands ([Plugin.Queues], [Plugin.DefaultBindings]); call [Plugin.RunPlan] after the world has
// moved and before the cameras' RunPlan.
//
// # Vocabulary
//
// Commands, a player's: [Raise], [Lower], [Level] (the shaping); [Haze]. Settings ([Settings],
// saved with the game, in [Resources]): the haze. A game's looks: painter.Style and
// painter.Detail by kind ([Plugin.Style]), painter.Shading ([Plugin.WithShading]),
// painter.Lines ([Plugin.WithLines]). The grain's feature on the ladder: [GrainFeature].
package topography
