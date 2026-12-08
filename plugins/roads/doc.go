// Package roads lays roads by one set of rules, package site's, with a road in a player's hand:
// planned, priced, asked about and then built.
//
// [NewPlugin] takes the world, the board and the [Config]: what the game allows a road
// (site.Rules), the kind of road the tool lays and how wide, the Tariff pricing a plan, and
// whether the tool levels the ground and holds the game in the tactical pause. A road is a
// cell.Way laid cell after cell (board.BoardWrite.SetWay), a Graded kind lying as Transport
// Tycoon lays it, a track as the ground lies.
//
// # A road in a player's hand
//
// [Plugin.DefaultBindings] have Shift+R take a road in hand ([Tool]); while the player holds it,
// the cursor aims the road ([Aim]), a left click marks a point of its route ([Mark]: the first
// where it begins, every next one it runs to by the cheapest way, a point no way reaches not
// marked, the last again taken back), a left drag with Shift lays one piece in a cell toward a
// neighbour ([Piece], joining the roads ending at the cell), and a right click or Esc puts the
// road down. The plugin draws the road in hand over the ground as the levelling will leave it,
// green where it may lie and yellow where it may not ([Plugin.Reason] says why), the cells its
// levelling moves outlined and those something stands on marked in red. [Plugin.Window] asks
// "Build the road?" with what the road takes and what it costs: [Build] plans it anew (a plan
// the ground changed under is shown again and waits for a second Build, one levelling under a
// unit waits for the unit to go) and has it built at the next step of the simulation: every
// cell graded on the ground [Plugin.WithShaper] gives, then the ways laid, none on a bridge's
// span or a ford, which the road leads onto, a head's leading onto the span; a road along a road
// standing lays and costs nothing anew; [Cancel] builds nothing. Whether the tool levels the ground
// is the players' setting ([Levelling], the settings screen's); Config.MaxStep is the
// topography's Shaping.MaxStep, how far the ground round a graded cell follows; Config.InPause
// has taking the road in hand hold the game in the tactical pause, the players letting it go.
//
// # Over a level whose roads lie as bands of their own
//
// Over a board laid by a level whose roads lie as bands of their own (mosaic's), the plugin builds
// and razes the level's roads while the game runs. The road in hand lays a highway of the level's
// table: Config.Kind first, [Kind] choosing another of Config.Kinds (the window of them,
// [Plugin.Kinds], a button each). A left click marks where it begins and another where it ends,
// each taken to a road's end near it or onto the line of a road under it, which the road then
// joins; every click after them marks a point the road bends through, put among those marked
// where the road runs nearest it, and a click on a point takes it back. The road runs straight
// between its ends and through the points between them as a curve (centripetal Catmull–Rom), the
// cursor showing it through the point it rests on; a curve tighter than twice the road's half is
// refused. The road is drawn along its line, green where it may lie and yellow where it may not:
// off the level, shorter than 10 m, its bed standing more than 16 m over the ground or under it,
// running into a road beside it, crossing one or meeting it too near where another meets it.
// Once its ends are marked [Plugin.Bending] says what it takes, and its OK, or Enter, is [Done]:
// [Plugin.Window] asks with its length, the earth its bed moves and its price, and [Build] has it
// built at the next step. The road is kept in hand while the tool is ([Held]), the cursor over a
// window or not. Shift+X takes the [RazeTool]: the cursor points it at a road between two of its
// meetings ([Raze]), drawn red, a left click picks it and [Plugin.RazeWindow] asks, Build razing
// it at the next step. What was built and razed is kept in Resources.Edits and saved with the
// game; once built or razed, or once a game is loaded, the ground of the squares it reaches is
// baked anew on a goroutine of its own as the level was baked (Config.Baking) and drawn a moment
// later on the ground [Plugin.WithPatcher] gives (the topography's Write). The ground of a road
// laid out and planned, or picked to raze and asked about, is baked so before it is built, one
// at a time, and drawn only once it is: till then the road in hand is its band alone; built, its
// ground is drawn at once, or as soon as that bake is done. The level's cells are laid anew over
// the roads of each road built and razed in turn, never for a road in hand (mosaic's
// Regrounding.Cells, the board's Write.Retell), a load laying them as the game did: whoever is
// sent across the board from then on finds its way along the roads built, and none along those
// razed.
//
// # Over a board of squares or hexes, as lines of their own
//
// With Config.Table, what lies across each kind of road, a board of squares or hexes has its
// roads as such a network too: Config.Roads the level's own, lines in metres ([Lines] reads
// both from a file), Config.Cells the kind of cell each kind of road is walked as. The roads
// are laid out, bent, built and razed as above, and drawn as bands over the tiles with their
// junctions and roundabouts, as a [Look] says ([Plugin.WithLook], the scene's); the cells a
// road's line runs through carry its way wholly faded, so the board walks them at the road's
// pace and draws none. Without a table the roads are laid cell by cell, as the first section
// says.
//
// # Rules of the game
//
// A network's roads lie in the world by their outlines (the kind [Outline]), and a plan tells
// what its road would come to lie over (site.Estimate.Over, the word [Over]): a game's rule
// refuses a road through a building, or prices one through a wood.
//
// The price is the game's own work: Config.Tariff turns an [site.Estimate] into a number. The
// decision is its rules': every tick a plan stands in a hand the plugin's entity has the moment
// [Estimated], at once, in the tactical pause too, and a rule of a role the entity plays may
// answer [Refuse] with why; every road built has the moment [Built]. A game's own pass reads
// what was built from [Read.Built]. The roads confirmed and waiting for a step
// (Resources.Orders) and the receipts not handed out yet (Resources.Receipts) are saved with the
// game beside the Settings: a road confirmed in the pause is built, and paid for, after a load;
// a road in hand is not saved.
//
// # Vocabulary
//
// Moments, the plugin's entity's: [Estimated] (words [Levels], [Blocks], [Crosses], [Decked],
// [Longer], [Moves], [Over]), [Built] (words [Levelled], [Crossed]) and [Razed]. Commands, a
// player's with
// the road tool in hand: [Aim], [Mark], [Piece], [Kind], [Done], [Held], [Build], [Cancel]; with
// the raze tool: [Raze], Build, Cancel; a rule's answer to Estimated: [Refuse]; the settings
// screen's: [Levelling]. Tools: [Tool], [RazeTool].
package roads
