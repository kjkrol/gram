// Package buildings stands the buildings of a level's file as solids: walls on a rectangle turned
// any way and a roof over them, each as long, as wide and as high as its line says.
//
// [NewPlugin] takes a world with heights and the board. A game defines its kinds in the Kinds
// section ([Plugin.Types], in a [Figure]): a [Spec] says how high a storey is, how many
// a building has where the file says none, its colours, how wide a window's bay is and its
// [Part]s, the first its body on the building's own rectangle, the rest (a tower, a turret, a
// room on the roof) standing where the spec puts them, each under a [Roof]: [Flat], [Gable],
// [Hip] or [Pyramid]. Sizes are world units: a game gives them in metres through its
// world.Scale.
//
// A kind of [Spec.Mesh] stands as that model in place of parts (a mill, a well, a fountain, a
// house): whole near, in its coarser mesh at L3, its boxes far off or, a [Spec.Landmark], its
// model there too, as large as the model is, by its line's middle and turn alone, on the
// highest ground under it, a footing of [Spec.Stone] under it where the ground falls away. A
// clip of its file may go round ([Spec.Clip]: a mill's sails). With a collision plugin given
// ([Plugin.WithCollision]) it stops bodies by its outline seen from above, what lies over
// [Spec.Clear] left out of it, and with the light given ([Plugin.WithLight]) its baked shadow
// is its own shape's. What its file glows with comes on at dusk, and the materials the game
// marks in it (model.Mesh.Marked) take its kind's [Wash]es, each building one of them: one
// model, houses of many colours.
//
// What a model's file says of its inside (model.Plan) the plugin stands it by: what lies in one
// of its rooms is lit as a room, by a share of the day and from dusk by the lamp hanging there;
// its panes (model.Mesh.Glazed) are glass it is seen into by where it stands whole and painted
// where it stands plainly, dark by day, lit as its lamps burn; and a door with a leaf is a
// door (below), the leaf swinging on the hinge the file hangs it by. Where the ground lies
// under its threshold a landing and steps of its footing's stone lead down to it, no higher than
// [Spec.Stairs], the door joined at their foot: straight out, along its wall either way or, where
// neither stands, winding round a quarter turn, the shape ending nearest what the door is joined
// to on ground a step stands on, clear of what stands for good, and railed where they climb high.
//
// A kind of [Spec.Kit] is assembled along its line's outline, whatever corners that has
// ([Row.Ring]; its rectangle without one): each wall as many bays of the kit's models as lie
// nearest its length, a storey's, the ground's and a door's ([Row.Doors]), a wall another
// building stands against and one too short for a bay rendered blind, and over the outline a
// flat roof behind a parapet or a hipped one, its slopes running in from the eaves as far as
// the outline lets them. Whole near it stands in its models; plainly at L3 and far off its
// walls are painted with their windows under the same roof. It is closed: no door of it is
// walked through.
//
// The walls are rendered in lime. A kind's buildings are washed in its [Wash]es by their shares,
// each picked by where it stands, and a kind of [Spec.Stone] has its plinths under the storeys,
// its corners and the frames of its doors and windows dressed in that stone.
//
// # A level's buildings
//
// A line of a level's file `{kind: house, mid: [x, y], size: [length, width], turn: degrees,
// floors: n, door: [x, y]}` is a building ([Row]); [Write.Spawn] takes every one in the Spawn
// section and [Write.Stand] stands one from the game's code. Over a board of a map's own cells a
// line `{kind: house, footprints: house}` stands every building the level's map tags
// building=house as one of the kind, by the outline, the storeys and the entrance the map gives
// it (mapfile.Footprints), a model turned to open its own door at the map's entrance, one
// assembled of a kit on the map's outline as it is, its doors at the map's entrances.
//
// # A door and a room
//
// A building whose line gives a door, of a kind whose Spec gives one its width and height, stands
// square to the board's square grid on whole cells, a room over them on [RoomStorey], entered by
// the door in the middle of the wall its line points at, its walls as thick as the Spec says,
// stopping a body at their faces, and a window of its storey too near the door left out. The room's
// floor lies as high as the ground in the middle of the door, level across its cells: dug into the
// ground uphill, the ground cut where it rises into it, on a plinth downhill; the storeys are
// counted from it. Its handle is a room of the interiors plugin (interiors.Room) under a
// light.Shelter: the sun gets in by the windows of its storey where the ground outside lies under
// their sills and by its door, its lamp, a plafond in the middle of its ceiling, burning from
// dusk; [Plugin.WithRooms] takes the keeper of
// the rooms, so a room an uncovered entity stands in opens before the cameras the [Settings] say
// and its lamp burns as its shelter says.
//
// Over a board of a map's own cells a building with a door stands on the walled cell the map
// maker laid under its outline (grid.Mapped.Walled), turned as it lies, its room on that one
// cell: its floor level, mapfile.FloorOver over the cell's ground, entered across the stretch
// the cell shares with the one before its door. One whose cell meets none stands without a door.
//
// # A model's rooms
//
// A model whose plan has rooms and a door its leaf hangs in stands its rooms on the board: on
// whole cells where it stands square to a square lattice, turned by quarters; hung on the
// lattice, a cell of its own a room, where it stands any other way and the board's grid is a
// grid.Roomed (a [Hung] entity a room: turned any way, several houses to a cell, a porch
// before a threshold over the ground); or over a board of a map's own cells on the walled cells
// the map maker baked under it a room each
// (mosaic.Baking.Models). A building standing is an entity carrying [Stood], and its insides are
// laid where its sector is held at the close scale alone (world.Read.CloseSectors): farther off
// it is whole, and a unit sent into it goes in by its door and stands on its ground floor.
// Each is a room as a house's is, its walls stopping a body at the
// model's faces, its floor on the storey of its cells its storey of the plan is, the top one on
// [RoomStorey] and those under it on the storeys before, three at the most; a door of the plan
// between two rooms of a storey leads between their cells, and each flight of its stairs is the
// cell.Stair of the floor it leads onto, in the cell it climbs in, its landings level; the
// doorways lie where the file has them (cell.Doorways). A room is lit by the sun
// through its panes and its door and from dusk by the lamp its file hangs in it. The steps
// before its door are walked: their landing is a floor before the door, on a map's cells on the
// porch baked there, come onto by them. Given the collision ([Plugin.WithCollision]) the walls
// between its rooms, the sides of its flights and of its steps and the holes they leave in the
// floors over them stop a body. [Types.Define] refuses a model of more storeys than a cell has
// or more than 32 rooms over them all; one whose rooms the board cannot take keeps
// its door and its lamps, and no one walks in.
//
// # Door
//
// A house's door is an entity of its own in its doorway, a piece of the house, or beside its
// building a part of its settlement where the house is a model standing no room, carrying what its
// kind's Spec.Doorway says besides (its roles, a collider for whoever comes up to it). It hangs
// as its [Leaf] says, open unless the kind starts it Shut or an effect turns it, its leaf
// swinging on its jamb in the time its Spec's Swing says, out before its wall or into its room
// where its Spec says Inward: under half open, the room's cell no longer leads out by it and
// no light gets in. It is a socket of the kind [Door]
// (world.Socket): told world.Joined as what a game says fits a door comes to lie within its
// Spec's Reach, a street by its outline, and
// world.Barred as another building comes to stand on its threshold or the ground there lies
// further over or under its floor than its Spec's Step. A door barred swings shut whatever its
// leaf says. Given the collision ([Plugin.WithCollision]) a leaf swung off its wall is a wall
// to a body: one in its way is pushed out of it as it swings, one walking into it stopped.
//
// # Holding the cameras
//
// [Plugin.Read] is what stands for the cameras (cameras.Config.Walls): a building's parts hold a
// camera's eye and stop its cursor, a house's rooms letting them in within their walls, under
// their ceilings and by their doors, their windows glass. A house an uncovered entity stands in
// opens round its room before a camera of the tactical view ([OpenRooms]) and one behind a unit
// ([OpenRoomsBehind]) where the settings say, never before one inside a unit: cut away there, the
// walls it shows the camera low where they stood, the others as high as the room, no roof and no
// storey over the one the entity stands on, it lets the cursor and the eye in; shut, it stands
// whole. An eye in a room sees it from inside, its walls
// and its ceiling, the world outside by its windows and its door.
//
// # Drawn at every level, an entity where its sector unfolds
//
// The plugin draws the buildings itself, from the file's lines, in the frame's light, the
// relief's shade and the air's haze ([Plugin.WithAir]): whole where the camera sees their sector
// at the close scale and at L2, among the figures, giving way to what is uncovered as the
// world's settings say (world.Write.GivesWay), a room's door open, the windows of its storey
// glass it is seen into by, and its inside drawn, lit by the sun where it falls in, a pane across
// it from an eye outside the day beyond it; plainly at L3, the same solids with
// that door and those windows painted, lit as the room's lamp burns, a house an uncovered entity
// stands in still whole; their bodies alone, their windows painted flat, under a level lid with
// the ground at the strategic scale. A wall another building stands against takes no windows.
// No sheet holds them.
//
// A building is an entity only where its settlement's sector has come near: the game's
// settlement, a field aggregate, gives itself [Raise] under its world.Unfold, and the plugin
// spawns the buildings standing in that stretch as its parts, each of its kind, standing for
// good (world.Fixed), turned (world.Stand), casting its shadow on the ground (light.Baked) and
// playing [BuildingRole], by which it goes as the sector folds. What a unit may not walk through
// is the board's: a map gives the cells under a building a kind no walker is allowed on, and a
// room's walls stand on its cells' edges but for its door.
//
// A building standing lies in the world by its walls' outline, of the kind [Outline]
// (world.Read.Outlines), so a road planned through it is told, and no tree grows on it.
//
// # Vocabulary
//
//   - [Raise]: the command a settlement gives itself under a world.Unfold to have the buildings
//     of the stretch unfolding spawned as its parts.
//   - [Leaf]: a knob, for an effect's Alter: a door hanging shut or open.
//   - [OpenRooms], [OpenRoomsBehind]: a player's settings, whether a house a unit stands in opens
//     round its room before a camera of the tactical view and before one behind a unit.
package buildings
