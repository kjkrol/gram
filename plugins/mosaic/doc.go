// Package mosaic brings a ground laid as a mosaic of cells round points
// (github.com/kjkrol/mosaic): hills as fine as their shape asks, roads whose lines the cells'
// edges lie on, drawn sector by sector as finely as the world's ladder sees each and laid part
// by part as the cameras move: in full where one looks closely, in outline farther off, told
// from afar where nothing of it is laid, nothing where none looks. A game gives it a [Map] as
// the Stage is made, and its colours as a [Look] in its scene.
//
// # Map
//
// A [Map] is the ground's heights and its roads, a network in metres (roads/site), laid as the
// mosaic's board by mosaic/site: each strip of a road one cell from junction to junction, each
// junction's middle one, the land between roads, the islets and the squares each theirs, a
// footway and the green strip between it and its carriageway each one, a crossing one across
// its carriageway, a flight of steps and a car park each one, and the flat ground, the sea's
// among it, one a square of 256 m where nothing of the board lies, the cells' points put as the
// parts they lie in are laid. [Load] reads one from a level kept in files, as board/mapfile's
// README.md says: heights as an image, lines tagged highway, pavement lines, crossings, steps
// and car parks as its road table lays them. [Cut] writes such a level as tiles, which Load
// reads alike, a tile at a time as the ground is laid.
//
// A map maker lays the board ahead ([Map.Lay]), keeps it in the level's tiles
// (board/mapfile's CutBoard) and holds it to its [Census] first, a ground as wide as an island
// laid a block and counted a window at a time, a cell as the block holding its least point
// laid it, its pieces judged among the ground's own points the game holds; a level
// whose tiles carry its board is laid from them, nothing of its roads worked out, the ground's
// own points alone worked out as each part is laid; the census tells too what the crossings
// cost and join, and how far the walkable cells hold together. [Bake] then lays the whole ground
// once, a window at a time, and keeps in the level's tiles what a game draws and plays it by:
// the cells of the game's, the ground's own among them ([GroundCell], [SeaCell]), with their
// outlines and neighbours, and the meshes of the ground a sector and level, the standard
// scale's only where the board lies, the overview's the ground told from afar on the relief's
// points no nearer than about a pixel where the whole level is seen, standing where its heights
// need them, the roads a game asks for over it ([Baking], [MainRoad]). A [Look] gives each
// kind of the board's surface its colour: a junction's middle, a square's, the land between
// roads, a footway, a green strip, a track, a crossing, steps and a car park each their own.
//
// # Light and air
//
// The ground is lit by the light plugin's sun and lamps and shaded by the clouds as the
// atmosphere casts their shadows on the ground, each kind taking what its [Look] says. Under an
// [Atmosphere] ([Plugin.WithAtmosphere]) the air hazes the ground only when asked
// ([Write.SetHaze], [Haze]): far off from an eye, over the ground from above, all clear by
// default.
//
// # Config
//
// [Config] says how far the ground drawn may lie from the map's at each level of the ladder,
// how much of it is worked out anew a frame, how much stays laid in full and from which level
// it is told from afar alone: the map's heights from afar as a grid drawn on the GPU, nothing
// of it laid, so a ground as wide as an island stands whole however far off it is seen, and a
// part not laid yet stands so till it is; [Read.Parts] and [Read.Reporter] tell how much is
// laid.
//
// # Vocabulary
//
// Commands, a player's: [Haze]. Settings ([Settings], saved with the game, in [Resources]): the
// haze.
package mosaic
