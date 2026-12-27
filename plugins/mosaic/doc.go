// Package mosaic makes a map maker's ground laid as a mosaic of cells round points
// (github.com/kjkrol/mosaic): hills as fine as their shape asks, roads whose lines the cells'
// edges lie on. It lays a level's board, counts it and bakes its ground into the level's tiles
// once; a game plays and draws what the tiles keep through the board (grid.DefaultGrids's
// Mosaic) and the topography, nothing of the mosaic worked out as it runs.
//
// # Map
//
// A [Map] is the ground's heights and its roads, a network in metres (roads/site), laid as the
// mosaic's board by mosaic/site: each strip of a road one cell from junction to junction, each
// junction's middle one, the land between roads, the islets and the squares each theirs, a
// footway and the green strip between it and its carriageway each one, a crossing one across
// its carriageway, a flight of steps and a car park each one, and the flat ground, the sea's
// among it, one a square of 256 m where nothing of the board lies. [Load] reads one from a
// level kept in files, as board/mapfile's README.md says: heights as an image, lines tagged
// highway, pavement lines, crossings, steps and car parks as its road table lays them. [Cut]
// writes such a level as tiles, which Load reads alike, a tile at a time as the ground is laid.
//
// # Board, census and bake
//
// A map maker lays the board ahead ([Map.Lay]), keeps it in the level's tiles
// (board/mapfile's CutBoard) and holds it to its [Census] first, a ground as wide as an island
// laid a block and counted a window at a time, a cell as the block holding its least point
// laid it, its pieces judged among the ground's own points the game holds; a level whose tiles
// carry its board is laid from them, nothing of its roads worked out; the census tells too what
// the crossings cost and join, and how far the walkable cells hold together. [Bake] then lays
// the whole ground once, a window at a time, and keeps in the level's tiles what a game draws
// and plays it by: the cells of the game's, the ground's own among them ([GroundCell],
// [SeaCell]) and of the covers a map maker tells it by its outline, middle and heights
// ([CoverCell], [Baking]), with their middles, outlines and neighbours, a strip's cell with the
// line through its middle as the rules laid it, a pair of neighbours with one portal, its width
// along the edge and its feet along either line, and the meshes of the ground a sector and
// level, the standard scale's only where the board lies, and the ground told from afar in
// steps, each twice as sparse as the one before and kept in the tiles of a tier of its own
// from the first: from points a few times the relief's finest apart to those about a pixel
// apart where the whole level is seen, each step's standing where its heights need them, the
// roads a game asks for over it ([Baking], [MainRoad]), and alone over a level baked before
// ([KeepAfar]). The map's open streams and channels are drawn as their water ([Water]) on points
// of the picture alone along their lines, no cell of the game's moved: a stream's in a bed of
// stone never rising downstream and cut a few metres into the ground at the most, a channel's
// on the ground, each breaking where a road's own strip lies over it. A mesh's corners are welded,
// one a place and height, so the ground shades alike across cells and no crack runs between
// them, a step sharp; a triangle's first vertex says the [Kind] of the surface it draws, a
// junction's middle, a square, the land between roads, a footway, a green strip, a track, a
// crossing, steps or a car park, a stream's water or a channel's, the ground's own as the cover
// of the cell its own point lies in, near and from afar, and near, over a board's cell and on a
// road's bank, as the cover told its own outline, a face down a step of theirs as high as a man
// as the cover a map maker tells a cliff's ([Baking]), the open ground of a built-up block and
// round a square as the cover its paving tells ([Paving]), the ground's triangles and the
// banks' cut along the paving's own edges; a game's level names the kind of cell each is
// drawn as, whose look colours it. The overview keeps the lines of the roads out of
// tunnels and of the open water, to be drawn from afar as a map draws them, each piece at the
// ground's heights there with its half width and its rank ([LineRank], [Baking]): the bake's
// last step, and alone over a level baked before ([KeepLines]).
//
// The roads off the ground's level are more of the ground's meshes, no cell of the game's moved
// (mosaic/site's [site.OffGround]): a bridge's stretch a deck, its strips across of the kinds they
// are drawn as on the ground, a face up each kerb and down either edge, its carriageway alone at
// the strategic scale; a junction's its middle within its outline and its islands over it by their
// kerb; a tunnel's its mouths, a headwall across its road where it opens, as high as the ground
// behind it, the mouth in it open onto the tube. The map's heights are held under the decks and
// behind the tubes' portals for everything that asks them ([Map.Off]), the ground's own points
// chosen by the heights as they were. The level keeps how the roads off the ground run through the
// cells under them: each connected piece of theirs within a cell a storey of it, 1 to 3, its ways
// at their heights and where they lead, into a neighbour's storey or at its head into the ground of
// the cell the head lies in, a way ending on the ground with no road beyond it as one meeting a
// road there; what does not fit is counted and told ([Storeyed]): the bake's last step, and alone
// over a level baked before ([KeepStoreys]).
//
// A level whose manifest says so (mosaic: {roads: bands}) lays its roads of the ground as bands of
// their own, no cell of the ground's moved by them: its board is the ground's alone, and the bake
// lays each stretch's bed and each junction's ground (mosaic/site's [site.OnGround]) into the
// surface in the ground's place, level across and their edges their lines'. The ground lying
// within 0.6 m over or under a road's edge is drawn to the edge, as high as it, torn along
// none; where it lies farther off a wall of the pavement's stone stands at the edge, 0.6 m
// high, and a bank past the wall takes the rest out to the ground, the ground drawn to it
// where they meet, a wall where it meets none within 16 m; the ground under a building has
// neither, the building's own walls standing down to the ground.
// A face stands down a road's edge where another lies past it lower than the floor under it
// (two drawn nearer than their widths); a deck is a bridge's then, on piers, lying
// on the road's bank run on under it wherever the ground lies near under it, and a road passing
// under it keeps its banks under its slab. The piers are plain blocks or the game's model
// ([Baking].Pier) and the deck is edged by a railing where the game gives a stretch of one
// (Baking.Rail), each laid into the meshes nearer than the strategic scale. A footway, a flight of
// steps, a square and a car park are laid so too, a bank or a verge of a road giving way under one,
// and a crossing is painted across its road's lanes; under all of them lies a floor a quarter of a
// metre down, shown where two surfaces meet a hair apart. Such roads have cells of their own,
// numbered after the ground's and lying over them: a bed's carriageway and each side's pavement cut
// along it, a junction's ground cut by its arms, a footway's way, a flight of steps, a square's
// ground, a car park's and a crossing's carriageway cells of their kinds, each a neighbour of those
// along and beside it and of the ground's own cells beside it where no building stands across its
// side, a road's end and a bridge's head of the ground's past it where none stands across them. A
// tunnel of such a level is one where it is covered alone, by ground standing as high over its
// floor as its portal or by a road passing over it: what of its line runs before and after is a
// road in a cutting at the tube's floor, its banks ending on a face either side of the portal. The
// lanes are lined where a line is seen, at the close and standard scales, in the crossings' paint.
//
// A building of such a level's map, an area tagged building with its door a point tagged
// entrance on its outline, is baked as a cell of its own too, walled ([site.Building]): the
// ground under its outline is laid level, as high as the ground before its door, and its cell
// meets one cell alone, across its door's sill, the road's or the footway's lying there, else
// the ground's; without a door it meets none. One whose tag names a model with rooms in its
// plan ([Baking].Models) is baked a walled cell a room of the model's ground floor, the model
// turned to open its door at the map's entrance (mapfile.Footprint.Facing), the rooms either
// side of a door between them neighbours across it; the ground under it is laid level with the
// highest at its outline's corners, the model's footing standing round it, and where the door's
// threshold stands over the ground before it a porch is a cell of its own there, with room for
// the steps a game lays before such a door. Such a level's buildings standing near each other
// on ground one plane lies along are an estate (mosaic/site's [site.Estates]), and the ground
// under them, between them and by them lies on that plane for all that asks its height, its
// roads, its squares and its floors among them, no cell moved; its squares and car parks lie
// each on a plateau, the ground round one on its plane and back to its own gently beyond.
//
// A level baked before is baked anew an area at a time ([BakeArea]) where the rules have moved
// its heights and nothing else: the board of the windows the area reaches is laid again with
// the board round them, and their tiles are told its heights, the ground's meshes and their
// cells' heights as a bake of the whole would tell them, the cells the level's own under their
// numbers; a board that differs in anything else is refused and the level baked whole. The
// network it is laid of is the level's own features' ([RoadsOf]). What is told from afar stays
// till it is written again ([KeepAfar], [KeepLines]).
//
// A game that builds roads and razes them over a level whose roads are bands ([Map.Banded]),
// its map made of the level it plays ([Of]), reads the features they are laid by
// ([Map.Features]), tells the map of them as it changes them ([Map.Retold]) and has the ground
// of the squares the change reaches, a sector's side each, baked anew in memory
// ([Regrounding]): their meshes as a bake of the whole level over those roads would keep them,
// the level's own to the word over its own roads, to be drawn in place of the level's. What of
// a window no road on the ground changes is laid at its first bake and kept for the next. The
// level's cells over those roads are laid anew alike ([Regrounding.Cells]), and the storeys of
// the roads off the ground over them ([Regrounding.Storeys]), for the board to lay in place of
// its roads' own (the board's Write.Retell). The lines the overview keeps of the roads are told
// anew over them too, a tile of the overview at a time ([Regrounding.Lines]), the ground told
// from afar staying the level's; a line painted on a road has its edges marked
// (mapfile.GroundVertex.Line), for a picture to keep it whole however far off.
//
// A level's coastlines end the ground on their line, the sea beyond lying at zero, no cell of
// the game's moved, and tell the sea's surf how far off the shore it lies as far as 20 m out: a
// scene asking a longer reach has it stop there. Past the level's edge the ground goes on as at
// the edge, the land where a level cut out of an island meets its edge on the land.
package mosaic
