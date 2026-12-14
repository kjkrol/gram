// Package underground digs what lies under the ground by one set of rules, package site's,
// whoever digs it: a level's file, a player with a tunnel in hand, a map maker.
//
// [NewPlugin] takes a world with heights, the board and the [Config]: where a structure may lie
// (site.Rules) and the kind of tunnel a player digs. A game defines its kinds in the Kinds
// section ([Plugin.Types]): a tunnel ([Types.Define] a [Spec]: whom its floor carries and how
// much it bears, how wide it runs, how much room lies over its floor and how it is drawn, its
// [Look]) and a chamber ([Types.Chamber]).
//
// # A structure is its parts
//
// A structure is entities lying under the board's cells, saved as any: a piece under every cell
// it runs under, its floor a cell.Floor sunk under the ground (a negative Height) with the room
// over it (Clear), on a storey of its own, so the ground over it stays ground and a bridge may
// stand over it; a tunnel's pieces are bands running from one to the next, a chamber's whole
// cells. A tunnel comes out square to its head's edge and runs straight through its first
// cell, its mouth framed, the way in open. Over them stands the handle, "<name>.whole", which
// takes its pieces with it as it goes (world.Whole).
// A unit walks in at a mouth and through on the floor, no taller than the room, and a body in the
// room is kept in by its walls, as collision reads them of the board; a camera riding it stays
// under the roof; the ground over a mouth is cut away, and inside the structure is drawn with its
// own lamps, lit by none of the sun, in its kind's Look: a road's tunnel, concrete and asphalt,
// unless the kind gives colours of its own, rough rock and timber sets for a mine. Each structure
// is a room of the interiors plugin (interiors.Room) under a light.Shelter letting none of the sun
// in, its lamps burning by day and night ([Roof]) and shining out by a tunnel's mouths after
// dusk, so whoever walks in it is lit as it is drawn;
// a game lighting what of a level's ground lies in its tubes the same hands [Roof] to the
// topography.
//
// # A level's structures
//
// A line of a level's file `{kind: tunnel, from: [x, y], to: [x, y], via: [[x, y]]}` is a tunnel
// from head to head turning at the cells via, `{kind: cave, from: [x, y], to: [x, y], depth: d}`
// a chamber under a rectangle of cells: [Write.Spawn] digs every one in the Spawn section and
// fails with the line of one that may not lie. On a board of a map's own cells `{kind: tunnel,
// storeys: true}` lays the map's tubes, the storeys its level keeps, as pieces of that kind, a
// whole a complex, walled along their ways, and drawn from inside as a lattice's are where a
// camera draws them at lod.L4 or finer: framed at each head on the ground, walled across at a
// dead end, a roof kept under the ground drawn over it as far as a man's height lets, what
// stands over lower ground drawn from outside as its cover of concrete, and a frame running in
// as far as the ground lies under its roof. A mouth stands open onto the tube: a level lays no
// surface over it. As the board lays its storeys anew (a road built or razed in the game) the
// wholes follow, one whose pieces stayed lying as it lay. Where the level's ground lays its
// tubes' floors, its roads' bands under the ground (mapfile.File.TubesFloored), a tube stands
// without a floor of its own.
//
// # A tunnel in a player's hand
//
// [Plugin.DefaultBindings] have Shift+T take a tunnel in hand ([Tool]); while the player holds
// it, the cursor lays it out ([Aim]), a left click marks a head ([Mark]) and a right click or Esc
// puts it down. The tunnel in hand is drawn yellow where it may not lie ([Plugin.Reason] says
// why), green where it may. [Plugin.Window] asks "Dig the tunnel?": [Dig] has it dug at the next
// step of the simulation, its heads levelled on the ground [Plugin.WithShaper] gives, [Cancel]
// digs nothing. A tunnel confirmed waits for its step in Resources.Orders, saved with the game.
// Over a board of a map's own cells the plugin binds none of it: a tunnel is dug there by the
// roads' tool.
//
// # Seen from above
//
// From over the ground the courses of the tunnels and the units in them are marks over the world,
// as deep as they lie, where the setting says ([Courses], under the settings' section Game;
// Settings.HideCourses); over a map's own cells the courses are its level's lines from afar.
//
// # Figures
//
// A [Figure] is a kind of structure in one piece: Define its Spec, its Look among it, on the
// plugin's Types, and, [Stateful] or [Ruled], its own effects and rules. [Plugin.Figures],
// called in the Stage's Figures link, hands them on to the world's figures; [Plugin.World] is
// the world they lie under.
//
// # Vocabulary
//
// Marks: world.Whole on a structure's handle, world.PieceOf on its pieces, world.Unseen on those
// under the ground. Knobs: light.Shelter on a structure's handle, [Roof]. Commands, a player's
// with the tunnel in hand: [Aim], [Mark], [Dig], [Cancel]; a setting's: [Courses].
package underground
