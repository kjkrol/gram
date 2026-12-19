// Package navigation moves entities along a MoveOrder's path across a board, re-pathing when the
// ground along the route changes, and carries out MoveTo commands for Selected entities.
//
// Its machinery is in plugins/navigation/internal: the order and its commands (order), the units
// of a tick (bodies), how they keep apart (spacing), the commands planning their routes
// (routing), their moves along them (traffic), the search (pathfind) and the routes drawn
// (routes); the types a game names are this package's by alias.
//
// # MoveOrder and Path
//
// A [MoveOrder] on an entity sends it to a Target cell and then through up to [MaxWaypoints]
// queued [Goal]s ([MoveOrder.Enqueue]); the order is removed when the last is reached. A patrol
// is a plan of two loops (plan.Steps): the unit carries a [Round] of cells and gives itself
// [Onward] for the next until [Arrived] comes, then waits. Its [Path] is the cached route, consumed
// step by step, planned again when the entity stands off it; its [Leg] is the single step in
// flight. A route is walked as the grid tells it (grid.Grid.Into, Through to the goal's place):
// straight from middle to middle on a lattice; over a map's own cells into each cell from where
// the unit stands, along the strips' lines, a waypoint passed as its cell is walked into, a unit
// standing beside the step it is on walking back onto it; onto, along and off a storey its map
// keeps only as the storey's nodes lead, priced and walked along its ways. A navigated entity
// carries a steering.Steering profile, which navigation asks for a heading and a top speed; a
// MoveOrder is put on by the MoveTo command, or by the game at spawn. Navigation goes every
// step at every level of the world's sectors but L6 (lod.Steady). Once a map's own cells are laid
// anew (grid.Mapped.Retell: roads built or razed), every unit under orders, wherever ticked,
// lets go of its step and its route and searches it anew from where it stands, a goal whose cell
// lies no more taken in the cell now at the spot it stops on, or at the place it was given for.
//
// # Spacing
//
// How units keep out of each other's way is the plugin's [Spacing] ([Plugin.WithSpacing]):
//
//   - [CellSpacing] gives a unit a cell to itself in each domain, as the board's Occupancy says,
//     on each of a cell's levels; a group sent to one cell spreads a unit to a cell each.
//   - [BodySpacing] keeps units apart by their boxes, several standing in one cell; a group sent
//     to a point is given its spots round it, a box and a gap apart.
//   - [AutoSpacing], the default, is BodySpacing when the world's largest box is at most a third
//     of a cell's shorter side, CellSpacing otherwise.
//
// Under either a unit routes over the ground alone, not knowing where the others stand, and learns
// of them only by touching them: a step into a held cell refused, or its box striking theirs
// ([Plugin.WithCollision]). Under BodySpacing it never moves into one it touches: facing into them
// it turns on the spot, and with its way straight through them it stands. What stands for good
// by an outline (collision.Outline) is no unit: a unit sent through it walks round its ring by
// the corners, and one sent onto it ends where it meets it.
//
// # Crowd
//
// How units get on among others is rules of the moment [Touch], which the plugin hosts: two units
// touching, handed to each of the two every tick they do, with whether each is on the move or
// giving way, allies or of one order, on the other's goal or near it, head on, with room to step
// aside, and whether the other lies ahead on the way the unit's route leads it, moves that way or
// is routed it too, trails someone. A rule's commands are carried out for the unit alone:
// [StepAside], [Detour], [Pass], [Hold], [Settle], [Stop], [Trail]. A Touch's words are of the
// unit — [PushedByAlly], [ReachedTheGroup], [InTheWay], [ClearsTheWay], [Blocks], [GoalTaken],
// [StrangerOnMyGoal], [WaitsFirst], [NoWayRound], [WaitedLong], [WalksMyWay], [Groupmate] — and
// the other's role is cond.Other.If(role). The plugin's own rules are StarCraft II's, but one of
// the unit's order walking its way is trailed, not gone round, one of its order pressing on it from
// behind or beside is its queue, not its way, and the group is joined round its goal alone; a game
// gives its own with [Plugin.WithCrowd], or adds rules obeyed by the roles its units play.
// Whatever the rules, navigation keeps the last word: a unit making no headway at the pace the
// ground lawfully leaves it, or the one it trails lawfully makes, plans afresh and, after a few
// stalls, stands where it is. A unit with a plan is told
// the facts [Blocked] (its words [Stuck], [Cornered], [StrangerOnGoal], [IdleAlly],
// [IdleAllyOnMyGoal]) and [Arrived].
//
// # The price of a step
//
// A route is the cheapest way over the cells: a step costs its length over the share of its top
// speed the unit keeps on it, as the board's mobility gives the destination kind on its level
// for the unit's domain at the step's slope (cell.Mobility, board.Read.Pace); a step the
// mobility refuses is never taken, and no step costs less than its length, so the grid's
// distance never overestimates. A slantwise step not along a way cuts the corner over the ground
// bare of it and costs that ground, so a road is followed round its bend. A cell under a raised
// deck has two levels, and a route goes by the unit's Z: onto the deck within its step, along it,
// off it only onto a surface within the step, under it only where the unit fits; a step across a
// railing is never planned. A floor come onto by a flight of steps within its cell (cell.Stair)
// is a step between two levels of that cell, priced as a slope as steep along the flight's
// length (board.Read.Climb) and climbed through the hierarchy too: the unit walks to its foot,
// along its line to its head and off it aside, far off as near, and across a room goes round
// the flights it does not climb. Between two rooms it walks to before the doorway, through its
// middle and past it (board.BoardRead.Doorway); a house's door is come to from as far out as
// its leaf swings. A room hung on a lattice (grid.Roomed) is a cell as any, its house's door
// one way more of the cell before it. A
// step along a deck's band is planned only for a unit no wider across it than the band's lane
// (board.BoardRead.Lane), onto a floor only for a unit it bears, through a wall's gap only for one
// the gap fits (board.BoardRead.Limits). A unit bigger than a cell is planned where its footprint
// fits: every cell of the footprint laid from a route's cell takes it on that level, a slantwise
// step's flanks too, and it steers to the footprint's middle, its cells' corner for an even side;
// it keeps to one level, off a deck's band and from under a deck too low for it, and holds the
// cell its footprint is laid from alone.
//
// A route once planned is followed: it is planned again when it breaks (the ground under it turns
// against the unit, a step is refused, the unit is pushed off it or strikes someone), not when a
// better way opens; a new order, a plan's step or a rule's command sends the unit on another.
//
// # Long routes
//
// A route whose ends lie at least From cells apart ([Hierarchy]) is climbed through a hierarchy
// of square regions of the board's cells, one a domain serving the classes of its units' bodies
// (the kinds of unit defined over the board, at most eight; a unit planned as its body's class or
// the nearest no laxer), instead of searched cell by cell: it costs at most a little more than
// the cheapest. A hierarchy is built a few regions a step once a far route is asked of it, asked
// or not after, and again where a cell's passage changes, the route searched meanwhile. The
// shorter routes, a party's read off its field, those round the units a unit learnt of and the
// routes drawn are planned as before, and a target no route reaches is given up without a search
// for every cell round it. Over a map's own cells (grid.Mapped) the regions are cut out of the
// squares the grid is indexed by, a cell in the one its middle lies in, and the side and the
// distance are told in those squares, a region 32 of them a side unless set; the grid's walks
// are worked out off the tick on one goroutine from the first Update, the far routes, the
// parties' fields and a first build waiting for them, and a hierarchy's file is read off the tick
// too, its regions' fingerprints found over the Updates meanwhile, the far routes waiting till it
// stands. [Plugin.WithHierarchy] sets the regions' side and the
// distance, or has every route searched; [Read.Hierarchy] says what was decided.
// [Plugin.WithCache] keeps the hierarchies in files between runs ([Cache]): read as a domain's
// is first asked for, written once built and appended to as regions are built again, so a run
// climbs its long routes from its first tick; over a map's own cells the grid's walks beside
// them, read at the start, written once worked out.
//
// # Levels
//
// Below L4 a unit walks its route cell by cell. One whose sector is ticked at L4 or coarser walks
// it far off once the route of cells it walks is spent: the same refined route, asked as any and
// climbed through its class's hierarchy (waiting for it while it is first built; hpastar's
// abstract graph is not walked), from the middle of one cell to the next as the grid tells the
// walk, each step at the share of its top speed the planner prices it at, out of the occupancy,
// the queue, the formation and the collision (sector.Abstract). Its sector ticked finer, it
// comes down at once onto the cell under it and walks its route on from there, or onto the
// nearest free cell taking it where that one is taken, its route asked anew. An aggregate
// (world.Aggregate) ticked finer than L4 comes down so and stands there, holding no cell, as
// long as it is unfolded (world.Unfolded) whatever its level, its order kept for its parts to
// take over with [Inherit] as they are made
// (kind.Entry.Told), each walking the route on from where it stands, and takes one of theirs
// back the same way as it folds; one a [MoveTo] or a [March] names by To is kept ticked at L3
// (sector.Keen) while an order aimed at it lasts, so those sent find its parts, and keeps after
// it the Keen it carried or gave itself meanwhile (world.Keen, world.Calm).
//
// # Commands
//
// A [MoveTo] sends every Selected entity of the player who gave it, those it owns alone, to a cell
// on a [Level], or with Append queues the cell behind their orders; a [LookAt] stops them and turns
// them towards a point. [Plugin.DefaultBindings] make a right click a MoveTo, Shift appending,
// and a right drag a LookAt at every move while the player has a selection (without one the drag
// is left to a binding yielding to it: the cameras' grab of the world); [Routes] has no key, the
// settings screen sets it.
// Driving a unit by hand is the driving plugin's, which [NewPlugin] takes: a unit a hand is on
// gives its order up.
//
// A [March] sends them as a MoveTo does, in a [Formation] its orders keep: in a [Column]
// ([ColumnOf]) each walks behind the one nearer the goal along the way there, as the way's cost
// orders them, near the one ahead of it no faster than they go and trailing none behind it; a
// closed column's head waits while a gap wider than the slack lets it closes, a second more once
// it stops closing, and the column with it. The plugin binds it to no key.
//
// # Renderer
//
// The plugin draws the routes: for every selected entity its goals, the entity's outline lying
// where it will stand, always, and its routes as thin lines over the ground while [Routes] shows
// them ([Write.ShowRoutes], [Read.RoutesShown]); [RouteStyle]
// ([Plugin.WithRouteStyle], [DefaultRouteStyle]) is the lines' colour and width and the goals'
// colour. Both are marks over the world (render.OnTop), under the selection's outline: nothing
// that stands hides them, a route drawn on the GPU hidden by the ground before it alone. A route is
// drawn whole, along the cells the entity will walk to its goal, for up to 16 entities at a time;
// past them, straight beyond the stretch its order holds.
//
// # Counts
//
// [Read.Counts] are what the routing did since the plugin was made: the routes searched, those
// climbed, those read off a group's field, the fields filled, the hierarchies' regions built, the
// nodes the searches expanded, the units come into the far mode and those come down off a taken
// cell; [Read.Reporter] is their line on the telemetry panel. A route
// asked again is answered as before, unsearched, while the board's passage stands
// (board.BoardRead.Passage), as it does while what stands on a cell sways.
//
// # Vocabulary
//
// Moments, for a role's rules: [Touch] (a pair, host.Met, its subject the other; its words
// [PushedByAlly], [ReachedTheGroup], [InTheWay], [ClearsTheWay], [Blocks], [GoalTaken],
// [StrangerOnMyGoal], [WaitsFirst], [NoWayRound], [WaitedLong], [WalksMyWay], [Groupmate]).
//
// Facts, for plans (told to a unit with a mind alone): [Blocked] (its subject whom it is blocked
// by; its words [Stuck], [Cornered], [StrangerOnGoal], [IdleAlly], [IdleAllyOnMyGoal]), [Arrived].
// [Round] and [Onward] are a patrol's: the plan's own command.
//
// Commands: [MoveTo], [March] (in a [Formation], [ColumnOf]), [LookAt] (a player's or an entity's
// own); [StepAside], [Detour], [Pass], [Settle], [Trail] (an entity's own, aimed at the Touch's
// subject, host.Aimed), [Hold], [Stop], [Onward], [Inherit] (an entity's own); [Routes] (a
// player's, a look).
//
// Styles, for a figure's Look on the world's atlas (Slot.Styled): [RouteStyle], how a kind's
// routes and goals are drawn, [DefaultRouteStyle] or [Plugin.WithRouteStyle]'s without.
package navigation
