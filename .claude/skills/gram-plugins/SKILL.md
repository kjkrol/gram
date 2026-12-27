---
name: gram-plugins
description: Reference of gram's built-in plugins, one entry each — world (with entity, view, clock), motion (with steering), light, board (cells, units, standing entities, bridges, maps as files, gramap), topography, atmosphere, collision, navigation, selection, players and owner, dialog, cameras, driving, gravity, vision, bridges, underground, interiors, forest, buildings, roads, addresses, telemetry, minimap, bullet: how each is wired and in what order, what it rests on, its invariants, the user's decisions, the traps and the ideas dropped. Use when working in or with a specific plugin, before reading its code.
---

# gram-plugins

A plugin's `doc.go` says what it brings and ends with `# Vocabulary`, the authoritative list of
its moments, facts, knobs and commands (`go doc ./plugins/<name>`). The default keys, the
settings without a key and the house rules are `CLAUDE.md`'s; how a plugin is built is
`gram-plugin`'s, how it draws `gram-render`'s, its numbers the `gram-perf-*` skills'. An entry
keeps only what those do not.

The relief demo and the flat demo named below are gram-madeira-square's (`relief/`, `flat/`):
Madeira at 100 m a cell, gram's own examples till v0.22.0.

## Wiring

- `makePlugins` makes them in the order used: motion first, handed to whatever steers or pushes;
  the light after motion and before the board and the topography, which draw by it; the
  topography after the world, the light and the board; the roads after the board and the
  topography; the minimap after the cameras; the players last, handed every
  `plugin.CommandHandler`, whose `Tunable`s the settings screen lists in that order.
- `Update` as the relief demo runs it: bridges, world, light, motion, collision, gravity, board,
  navigation, driving, vision, atmosphere, selection, topography, cameras, minimap, players.
  Fixed: the light and motion after the world; gravity right after collision, the board after it;
  navigation before the driving; the topography once the world has moved, before the cameras;
  the minimap after the cameras; the players last (they fire `KeyHeld` and empty the queues);
  bullet (motion/bullet) before the world, its flight written before the world's step.
- One writer a seam:
  - `world.Z.Altitude`: the topography from the relief; gravity for a body carrying a
    `motion.Drift`, which gravity alone writes. With it the topography writes `world.Rest`'s
    `Lean` and `Bend` (2026-12-16): what rests by points of its model stands on what a mover
    walks there (a deck too), never on the highest ground under its box, and a look draws it
    whole leant; its cards and its shadows stand upright.
  - `steering.Pace`: the board's standing pass, from the game's `cell.Mobility`.
  - `steering.Driven`: the hand's part (`Ahead`, `Turn`, `Sprint`, `Face`, `Side`) the
    driving's, the eye's (`Look`, `Flown`, `Climb`) the cameras'.
  - `steering.Course.Speed`: steering; collision lowers it by an impulse's share, walls too.
  - `unit.At.Next`: whoever leads the unit (navigation its route's next cell, the driving the
    cell ahead, its own cell for a step within it), 0 while nobody does.
  - `world.Eye.Tilt`: the riding camera, given back on letting go; vision's cone and the
    first-person camera read one `Eye`.
- A plugin reading a component of a plugin the world may lack lists its `LoadComp` itself (the
  board `steering.Pace`; the topography `Course`, `Driven`, `Drift`), so a save loads either way.
- Kinds' templates: a plugin writes what it asks of them in `KindTemplates(r)` alone; the world
  calls its own and every made plugin's, in the order made, as the roster is first read, and
  refuses a write elsewhere and a plugin made after: make every plugin before defining a kind.
  `world.EntityTemplate` is the parent of `motion.UnitTemplate` and `board.StandingTemplate`;
  `board.CellTemplate` stands apart. Required of the game (`kind.Require`): `Position` of every
  entity (world), `At` and `Mover` of a unit (board), `steering.Steering` (navigation, driving).
  Brought (`r.Default`, dropped with `comp.Without[T]()`): `Velocity` and the effects' marks
  (world), `Shadow{Patch}` (light), `Course` of a unit (motion), `Lie` and `Shadow{Baked}` of
  what stands (board), `Collider` and `Physics` of a unit (collision). A missing requirement
  panics naming the plugin and its reason.
- Levels (`lod.Paces` through `world.Plugin.Pace`, `gram-plugin`), every system's: `Slowing(2,
  4, 8)` motion, gravity along Z, the plans, the effects; `Contact` (through L4) collision,
  vision, gravity across; `Steady` (every level but L6) navigation, a shot's flight (keen at L4
  while it flies), the light's sources, standing, occupancy, altitude, driving, selection,
  dialog, give, routing, shooting. Cells carry no `Base`, so no level; lookups by identity
  (`Seek`, a conversation's partner, a selected unit beyond sight) stay `All()` on purpose.
- What draws reads what was published once a frame after the ticks — the entities and views,
  the board's cells, the relief, the weather, the light, the minimap's marks, the telemetry's
  lines, a camera's `Snap` — never the live state; before the first publish, the live one.

## world, with entity, view and clock

- The ladder (`lod`): three scales of two rungs each, exact and coarse, and the omission: L0–L1
  close (`lod.Close`; a game enters it by setting the first two thresholds, a zero there meaning
  the scale is not used), L2–L3 standard (`lod.Standard`), L4–L5 strategic (`lod.Strategic`),
  L6 omitted (`lod.Omitted`). `Paces` has seven rungs, counted from the finest level any
  observer actually sees; `Plugin.Within(first)` filters a system's entities to one scale (it
  excludes the other levels' marks: goke has no OR), so a system of the close scale ticks only
  where someone looks closely.
- Sectors (`SectorsCfg{Buckets}` cuts the world; `Config.LOD` is its `lod.Ladder`; board/
  topography and motion/expanse have them): the supervisor runs once a tick after the clock,
  before the views. Per observer camera (`sector.Observers`, the cameras' but a `Whole` one's or
  a minimap's) it holds a level a sector from `lod.Ladder.At(camera.ScaleShown(nearest point),
  distance from camera.Viewpoint)`, the nearest point on the world's ground (`Write.SetGround`)
  for a camera whose lines of sight converge (`sectors_ground.go`, 2026-11-28: read at the
  sectors' corners, all once and then 64 a tick in turn, the height leaning between them; at sea
  level a perspective over high ground held its picture a level or more too coarse and unfolded
  no tree; a still row holds again only the sectors round a corner whose ground moved, so a kept
  row stays a whole hold's), wrap-aware (`Grid.Nearest`), coarser than a level past its
  `Ladder.Rings[level]` (`m/rings`, 2026-11-08; widened with the Sight by the camera's), finer
  at once and coarser only past `Ladder.Hold`'s hysteresis (a threshold by 10%, the Sight and
  the rings by half a sector), and no finer than Strategic where `cam.Visible` shows no part of
  the sector grown by that margin, but for the viewpoint's sector and its eight neighbours
  (2026-11-09: the perspective's scale falls with the distance all round the eye, a point behind
  it counted as one as far before it, and the orthographic one is one over the frame, so without
  the picture's bound a camera held a disc of fine sectors round its viewpoint, 150–700 on
  Madeira where it showed 25–35, and every forest in them unfolded: 20 000–30 000 trees), then
  grades
  it so neighbours both under L6 differ by one at most (a Chebyshev transform; L6 borders
  anything, else the lift would wake rings beyond the Sight) — the camera's view reads that
  graded level. The level ticked is the finest graded level of any observer, with none the
  ladder's `Unobserved` (zero: L4, a server's middle; a bench says `UnobservedL2`),
  lowered to a `sector.Keen` entity's level in its sector and the eight round (a shot in flight).
  Every sector begins at L6, so the first tick and a load wake everything near. Marks
  `sector.L0`…`L6`, zero-size, saved with the game, one on every awake entity; beside them the
  pace marks `Far1`…`Far5` (2026-11-04): how many levels coarser than the finest level any
  observer sees (`grade` returns it; `Keen` never lowers it; no observer → `Unobserved`) the
  entity's sector is, swapped in `move` with the level mark; `Pace(paces)` builds
  `Every[Far_k]` on them and `Never[L6]`, so time runs at full pace where the viewer looks most
  closely whatever the level, and a world nobody watches at full pace everywhere (the user's
  rule; the aggregates are its saving). A change of the finest level re-marks every awake
  entity (two archetype moves each; batching through goke's `Editor` is open). `Contact`'s
  "none" rungs are relative too: collision and vision run three levels deep from the finest
  seen.
- **What stands for good is asked of the world, by its outline** (2026-12-08, the user's
  design: outlines now, sockets next; moved out of the board the same day, which used nothing
  of it): `world/outline` knows geometry and the sector grid alone, the world owns one
  `Register` and hands it out (`Write.Outlines`, `Read.Outlines`, a reader a goroutine with
  its own scratch), the board and the plugins give a `Layer` its meaning (`uint8(cell.Level)`)
  and the kinds theirs. Laid by `roads` and `buildings` (each `Stood`, at `stand` and
  `Restore`), asked by `forest` (`Plugin.covered` in `planting.grows` and its fell pass).
  Indexed by the sectors a box covers, not by `Grid.Fit`'s tiers: a road across the world's
  middle would land in the top tier and be read by every question. The tiers say its level
  instead (`Read.LevelOver`, the sheets' rule). Derived, never saved: every owner lays its own
  again. An answer never depends on the level (a forest far off would plant on a road); the
  level is for what is held in memory and how coarsely it is drawn, each waiting for its first
  user (map parts read by reach; far forms of roads).
- **A socket joins an outline, never another socket** (2026-12-09): a street is joined along
  its whole side, which points cannot say; two things meeting at one place each put a socket
  into the other's outline. A join is a question (`outline.Read.Joined`: the ring before the
  socket, as wide as it and its `Reach` long, meeting outlines of the kinds `Fits` named),
  kept nowhere. An entity's socket is a component (`world.Socket`), not a register entry: who
  plugs one does not know its entity's id before the world spawns it. The world's `sockets`
  pass walks them as the register's count moves and asks those alone whose sectors' counts
  moved (`Joint.Asked` against `Read.ChangedOver` of `Socket.Box`; all of them after a load
  and as `Fits` or `Bars` is said), a new one the step after it appears (`Joint`, the world's
  own mark, saved, so a load tells nothing twice). A kind is a number the register gives
  (`outline.Kind`, `SocketKind`), what fits and bars a bit a kind; names stay at the
  registration and in the moments' words (the user's word, 2026-12-11: no maps of strings on
  the asking path). Walk links out of
  joins are not made: a house on a lattice opens its door itself, steps and pavements are the
  road network's own lines; they wait for a house on a mosaic or a bridge built in play, in
  the board. Sockets of things without an entity (a road's end) wait for their first user too.
  First user: `buildings.Door`.
- **A door is the visible face of its socket** (the user's word, 2026-12-09: "it can be opened
  only where the ground before it allows", meaning nothing in the way, so a house on a meadow
  opens). Two questions of one socket: joined (something fitting within `Reach`, a street) and
  barred (something of a kind `Bars` named on its threshold, as deep as the socket is wide and
  clear of its own edge by `thresholdGap`, or the ground there off its `Height` by more than
  `world.Socket.Step`; the ground is asked only as the outlines change). The world keeps both
  in `world.Joint`, exported for the plugin owning the socket to read. A house's door is an
  entity of its own, a piece of the house (`<kind>.door`): `Leaf` the wish, `hinge` how it hangs
  (`Turn`, 0 shut to 1); the `doors` system swings it shut where `Leaf.Shut` or `Joint.Barred`
  and, as it passes half open, takes the link out of the room's door cell or puts it back and
  shuts or opens the shelter's first opening (the door is laid first so it is always kept).
  The leaf swings out on its jamb (the user's word, 2026-12-09: a door opens physically,
  animated, outward, so "barred" means no room to swing), or into its room where the kind
  says `Spec.Inward` (the user's word, 2026-12-14: two ways of opening, a game using one):
  `Spec.hinged` hangs it off the wall's inner face with its way turned round, the one place
  the two differ, so nothing of it stands before the front. It is two things besides the
  entity. To bodies a wall of the collision's field (`leaves`, a `collision.Walled` given by
  `WithCollision`: aabbworld's `collide.FieldWall`, a segment at any angle, so the door always
  wins and a body in its swing is pushed ahead of it; the leaf stopping on a body or pushed by
  one was weighed and dropped, the user's word; kept in buckets so a body asks only the leaves
  near it; rebuilt from the hinges after a load). To the eye a draw of its own (`leaf.wgsl`,
  twelve floats a door, gathered a frame from the rooms of the sectors drawn near, the turn
  of those swinging from the frame's copy of `Plugin.swinging`): the user's word, 2026-12-09,
  a swing must not lay the buildings anew. The solids know only shut or open (`openStep` over
  the door's height, the inside's height under zero), changed as the door passes half open by
  patching the one house's floats in place at the swap (`render.Instances.Patch`,
  `stock.hang`), never a relay. The demo's key is Space: E and Q turn the camera. Water barring a door waits for
  Madeira. A door one side only: two sockets come with doors between rooms.
- **A wall built against another building is blind** (2026-12-09, the user's word): its
  middle a little out lying in another building's outline (`Plugin.blind`, a bit a wall, given
  the shaders in the bay, `blindStep`). A level's buildings lay every outline before any
  stands, so the first of two knows the second; one stood alone later knows only those before
  it. Far off the windows stay, painted flat and faded to the wall's share of glass.
- **The space holds no L6 entity** (the index, motion's rebuild and collision skip them), so
  asking it would never find them again: the sleepers are listed by sector, laid anew at the
  first tick and after a load (`restart`), and woken by sector. A top-down zoom across a
  threshold re-marks every awake entity at once (~200 ns each): known, not spread yet.
- The space reads the `Base` columns where goke keeps them, as runs (`world.RunOf`): motion hands
  it the runs it moved, collision those whose Caps changed or sweeps stretched, and the world
  gathers them anew after every Sync (`Clock.OnSync`; the engine hands `Update`
  `Clock.Settling(rc)`) and as a tick begins where a chunk's table changed (`TableVer`). Nothing
  else tells it of spawns, despawns or marks; queries read that grid till the next rebuild.
  Two layers (`f/space`, 2026-11-08, aabbworld v1.21.0 `RebuildStill`): the indexer runs two
  queries, the still (`Include[Fixed]`) and the moving (`Exclude[Fixed]`), both without L6,
  with runs and `TableVer` checks a layer; the still layer is indexed once and kept across
  `RebuildRuns`, pairs are moving×moving and moving×still, the still never pushed; a still
  box's Capability must not change between calls, so `Write.Restill()` has the layer taken anew
  (the collision calls it the first tick after a `Fixed` collider spawns and when a `Collider`
  is removed).
- Each plugin refuses the other mode's facts (a `Z` in a flat world) where it first meets them.
- `Scale.Figures` draws the figures bigger than life (boxes, heights, eyes); speeds and sight
  stay real.
- A camera riding `Inside` an entity skips that entity's figure in `Compose` by identity
  (`Fastening().Entity`), never by the eye's place in its box (the eye and the published box
  come a step apart while the unit runs); the shadow is cast before the skip. A solid
  (`Slot.Upright()`) or a card is the kind's choice in its `Look`; topography's units are solids.
- `world.Read.Tick(d)` makes every `host.Tick`: the Stage's one carrier (players and entities
  alike), the time, the seed, the roles, the clock's entity.
- clock: a plan written by hand (a test, a bench) does what the engine's wrapper does: `Update`
  under `Clock.Settling(rc)`, then `Clock.Replay` of the simulated blocks as the tempo says.
  `Clock.Behind` lowers a tempo above 1 after 30 slow frames. `clock.At` and `Every` go by clock
  time: a moment passed never fires again after a load.
- view: `View.Level(x, y)` is the picture's level: the observer's graded level shifted coarser
  by the camera's `LevelShift` (the frame budget's; a sector seen at L2 or finer is never
  shifted: what the player looks at stays full, 2026-11-04), a drawn sector to L5 at most, L6
  off the picture or past the sight; the tick never sees the shift. Behind the eye `ScaleAt`
  gives the scale of a point as far before it (`camera.InFront` says which side).
- The sheets of what stands (`sheet.go`, `sheet_gpu.go`, 2026-11-05; `Plugin.Sheets`, asked once
  by a ground's renderer that lays them in its constructor: the topography's on a lattice and the
  board's tiles, laid on a lattice alone; a level's meshes ask none, 2026-11-28: opened for them,
  every field was previewed for sheets nothing drew; a world none asks photographs nothing and
  records L4–L5 figures as blobs): `world.Fixed`, a zero-size tag goke
  refuses as a `Comp` (read it `OptComp[Fixed].Present` or `Include`), marks a kind standing for
  good: the board's `StandingTemplate` gives it (so `NewEntities` kinds and bridge decks carry it),
  bridge piers get it in their `Define`, units and `SpawnPart` never. Over the whole world lie two
  RGBA8 images a texel `Ladder.Texel` wide (zero: one over `Scales[L4]`, a sector's side over 64
  where that is zero too, raised to 4096 texels a side at most): `Sheet`, premultiplied albedo
  (alpha 0 = nothing stands), and `SheetRelief`, the top's absolute height as f16 in R and G and
  the normal in B and A; and their L5 halves. A sector a view draws at L4 or coarser is signed at
  the publish (count plus xor of a mix of id, L3 sprite, top and place of every `Fixed` in it;
  a thing across a border is signed into every sector it covers), a changed signature bumps its
  content version, and at most `perFrame` (8) sectors a publish whose painted version lags are
  photographed round-robin: the `Fixed` things whose kind declares no L4 look, and the parts a
  folding field snapshotted (`wholes.fold`, before `Fold`; dropped at unfold; point aggregates
  move, so none), each a dome `Altitude + Height·(1 − r²/2)` (a `Lie` flat at its top, turned to
  its heading) drawn into sector-sized scratch images with their own depth in two `Primed` passes
  (albedo, relief; depth = the top over the photo's highest plus `instance_index·1e-6`), copied
  into the L4 sheets with `CopyFrom`, the L5 halves drawn by a shader (mean albedo, mean top and
  normal over the texels something stands on); an empty sector that never held anything is held
  without GPU work. The photos are gathered in `Publish` (all sheet state on the game goroutine),
  cross to the frame through the double buffer, and are developed by `img.Defer` scheduled at
  `Swap` (not `Compose`: the world renderer is `Overlying`, composed after the ground; scheduled
  there every photo was recalled forever); one no frame developed is taken again two publishes
  later. A `Fixed` thing in a held sector loses its record when every view that sees it draws it at
  L4 or coarser (`figure.fine`), keeps it where another view draws it finer (`figure.sheet` skips
  it per view). `Read.Sheet()` (perUnit 0 till a sector holds a photograph: clients skip their
  sample), `Read.Painted(i)` (a held sector holding something, frame-consistent). A unit at L5 is
  its blob as at L4, thinned by `Keep[L5]`. `sector.Grid.Of` truncates, no float64.
  Tiles (`sheet_files.go`, `d/files`, 2026-11-06; `Config.Sheets{Dir, Keep, Version}`): the two
  sheets in 512-texel tiles `albedo-<tx>-<ty>.png` and `relief-<tx>-<ty>.png` beside `sheets.yaml`
  (version, per_unit, grid, sector, tile, space, the painted sectors with their signature and
  inked), read in `open()` with the uploads deferred and the L5 halves by `darkroom.halve`; a
  manifest of another Version, texel or world is ignored with one log line. **PNG is written
  through `image.NRGBA` over the bytes, never `image.RGBA`**: that one is premultiplied and the
  encoder divides every half-covered texel's colour by its alpha. With `Keep` a dirty tile (a
  sector in it photographed) is written 2 s after its last photo, at most one a second
  (`CopyFrom` and `ReadPixels` in the frame, `png.BestSpeed` in a goroutine, `.tmp` then rename,
  the manifest rewritten after each). `Swap` schedules `develop` only when photos wait, so `keep`
  re-arms the Defer fill while tiles are dirty (a workaround; `Swap`'s condition is the cleaner
  lever). `Benchmark_World_SheetFiles` lives in `plugins/world` (it needs the store), so
  `measure.sh` does not see it. The policy is the game's: a static world ships its tiles
  read-only (`Keep` false), a dynamic one writes them back (the user's word, 2026-11-06).
- Seams L3|L4 (`p/seams`, 2026-11-05): once a publish `sheets.begin` marks the sectors a view
  draws at L4–L5 with a neighbour it draws short of L4 (`sheets.ring`, the union over views,
  `tiling.Neighbours`); a `Fixed` thing is `alive` when some view draws it finer than its middle's
  sector (`renderer.alive`: its middle in the ring and its box grown by its longer side covering
  a finer sector, `renderer.drawn` giving the finest level short of L4 it covers; or its middle
  on the finer side with its box crossing into a sector drawn at L4+): it keeps its record,
  skips `kept` (never thinned), is stamped into no sheet, and `Compose` draws it at that finer
  level (`figure.ringed`). The L4|L5 seam is left alone. The plan's `neighbourChanged` hook went:
  the signature counts the things stamped, so a neighbour crossing the seam bumps the version
  once, exactly when the photograph changes; a hook on the ring set would have re-photographed
  unchanged sectors and, a pan moving the ring by a row (more than `perFrame`), flickered them to
  points. A world that never calls `Sheets()` draws a thing by a seam as before.
- Tiers and the handle (`t/tiers`, 2026-11-07): `sheets.begin` builds a view a table of the
  tiers' cells (`sheetFrame.tiered`, in the figures' double buffer; a 2×2 min climb from the
  sectors' levels, 4/3·n entries, no allocation warm) and a `Fixed` thing longer than
  `Read.Small` (a wall, a handle) or a piece (`PieceOf`) is drawn at its cell's level
  (`Grid.Fit` at the publish, O(1), nothing saved; `figure.ringed` now means "drawn at its
  cell's level") and photographed from L4 into every sector it covers; a piece takes its handle's
  cell (`renderer.homes`, a sorted id→slot slice rebuilt lazily at the first piece met; a piece
  whose handle is gone is judged on its own box); a handle (`Whole`) is skipped at chunk level,
  so it is in no figure list and no photograph; nothing living in a cell is thinned by `Keep`
  (its pieces would vanish one by one while the photograph waits); only a world with sheets uses
  the tier rule; the small things keep the ring rule. Trap: `sheets.wants` tests a box's four
  corners alone, so a long thing whose middle sector alone is at L4 gets no photograph there and
  stays alive. `Fit` costs ~27 % of a publish of long things (`Benchmark_World_Seams/long`:
  integer divisions a tier tried; an O(1) `Fit` from the box's first and last sector columns and
  rows is the lever).
- Banners and counts (`banners.go`, `p/far`, 2026-11-05): with `Config.Far` `Banners` (a setting,
  `ShowFar`), the loose units (no field, not `Fixed`) of one kind in one sector a view draws at
  L4–L5 whose kind declares a look at that level (`Atlas.declares`) are one group a view
  (`figures.far`, in the double buffer: a flat id list, a centroid, the mean box and `Z`), drawn by
  `Compose` through `s.point` as that look over the mean box, never thinned (gathered before
  `kept`); a kind without the look stays points; a unit another view draws finer keeps its record
  (`figure.banner`, skipped per view). `Read.Banners(cam, dst)` appends the frame's banners (ids
  alias the frame's buffer: valid till the next frame). Banners of a kind in neighbouring sectors
  whose units stand within `Config.Sectors.Small` of each other are one (`farJoin`, a union-find,
  across the torus's seam; `f/counts`, 2026-11-08). A banner is a badge (`f/badge`, 2026-11-08, the
  user's word: a disc or a diamond in the player's colour with the number inside):
  `world.BannerStyle{Shape, Size, Fill, Rim}` declared on the kind with `Slot.Styled`, each zero its
  default (a disc 14 px across in the kind's far colour, `Atlas.farColour`: the mean colour of its
  L4 look where it declares one, else its blob's; the rim a third of it), read once at `Atlas.Close`
  into a table a sprite (`kindBanner`, `Atlas.bannered`); a style alone makes the kind bannered at
  L4–L5 with no L4 look (the topography's rival walker). The badge stands 2 px over the top of the
  banner's drawn box, drawn through `render.Labels` with the number centred in it, white or black by
  the fill's luma, only with the counts on (`Config.Counts`, `ShowCounts`) and two units or more; it
  grows to hold its digits (`render.BadgeWidth`); `Banner.Reach` is half its width in shown pixels
  and `Banner.BadgeAt(cam)` its middle and reach in the camera's pixels; a folded aggregate with an
  L4 look is a banner of one, a badge without a number. A kind's points two or more in a sector get
  their count over the centroid the same way, no badge. Hover and the pointed commands still hit a
  bannered unit at its real place; only `Select` knows banners.
- Aggregates (`wholes.go`, 2026-11-04): `Aggregate`, `Field{Size}`, `PartOf`; the `wholes` system
  (after the moments', `lod.Steady`) reads each aggregate's level at its centre (`levelAt`, not the
  mark swaps: a spawn mid-tick has no mark yet), walks a field only where something may come of
  it (`findFields`, 2026-11-28: a block of fields marked L6, or L4–L5 with no sheets, is passed
  over but for its fields covering a sector besides their own, kept by the block's ids, archetype
  and `TableVer`, and for a field of a stretch standing; trap: a box laid round a centre in
  float32 spills an ulp into the next sector, so the spread ones are kept by place, not by
  block), keeps a world-made `stretch` entity per unfolded
  (aggregate, sector) with the fold's due time (saved; `Unfold`'s subject, which is how
  `SpawnPart{At}` finds the sector's `Box`), tells `Folding` to the parts whose centre lies in the
  sector, moves a point aggregate to its parts' centroid before `Fold` (`gather`, the space's runs
  re-gathered) and each step while it is `Unfolded` to the middle of its non-`Fixed` parts' joint
  box, its own size kept (`follow`, before `unfold`; `space.Move` only past `f32.Eps`; `f/band`,
  2026-11-08), and checks `Met` among the bodies carrying `sector.Abstract` only when a rule handles
  it (`meeting` entities remember a pair). `Grid.Cover` cuts a box by sector. A field's record keeps
  its own box plus `Size` in a side table; `renderer.over` picks per camera: the level read on the
  field box, drawn over it from L4 (the point path scales the look), over its own box short of it;
  seen wherever the field box meets the view, asleep too (the render query keeps L6 chunks carrying
  `Field`); never thinned, no shadow over the field; a box over 8×8 texels sums its inside a run at
  a time and weighs its rim alone. `Unfolded` (first Unfold → the step after the last Fold): a point
  aggregate publishes no record while it carries it, a field is published as one record per covered
  sector (`renderer.covers`), each at its own sector's level, none for an unfolded sector nor for
  one every view seeing it sees at a level its look declares `Nothing` at (2026-11-28: a field
  drawing nothing far off cost a record a frame) nor for one whose stretch is `Folded` till its
  parts are gone (the stretch outlives the Fold one step).
  `Keen`/`Calm` commands are carried in the despawn system. **goke's `Query.Seek` ignores a query's
  Exclude and tag filters**: what a Seek must leave out is read as an optional column (the minimap's
  marks, the keeping's release).
- The preview, a dry unfold (`preview.go`, `d/preview`, 2026-11-06): a sector waiting for its
  photo (`sheets.pending`) under a bare field stretch (no snapshot, no stretch entity: never
  unfolded, or not since the load) gets its parts without spawning them: `wholes` opens a
  preview (ids counted from 0xFFFF0000, at most `perFrame` a step), `Unfold` goes to the rules
  through the same RunWhere as a real one, a `SpawnPart` under a preview records a shot (Z from
  the kind's Spec — `ikinds.Kind.Z`, `HasZ` — Altitude `GroundAt(middle)`, the L3 sprite, Lie)
  instead of spawning, `foldPreviews` hands them to `sheet.fold(place, shots)`; a preview lives
  two steps; nothing is saved. **The rules cannot tell a preview from an unfolding**, so under
  `Unfold` only `SpawnPart`: a `Forbid`, an effect or a count there would run for the preview
  too. `Write.SetGround`/`Read.GroundAt` (the topography sets it after `SetLook`; 0 without): the
  world knows no ground and the shot needs the part's altitude.
- **A `Fixed` part stands on no outline but its own** (the user's word, 2026-12-16, after palms
  in Madeira's houses: the outline's ground is taken and a tree's crown must fit): a
  `SpawnPart` of a kind carrying `Fixed` whose box meets an outline in the world's register is
  left out without a log, spawned and previewed alike (`spawnSystem.taken`); a plugin laying
  its part's own outline says `SpawnPart.Outlined` (the buildings' `raise`). What moves is
  never asked. A game that wants its yards planted keeps their ground free before it stands
  what is outlined, by the word its rules are told (gram-madeira-square's `yards`).
- A part standing for good is set on the ground as it comes and when the relief's version
  changes, never a step (2026-11-08, `f/still`, `relief/altitude.go`): the parts pass compares
  each chunk's ids pointer, length, archetype and `TableVer` with the last step (the world's
  indexer's check), grounds a grown chunk's tail, a chunk whose table had a removal whole, and
  every part on a new relief version; `GroundAt` a part a step was 1.25–2.2 ms over 31 000
  trees. Pieces of a handle (`PieceOf`) are not parts: a deck stands on its cell, a pier keeps
  the bridges' altitude.

## motion, with steering

- It runs after the effects' pass: an effect on the steering tells the step it begins; what a
  rule of `Moving` or `Leaving` puts on or takes off lands with the next step's effects.
- The velocity pass scales the speed by `steering.Pace`, so a speed is asked before the ground's
  share is applied (navigation's `Trail` divides by the unit's own share).
- The move query excludes `Fixed` and so does `held` (`f/space`, 2026-11-08): what stands for
  good is never stepped, its boxes are the space's still layer.

## light

- The plugin declares and publishes; the lighting is render's (`render/internal/compose`:
  `lighting.go`, `bake.go`, `cast.go`).
- The bake: nothing over a hex relief or without a sun; level ground is baked only while a
  `Baked` block stands, which gives a flat board its towers' and bridges' shadows; a bake asked
  before the frame holds the heights plans the whole anew.
- A picture's lamps are a grid over what its camera sees (`render/internal/light/grid.go`: 64
  by 64 cells a power of two wide, six lamps a cell, the weakest giving way), in the frame's
  image `Lights` over the shelters' rows; laid anew only as the window crosses a cell or a lamp
  changes. A frame's images are full at nine, hence one texture for the lamps and the shelters.
  `lampLightAt` counts every lamp, `lampLightUnder` those under one shelter (the figures under
  a roof), `lampLightIndoors` those under any (a room's walls, which know no row of their
  own). A lamp `AtDusk` is dimmed on the CPU before the grid is laid.
- A shelter with a lamp spills it by every opening that lets through (`shelter.go`, `spill`): a
  cone lamp of the open air in the opening, `AtDusk` whatever the shelter's `ByDay` (by day the
  sun drowns it), so the ground, the walls and the figures outside take it with no shader's
  help. The way out is the right of A to B: an opening made with `Facing`.
- Which lamps a camera is lit by and which cast is the ladder's (2026-12-12): the features
  "Lamps" (shine to L3, cast to L2) and "Shadows" (a thing's own shape to L2, a patch to L5),
  the level a lamp is shown at the finest its light falls at (its place and the corners of its
  reach, so one just off the picture still lights it). `Publish` picks them for every view
  (`render.Lights.Seen`, by `world.Read.Viewers`, since a view of a world of no sectors names no
  camera); a camera that is no view of the world's is lit by every lamp, none casting. This is
  what keeps a town's windows seen from far up out of the grid, where a rule of a reach under
  a quarter of a cell did. The world caps a figure's cast by `Lighting.Casting(level)`.
- "Shadows follow the frame budget" (`AdaptShadows`) makes the light a `cameras.Lever`: as the
  rate falls it drops the lamps' shadows first, then bakes coarse; back the other way.
- The blocks go a set a sector (`Lights.Casts`, `d/shade`, 2026-11-07), each with a running hash
  and a version, so the baker bakes anew only the tiles a changed set's shadows reach; a thing
  with a `Lie` is one lying block (a bridge's handle), so the baker joins nothing (`t/whole`).
- **A block of a shape** (`Shadow.Shape`, `Shapes`, 2026-12-16): the same block, its box
  the shape's reach about its middle, so the tiles made dirty and the blocks picked a tile
  are worked out as ever; the baker draws its triangles thrown along the light
  (`bake_shapes.wgsl`), a draw a shape, in the min blend the blocks' quads are. How high its
  shadow stands over a point is the shape's top less the height of the corner thrown there
  (exact for a prism). Its edge is as hard as the shade's pixel and a part thinner than a
  pixel (a sail) falls between them: no penumbra, which a block has.
- Every shadow keeps to `render.ShadowReach` (CLAUDE.md, 2026-11-10): the live ones in
  `Distant.ShadowOf` and `Lamp.ShadowOf`, the baked blocks in `bake_blocks.wgsl` (the quad walks
  the shadow's line to the ground as the relief's march does, never past six heights), the
  clouds' slant in `air`. Before the rule the blocks' quads ran to the map's lowest ground
  (28 km at sunset on Madeira: the bake stalled the frame at 18:30) and the cap lived in three
  places under three names.

## board

- **The `Map` contract is a customization point for games, not plumbing**: a game gives its own
  map through `WithMap` (the topography is one, the board's windy map another). Its methods stay
  where no plugin calls one; never treat them as dead code: a point with no example gets one
  under `examples/` (`examples/board/custom-map`, `ExamplePlugin_WithMap`).
- **A level's geography may be a map in files** (`geography:` in the level, `geography.go`,
  2026-11-21): a second source beside the level's own relief and ways, never their
  replacement; the legend's drawing and the entities stay the level's. It turns the map into
  the structures the level's own entries become (`roadPath`, a river's cells and nodes, the
  kinds under the drawing) and runs the one code after: the same network, the same "a road
  over a river", the same `graded`. The map is in metres, the board in units: every place and
  width goes through the world's scale. `board.Level` stays the one level
  out of a file; `mapfile.File` is what it takes its ground from.
  A river's width (2026-11-22) is its line's `width` tag, metres, a point's spread over the
  cells as a path's marks are (`stretch.across`); the table's `width` is the level's, in the
  world's units, as a path's own.
  A line's bridge, tunnel or ford (2026-11-22) becomes the row a file would write
  (`leveler.make`: YAML parsed into a node, waiting with its feature's name for the errors) and
  two paths of two cells leading onto it, so `bridges`, `underground` and a game's fords read
  it unchanged; the board still knows no bridge. A square board asks the map's heights at its
  corners alone, as a relief in numbers answers: bilinear between them, a cell graded level
  was level to a float's last bit only by luck, and a deck at its head's level sank under it.
- **A map in files is OpenStreetMap's as it is** (2026-11-24): a feature's `Kind` comes of its
  tags and shape, the roads of the network are the roadways and the pedestrian streets, and a
  way to walk is no road: pavement lines and crossings share the roads' points, and laid as
  roads they cut them at every crossing and broke the junctions (the mosaic's proof, its
  first try). A road carries its lines' tags of the closed list (`mapfile.Keys`), and two
  lines are joined only of the same tags, as two sections of a road are two roads.
- What draws reads the cells as published (`Read.Drawn`, `Read.DrawnHeights`), a cell copied
  where its version differs.
- `grid.Grid` knows its own neighbours; nobody else writes a table, a bit or a vector of them.
  Bit i of a `cell.Links` is a cell's i-th neighbour (32 bits, W4). A hot loop walks
  `Degree(c)` with `Toward`, which allocates nothing and beats `Neighbors` on every grid;
  `Neighbors` is for the rare callers. Machinery that walks neighbours speaks the core alone
  (`Degree`, `Toward`, `Back`: which of its neighbour's own a cell is, never `Opposite`,
  `StepOf`, `Portal`); what is a lattice's by nature (the tools and their `site` planners, a
  band's straight run, corner cutting and `DiagonalNeighbors`, footprints, the relief's corners,
  the painter, HPA*'s layout on `Coords`) takes `grid.LatticeOf` once where it is made and does
  nothing, or refuses, without one. `LatticeOf` asks a wrapping grid (`BoardRead`, the drawn
  board) for its own through `Lattice()`: a bare assertion on `*BoardRead` is false, and the
  finder fed one cut no corner. On a lattice the core's numbers are the directions' own, so
  the same routes (`TestRoutes_AsPinned`).
- **How fast a unit goes is the game's `cell.Mobility`** (the user's design, 2026-10-28): a
  step's share of top speed in [0, 1], 0 refusing it, 1 full speed and nothing faster, factors
  multiplying, neutral 1. Given beside motion (`WithMotion(m, mobility)`; `NewUnits` panics
  without it), it is read through `cell.PaceOf` by the planner, the standing pass and the driving
  alike, at the slope of the step to the neighbour the unit goes into, so what the planner allows
  the unit walks. Steep is the relief's (`Map.Rise`), never a kind's; what it does to a unit is
  the mobility's.
- **A floor carries its own step** (2026-11-13): a tunnel climbing more a cell than a step
  was no way to a route, and a floor of a kind not `Graded` was priced by the ground under
  it, a cliff under a bridge over a ravine (a `Graded` kind reads no slope at all, so the
  built-in decks never showed it). `board.Read.Pace` and the standing pass's pace take
  the floors' own heights over the run of the cells' middles (`BoardRead.rise`, `ledRise`: by
  the level the unit stands on, from the band's own cell where it crosses a corner of
  another, off a deck onto its head and onto a floor beginning there); `pathfind.price`
  prices a slantwise step on a deck as the deck's. A floor's top is its middle's:
  `Footing().Surface` grades a raised band as a sunk one, to the ground at the shared edge
  where it ends, `stoodOn` and the finder's `levelOf` allow the band's dip at its low edge
  (`terrain.Read.Dip`, `pathfind.Storey.Dip`), and `pathfind.passes` lets a floor running on
  climb and be stepped onto and off at its ends, the pacing judging the slope. A solid kind
  of no height stands no higher than the underside of a deck over its cell
  (`field.underDecks`). `rise` and `ledRise` ask `Storeyed()` first: read for every unit a
  tick, the floors' lookups cost 6–12 % of the navigation's tick on a board with none
  (measured 2026-11-16). A route that avoids a structure it should take: probe the steps one
  by one (a unit from head to head) before blaming the prices.
- **A flight of steps within a cell** (`cell.Stair`, 2026-12-17, the user's word: stairs are a
  flight inside one cell joining a floor to the level under it): a component beside the floor
  on its entity, not a field of `cell.Floor` (a field would change every game's save and widen
  every cell the walk reads). `terrain.flights` gathers them by cell into a table of their own
  (`flightAt`, `Flights()` false on a board of none, so `OnStair`, `climb` and the finder's
  questions cost nothing there) and fingerprints them into the cells' passage. Over the band
  `surfaces.stairs` stands whoever is on it on the flight, the floor it leads onto open over it
  but at its head; the standing pass paces it as a slope (`Read.Climb`) from as the unit's front
  comes onto it, else a step's rise taken at a run lifted it in one tick. The pace is Tobler's
  on that slope, about 12 % of the flat's up a house's stairs: whether stairs keep a pace of
  their own is the user's to say.
- No share exceeds 1 (`Define` refuses a kind admitting someone at no pace or above 1, `PaceOf`
  panics naming the kind): the planner's h, the grid's distance, rests on it.
- `cell.DefaultHiking` is Tobler's hiking function cut at the flat: a descent never quicker than
  the flat, `Air` free over anything. A game's own domain bits tell its classes of unit apart
  (the relief demo's `HighlandDomain`). A save from before the shares holds costs where shares
  are read and panics at its first step.
- `unit.At.Next` is the cell the leader steps the unit into; the standing pass prices that step's
  slope while the heading lies within a quarter turn of it, else the step toward the heading's
  nearest neighbour. A unit cutting a corner of a slantwise step stands in a cell its route
  never priced, so navigation leads it through that corner as within it (`Next` the corner
  cell, the level pace): priced as the straight step out of the corner, a refused step gave
  pace 0 and no stall, and the unit stood for good (2026-11-02).
- Every cell is an entity for good, with no `world.Base` (out of the space): `Plot`, `Ground`,
  `Way`, `Built`. `Ground` is kept apart from `Plot` so an effect ending restores the kind alone.
  A state of the ground is an adjective (an effect), the kind the noun; what lies on it a cover.
- `Version` and `CellVersion` count every change, an effect's only as it begins or ends and only
  one the terrain changes under (shown as a cover, granting tags, turning `cell.Ground`, `Floor`,
  `Wall`, `Rail`), never one turning another knob alone (`weathering.Wring`): each change
  repaints the topography's surface.
- `Passage` and `CellPassage` count only what a step reads of a cell: its ground's and its way's
  kinds as a step meets them (`Allows`, `Solid`, `Graded`, `Pace`, `Paces`; the ground's own
  apart, since `Bare` prices a slantwise step off a way), the way kind's name, `Width` and
  `Links`, `Built` whole, its heights (`Touch` always counts). `Veil`, `Veils`, `Height`, `Sway`,
  `Takes`, sprites, a ground kind's name, a way's `Fade` and `Mix`, labels, roles and markers
  move the `Version` alone. Whatever changes what a search reads must count in `Passage` before
  navigation's next search.
- Trap: the passage reads `Built` from the store, never through `Read.Built`, which `t.built`
  gates till the gathering ends.
- Its rules run after collision: `unit.Fallen` never in the air nor on a deck; `cell.Now` only
  while some rule of it exists. One kind of places a rule.
- Standing entities: a `Velocity` among the extras gives the way a ford runs (its `Dir`); a
  ford's `Floor.Pace` 0 is the ground's, of several floors the fastest; a fence is a band at the
  ground's level with a `Rail` (slanted walls in collision's field, a barrier for what drives,
  cleared by a leap over its top, never planned across); an effect opens one (`Alter` a
  `Floor`'s `Allows` or a `Wall`'s `Keeps` to 0). `Built.Over` puts the floors' domains on and
  the walls' off in `Kind` and `Bare`, so the planner, the driving, `Fallen` and collision's
  field all see them.
- Limits beyond the kind (`BoardRead.Limits(c, d, deck)`, `Limited`): a `Floor.Load` counts on
  a raised deck's level, and on a lying floor only where the cell's ground and way would not
  carry the domain (a rope's span, not its heads). A `Wall` with a `Gap` leaves its domains in
  `Kind`, so readers of `Kind` alone (`Fallen`, traffic's route re-check, the driving, spots)
  see the gap open to everyone. Of several entities on a cell the strongest floor bears (0
  wins) and a gap stays only where every wall has one, the narrowest. Collision holds a gapped
  wall's cell solid only for a box whose narrower side or height does not fit, so it never
  stops whom the planner sends through.
- `Units.Define` notes its kind (`UnitKinds`, in the order defined): navigation's classes.
- Footprint (`WithFootprint(cells)`, `DefaultFootprint` 3): a box past a cell takes the fewest
  cells a side holding its longer side with room to spare (`unit.Footprint`), slack for
  collision: a box exactly as wide as its cells froze at a passage's mouth. An even side is laid
  from its cell right and down, its unit standing on the shared corner (`unit.Place`,
  `LaidFrom`); the keep, the standing pass and `At` read the cell through `LaidFrom`. Hex has odd
  sides only. `Railed` says whether a railing runs along a cell's own band.
- A bridge's head band runs from the middle of its flat tile into the bridge alone, no railings
  on it. A bridge breaking the rules panics as a fresh board is first gathered (a map's file and
  line); one broken later is not built, said in the log.
- Occupancy: every unit holds the cell it stands on, on its level (a walker on a deck and one
  under it share a cell); one mid-step holds both cells and is left to navigation.
- **A board over a map's cells** (`grid.DefaultGrids.Mosaic`, 2026-11-26, stage W1b): the
  grid is the level's cells read whole at the start (the island's 407 342, 14 M corners: about
  1.1 s on eight cores, ~180 MB), every cell an entity at Setup as on a square board; a cell's
  middle is the level's (stage W6a: halfway along a strip's line, else its outline's deepest
  place; the anchor, the cell's westmost point, stays its identity in the files alone: at a
  strip's end, up to 400 m from its other), `CellAt` a square of 32 m of the index then the
  outline (a place on an edge two share is the cell a ray across leaves it in, so none is in
  two), `CellSpan` the index's side; since W4 its neighbours are the level's, in the level's
  order (`Back` from an index built as it is read, `StepOf` middle to middle, `Portal` as
  kept). A portal is the
  longest stretch both outlines share, worked out of the two rings alone, never by probing the
  plane across an edge's middle (a run's last edge reached past the border, 260 m off at a
  point-toucher): rings agree only within a centimetre (straightened to a millimetre, float32
  at 48 km), and an edge of one leaving the other within that slack ends a stretch at a corner
  of one alone, so its ends are snapped to a corner of both, the least within the slack. The
  bake works it out on both sides and keeps the lesser number's for the pair (`pair`): each
  side's own told other ends for a ring all round, cells met at several points and ends among
  corners a centimetre apart (436 pairs on the island). Both ends pulled to one corner make
  a point up to 2 cm, else the ring's rule: five pairs of the island had ends at one place and a
  width. A foot is kept a millimetre short of its line's end as a float32 sum makes it: floored
  to centimetres from the bake's float64 length it lay a hair past a reader's sum, and a walk
  looking for a piece within the feet found none and took the line's start (82 m off on the
  island). A strip's line (`Mapped.Way`) is the
  rules' (`site.Board.Ways`, through `board.bin`), never worked out of the outline: the bake
  reads the board from the level's files. `Lay` takes the
  kinds from the level's `geography: board:` table and the drawn surfaces' from `surfaces:`
  (`Read.Surface`, the topography's colours); a level of its own ground, kinds or ways is
  refused there, and so is a world whose unit is not the map's metre. Saved whole (stage W2):
  what `Lay` laid besides the cells (`Laid`, kept as the Settings are, else a load drew the
  ground black) and the grid's number (`Mapped.Geometry`) as a gob target of its own whose
  `GobDecode` refuses other cells: the refusal must come as the resources are decoded, before
  `ecs.Load` puts the saved cells' entities over a grid they are not of; the engine ends the
  game on any load it cannot carry out.
- **A walk through a map's cells** (stage W6b, 2026-11-27): `Through` keeps to a strip's line,
  leaves it abreast of where it goes within the stretch's `Feet`, and crosses through the
  stretch the two cells share, never its chord: a stretch bends (a strip's side 140 m long, a
  ring round an island) and its chord lies tens of metres off it. The stretches and each
  step's length are worked out as a cell is first asked for (`stretchesOf`, `runsOf`: 12 B a
  neighbour; worked out as the grid was read they took the island's read from 1.1 s to 6 s): a
  portal's end lies on its cell's outline, one of the two often on an edge, a corner of the
  other cell alone, and their order is no ring's, so the way round is the one lying on the
  neighbour's outline. What still strays (2 % of the island's walks past 0.25 m) are the legs
  between a line and a stretch across the bays of a verge's ragged outer side or a junction's
  middle that is not convex, nothing working an outline out as it walks; and, to 83 m, a walk
  whose `Feet` lie at its line's far end from the stretch they are of. `Into` is the walk on the
  way (stage W6b, part 2): along the line only till the stretch lies beside the walker
  (`besideSlack`: a stretch's `Feet` may be one place, which no walker stands at, and one going
  along to it from 1 cm past circled it), then across. A cell of no line is crossed straight
  where the way to the stretch keeps within its rings (`clear`), else by its middle where both
  ways by it keep within too: a junction's middle is not convex, a straight crossing from an
  arm's mouth cut the verge between two arms and the replan from the verge walked back the same
  way; a bent strip's middle may lie outside it. Neither keeps within a cell not star-shaped
  round its middle (a verge reaching into a junction's bay), nothing walking its outline.
- **Units over a map's cells** (stage W5, 2026-11-27): the square game's walker unchanged, its
  level's rows naming a cell by a place `[x, y]` in metres (`leveler.placed`, the lattice's
  `[column, row]` untouched), standing at its cell's middle. Any number a cell
  (`cell.MultipleOccupancy`, the user's word: cells of 4 m to 400 m), bodies kept apart by
  collision among themselves: `WithCollision` hands collision no field without a lattice (the
  user's rule: collision does not stand on Voronoi; the field's generic path would have tested
  every cell under every box a tick). `CellSpan` read by the occupancy's keep and place, the
  standing pass and the altitude pass is the index's 32 m there: past it a footprint is laid,
  odd on a grid of no corners, so off nothing; no unit is that big. A unit stands on the ground
  as drawn where it stands (the finest mesh read there, coarser away from every camera) and
  steps or falls onto the finer one as a camera comes near. Trap: every pass asks the cell and
  the ground under a unit's middle (gravity, the keep, the standing pass twice with a log, the
  driving at its middle and ahead, the light, the billboards), each a polygon or a triangle
  found through memory far apart: a thousand walkers spent 11 ms a tick so. `Mosaic.CellAt`
  keeps the places asked lately by their bits and tests an outline by its edges across the
  index's square alone, their corners copied together (`band`, made as a square is first
  asked); the mesh's `Ground.HeightAt` likewise while the meshes read stand (`reading`), a
  bucket's triangles' corners together (`near`). Both answer bit for bit what the whole rings
  and the mesh did; a hint of the cell found last would make the answer in a sliver two rings
  share within their centimetre hang on what was asked before, so none is kept. A cell's level
  (`Relief.Altitude`, a step's rise, the pace, a route's price) is the map's own height at its
  middle (`Mapped.HeightOf`, stage W6a), never the ground read there: read through the mesh it
  moved as the cameras did, a cell far from them answering from the coarse ground.
- **A hex board keeps to a rectangle** (the user's word, 2026-11-21: the parallelogram was a
  bug): every other row half a cell east. A cell's id stays axial and so does all geometry
  (`CellCenter`, `CellAt`, `Step`, `Offset`); only which cells exist and their numbering
  changed: column `q + ⌊r/2⌋`, `Coords`/`At` a column and a row, `Ordinal` row by row. So
  `Offset(i)` is no difference of `Coords` on a hex board: find a neighbour with `Toward`,
  never by adding to `Coords`; a line of cells down a column zigzags, a straight one runs
  along a direction. Whatever keeps a table a cell (the tiles', the painter's and the grid's
  shaders, the relief's corners, the hexes' shader) finds a cell's slot by its column and row
  and its place by its axial pair: `tableOf` and `axialOf` in the shaders. Wrapping along y
  needs an even number of rows.
- **A hex board's hem** (the user's word, 2026-11-21: the rectangle is filled): the cells
  beside the board, cut to the rectangle it keeps to (`relief.HexRim`), are drawn and have
  ground but are no cells: nothing stands, walks or is selected there. One rule in three
  places, changed together: the tiles' shaders draw a hem cell as the board's nearest
  (`hemmed`, under the board's own cells), the relief gives it ground from the corners it
  shares with the board, the rest at their mean (`Relief.Hem`, `hemFacet`; the walk along a
  ray stops at the rim's top and bottom, which cut triangles), and the hexes' renderer lays
  it as an instance like a cell's, its corners clamped to the rim in the shader (`U.Rim`),
  walls down the edges that lie on the rim. A wrapping board has no hem.
- Maps: every other row of a hex drawing is indented; `relief` is `cells` or `corners`, in metres through `world.Scale`;
  a river flows down in the order its points are given; with a relief every cell of a `Graded`
  road lies level or on an even ramp by its corners on either grid (`ground.RoadFits`; on a hex
  relief by cells the cell where level ground turns into a ramp bends, so a climbing road leads
  onto a bridge or a ford); the shaping (`relief.KeepRoads`) takes back what would break one and
  the bridge tool refuses it; every error names the file and the line.
- Maps of the Earth are made by `gramap`, in gram-madeira-square (its own skill there): it
  writes the level's file above and plans its roads, bridges and tunnels by the `site`
  packages; it stays general, what stands on a built cell being the game's Unfold rules (the
  user's word, 2026-11-06).
- The board's field (collision's `Field`) and cover (sight's) read the cell entities whenever
  asked; nothing copies them.
- The flat board is drawn on the GPU from an image of its cells (`look/tiles.go`): the CPU writes
  the cells' data, the shaders work out the shapes; a changed cell is rewritten with its
  neighbours, all of them past an eighth. Nothing is composed on the CPU: a camera without
  `Rays`, or a board of no world, draws nothing. The tiles' shaders decode the sector's level;
  from L4 they lay the sheet's albedo (`world.Read.Sheet`, `WithSheet`, the method `standing`)
  flat under the tile's own alpha, in the plain pass and the full one alike: one image a draw,
  the L4 albedo while any sector seen is at L4, the L5 half at `perUnit/2` when all are at L5.
- A unit carrying `sector.Abstract` (2026-11-04) gets pace share 1 from the standing pass
  (`moments/standing.go`) and the occupancy's keep (`occupancy/keep.go`) re-enters it into no
  cell; a chunk carrying `sector.Abstract` or `world.Unfolded` gets no standing rules and no fall
  log. `occupancy.PlaceSystem` (before standing) moves a part or aggregate holding no cell yet,
  laid where its domain may not stand or on a held cell, to the nearest cell taking it within
  three rings: the library's answer to parts spawned by offset.

- An unfolded whole holds no cell (`f/band`, 2026-11-08): the occupancy keep's release reads
  `Unfolded` as an optional column (`leaving`; a `Seek` ignores Exclude) and treats such a whole
  as gone; the place system, on the first cell found taken in a step, releases the cells of
  everything gone and tries again (a fold despawns the parts in the step the whole loses
  `Unfolded`, and the placing runs before the keep). Test `unfolded_test.go` through a real stage.

## topography

- Made after the world, the light and the board; refuses a wrapping world; hands the light its
  relief (`light.Plugin.OverRelief`).
- The relief reaches its `Heights` entities as the heights system runs and as each Replay ends
  (`Clock.Replayed`, `HeightsSystem.Fill`, one comparison when nothing moved): a grade made in a
  later plugin's step of the simulation or a shaping command given in the pause is in a save
  taken between the ticks.
- `Write.Grade` (the `ground.Shaper`'s) pins the graded cell's own corners while the MaxStep
  ripple runs, so a ramp steeper than MaxStep along a cell's edge stands; it is false only where
  `KeepRoads` took the grade back, true for a cell already as asked, because the roads tool
  grades every cell of a plan in turn.
- What it draws reads what it published once a frame: the relief copied as its version moves,
  its settings, the board's grid; the terrain encodes the heights as it composes, so the frame's
  `GroundSpan` is theirs.
- The relief: the cells' corners, which the neighbouring cells share, on both grids (the user,
  2026-10-31: a hex is six equilateral triangles from its middle, at the mean of its corners);
  on a hex grid each cell owns its top and top-right corners (`relief.HexCorners`), in a
  table a column of cells wider either side of the board and a row longer, some of whose
  slots are no cell's (`Relief.cornered`; a copy of the relief carries the marks). `GroundAt`,
  `Along` and the hexes' shader share one triangular lattice (`onLattice`): change one, change
  all. The corners' facing lives in an image in the relief's order, the middle's worked out in
  the shader. It lives
  on the plugin's own entity. `world.Z`, the relief and `Heights` are the world's heights, not
  the view: sight reads them in a top-down game too. The altitude pass has a third query
  (`d/prelude`, 2026-11-06: `Fixed` and `PartOf`, no `cell.On`, no `unit.Mover`) setting a
  standing part's `Altitude` to `GroundAt(middle)` when off by more than `f32.Eps`; `PartOf` is
  required, else the bridge piers (Fixed, their Altitude the bottom they stand at) would be
  regrounded; the plugin hands `relief.GroundAt` to `world.Write.SetGround` right after
  `SetLook`, for the world's previews.
- The painter paints the cells within two of a changed one anew, all of them past an eighth.
- A kind's detail (`painter.Detail`): its tiers' tiles lie in one sheet (`internal/painter/
  detail.go`: a cell a tile and its chain of halvings; a header row of texels, a tier's side as
  f16, its first tile, its count and the hold's level in alpha; a noise tile in the first cell),
  read by a pixel's footprint. A uniform cell's detail comes from its flags; the kinds sheet is
  read only where a cell is `painter.Dressed`, since reading it at every pixel cost too much on
  an Intel GPU. A lattice's tile texel holds the four numbers its colour is worked from linearly
  (`grains`: A, t, d1, d2), so copies and blends stay linear and a grey pixel stays grey; scaling
  each channel to the kind's colour turned grey stones lilac (2026-12-20). The mesh ground's
  bake keeps the old tones (`Painter.ForMeshes`) till the mosaic takes the tiers. A tier's noise
  is read by the point over cells one tile across, never the board's cell (a tile several cells
  wide drew rings); its turns are quarter turns and a mirror (any angle turned a photograph's
  light). Under a close tile the middle tier is held to its coarse copy only where its own texel
  spans 3 to 10 pixels: held wherever the close tier showed, the view from behind went soft.
  The relief (`ReliefGrain`, L0 alone) is the close tile's brightness as height by fine
  derivatives: an embossing, dark stones pits, 2×2 blocks near the eye.
- The grain's fades (its own, the hold, the relief's) go by a tile's span in shown pixels
  (`PxShown`, the camera's resolution), the copy read by the layer's own: measured in a layer's
  pixels, the relief stopped in a straight line at the inner layer's edge (2026-12-20).
- The far ground's picture is baked into the albedo, never worked out in a frame (2026-12-20):
  a tier's `Mottle` reads the very patches the lattice lays (the sheet's readers in
  `painter/shaders/sheet.wgsl`, shared by the bake and the terrain), a kind's `Steep` the slope
  at the cell's corners, and the photograph (`WithPhotograph`) is resampled once to the albedo's
  size, sampled in the bake's own slot and let go on the CPU. The near tiers re-centre on the
  albedo, so near and far agree. Before it, the far ground was each kind's colour alone: the
  user saw the mountains as flat green and did not take it.
- The wind's gust is worked out at the lattice's corners too (`gustAt(p, U.Cell)`: a band narrower
  than about two cells cannot show, so the cell widens it) and shows on the ground only where its
  grain does: near, in the picture's sharp layers.
- The clouds' shadow is worked out at the lattice's corners, not per pixel (the high layer alone
  cost about 1.2 ms a frame so), and not on the skirt, whose huge far triangles showed it as
  angular shadows on the horizon.
- By sector and level, from the camera's View (`gram-plugins` world): a shader a level (`const
  LEVEL`): L2 everything on the whole lattice, L3 without the grid, L4 on the coarse lattice
  (every second corner, the edge ring one cell stitched by fans to every outer corner,
  crack-free) without the mouths' glint, the lamps or the baked shade, the painter's albedo at
  half its size; the water is alive through L4 (the user's word, 2026-11-16: waves, surf and
  running rivers seen from afar), what is finer than two pixels left out by `seenAt`, long
  sine swells coming in as the 15-unit waves go out of sight (`farFrom`), a river's ripples
  drawn no narrower than four pixels and carried as many of their widths (`farRipple`); L5 on the
  coarser lattice (every fourth corner, the same ring; a Madeira sector 94 triangles against 190 and
  512; `lattice.coarse(c, step, dst)`, a sector too small for the step falling back) with the albedo
  at a quarter as the only colour, lit by ambient and the sun's diffuse alone so it does not glow at
  night; the albedo's halves
  (`Painter.Shrunk`, `Painted.AlbedoHalf/Quarter`, `DrawImage` at 0.5 after every bake, the
  changed cells' rectangles widened to fours after a partial one) are bound as `Images[1]` by
  level with the uniform `AlbedoPx` (the shader reads the albedo in its pixels; `U.Px` serves the
  kinds image too, so it cannot be halved); L6 nothing; the grid at L2 alone; the skirt always L5
  in a world with sectors, L2 without. Finest first, to prime the depth. Over the ground of a
  sector seen at L4 or L5 whose sheet is painted (`Config.Painted`, the photograph's version),
  the photo mesh (`terrain/photo.go`, `photo.wgsl`, one instanced draw a level after `eachLevel`,
  no index buffer): quads of at most `photoQuad` 8 texels a side (Madeira: 8 a side at L4, 4 at
  L5); a corner stands at the top of what stands nearest it within a quad (the corner's own texel
  sank a thing narrower than a quad; the highest within the reach, till 2026-11-09, made a forest
  on a slope a terrace floating over its downhill trees, sky under its lip from the side), one
  cell under the ground where nothing stands, read from the tops image
  (`tops.wgsl`, a texel a corner: the f16 top and whether anything stands near) worked out anew
  for a sector and its eight neighbours when its photograph's version changes (`photoMesh.watch`),
  never a frame (2026-11-07: searched per vertex every frame, 32 quads a side, it ran Madeira's
  start view at 38 FPS against `main`'s 110); a fragment with alpha 0 discarded, the rest the sheet's albedo
  lit through the relief's normal as that level's ground, clouds at L4, haze and the sight's fog;
  it never binds the ground's albedo. A corner where nothing stands near sinks one cell under
  the ground, no deeper (tried 2026-11-09: sunk under the lowest ground, the quad between a
  standing corner and a sunk one hung as a curtain under a crown on a ridge, against the sky
  where the ground falls away behind). That quad holds nothing (`reach` ≥ a quad's side, so
  every texel with something raises all four corners of its quad). A camera with an eye
  (`eyed`: `camera.Eyed` and `Eye()` ok, the perspective riding or free) gets no sheet at all:
  `drawPhotos` returns, and the world draws what the sheet stands in for as points
  (`renderer.standIn`: the kind's look at the level or its blob, `Atlas.blob`, kept for every
  kind drawn of a look, declared nothing at L4 or not). A sheet is a photograph from above: from
  the side its trees hang as discs in the air, over a slope a terrace at the uphill trees' tops.
  Tried and dropped 2026-11-09 (the user's eye, from the lookout at Paul da Serra's eastern edge):
  walls down the sheet's sides as a second instanced draw, one colour a wall, then cut texel by
  texel into the trees along the edge; a deeper sink of the sunk corners; the sheet solid in the
  perspective (a fragment seen through writes the depth and holds the backdrop, drawn at
  `Furthest` later, out of the hole, which shows the clear colour); every variant left rectangles,
  curtains or confetti nothing like the trees that grow at a zoom. Lesson: a top photograph has
  no side; far trees from the side are points now and billboards of the kinds' Side later (stage
  `v`). A hex board draws tops alone at L3 and L4
  (the sheet's
  albedo flat on the L4 tops) and one quad a sector from its tops' image at L5, the sheet over
  it. No care rings, no care settings (the user's rule: one level a sector).
- **The terrain's fragment shader stands at a cliff on an Intel GPU** (measured 2026-11-16,
  `Benchmark_Frame_Topography`, its `iso,no-water` rung the detector: no water is read there,
  so what it loses is the shader's shape alone). The shore read for every pixel of water in
  place of under a condition of its own (`if span >= shoreFrom { shore = shoreAt(p.xy) }`)
  cost 24 % of the frame on every pixel, land too; four lattice reads in an `&&` chain
  (`sunken`) and an early `return` for the deep bed cost as much or more than they saved.
  Every change to `mesh.wgsl`, or to what it inlines of `water`, is measured there before it
  is believed; a read for every pixel of the sea costs the strategic level about a twelfth of
  its frame (the flow is read where `still.r` says water runs, the mouths not at L4).
- **A board too wide had no water** (till 2026-11-16): the water's layers lie in quadrants,
  twice the board across, and are painted at fewer pixels a cell than the albedo to fit
  `maxSheet` (`minWaterPx` 2; Madeira's 640 cells get 3 where the albedo has 6). Before, the
  sheet was nil and the island had neither waves nor a river running at any distance.
- **The sea over its bed** (`shaders/sea.wgsl`, `laySea`, `painter.Sea`): where the ground goes
  under the level, 0, the ground's shader draws the bed (darker under the water, `p.z <
  -sunkBy·Span` alone decides: no read) and the sea is a mesh of its own at the level over
  the wet cells with a corner under it, drawn among what is seen through at `OnGround(0)`,
  two passes over those pixels; `Clear` hides the bed, `Shoal` and `Shallows` tint the
  shallows (the uniforms are the sea's shader's own: the ground's block takes no more). A sea
  cell all of whose corners touch land has no depth and is drawn by the ground, plain beside
  the shallows; at L5 there is no surface and no tint. The cage is free over the sea's level
  (`topAt`).
- The billboards stand upright across the screen's level right, as tall on the screen as their
  `Height` and inside their box, shorter the steeper the view.
- Its parts are packages none of which imports the plugin. selection must not import topography,
  even in tests.
- The haze is off by default through every camera (`topography.Haze`, the user's choice,
  2026-10-18); the camera trap behind it is the atmosphere's.
- **Over a mapped grid (`grid.Mapped`, the mosaic's cells) the ground is the level's meshes**
  (2026-11-26, stage W1b): `irelief.Over` (a third relief, heights at the diagram's points
  through `Points`) and the drawer `internal/mesh`. A tile's meshes are read on workers of their
  own by unit (a tile at the standard scale or the strategic one) as a camera first sees a
  sector, the coarser drawn till they are, a sector the frame budget's shift draws at L5 (the
  world's own level finer: `Sectors.Level`) in its strategic mesh where it is read, never asked
  for at L5 (so the shift keeps the roads), the ground from afar (the overview's tier, read
  whole at the start) in every other sector seen whose own mesh is not read, cut away by a texel
  a sector (`meshDrawn`: drawn of its own, seen, the neighbours drawn) but a 16 m band; units
  undrawn 600 frames are let go. A height is read through the finest mesh read there, never by
  loading one on the asker's goroutine. A kind's look is a column of an image (its colour, its
  detail's tile, the tile's side, its sway) read in the vertex stage; its `painter.Detail` is
  laid every `Metres` in two octaves, the near an eighth of the far, mixed by the ground a pixel
  spans (no mipmaps: the far one none where a pixel's wide side spans more than its texel, the
  near one whole where its texel spans a pixel's mean side; the isometric view's pixel is twice
  as long as it is wide, and judged by its long side alone the near one never showed at 12 px a
  metre, the far one a blur there; a sixteenth for the near one left 6–12 px a metre to that
  blur). The light in bands and a detail's tile in the sheet are the internal painter's
  `Grounds` WGSL, read by both grounds. Nothing is seeded, shaped or saved; the painter's
  albedo, the sea, the sheets, the minimap and the shade wait (W7e–W12). The ground from afar is
  joined into one mesh as it is read (its tiles' vertices told from one corner and base), drawn
  in one call: 170 draws a frame cost the drawing thread ~2.8 ms. A sector's tile keeps its
  standard mesh only where it draws the board (stage W1c): elsewhere one mesh serves L2 to L4,
  and a unit of either scale takes every mesh drawn at a level of it, so the two units read that
  mesh alike (a unit holding no mesh is never told read). Trap met: the ground from afar baked
  as the relief's sparsest rung with the main roads' ribbons was 4.2 M triangles, sub-pixel from
  the whole island's height (57–59 FPS there, 123 without it); thinned to the pixel at the
  cameras' floor and without roads, 0.23 M (117 FPS). A ground with a nearer floor bakes it
  nearer (`Baking.Far`; `examples/look/ground` 16 m): at the island's 128 m an 8 km ground's
  banks spread round its roads from afar. Tried for the mosaic's own drawing before (12g): a
  bilinear mask of the parts in place of a texel a sector, four parts blending near a corner and
  the ground from afar covering a lone part's corners for ~200 m. The clouds' shade is worked
  out a pixel at a time, not at the corners as the lattice's: the meshes lay millions of
  triangles, a far view drawing most of them (some 8 ms a frame on an Intel iGPU under clouds; a
  coarse image of the shade a frame, read once a pixel, is the way down); the haze needs the
  world's `Scale`. A step's face (its way up level: a cliff, a bank's wall, a tunnel's
  headwall) lays its detail along the face and up it (`meshWall`, 2026-11-30): read by the
  world's x and y as the ground is, it showed one row of the tile drawn out up it, stripes on
  every cliff. A height asked past a coastline is the sea's (`mapfile.Land`): the ground from
  afar leans metres over the water there, and a forest planted trees on it.
- **The cells' lines over a mapped grid are the board's grid** (stage W2): drawn as the routes
  are (an instance a piece of an edge no longer than 4 m, its quad laid along it on the screen
  in the vertex stage, a pixel's ground point from the ground's depth, `ReadGround`), each
  cell's rings cut to the sector, an edge two cells share once, the heights at a piece's ends
  from the mesh the sector is drawn in, made on a worker of their own (a dense sector of the
  island took 10–27 ms, a hitch on the frame's thread), culled by `Shows`. Trap: the
  quad's widening for the ground's rise between the ends is bounded (`lineRiseMost`): in the
  perspective a piece beside the picture near the eye's plane was told a rise as wide as the
  screen, and the lines took 40 ms of the GPU's frame.
- **Running water over a mapped grid** (stage W9e, 2026-11-28): a kind styled with `Flow` is
  drawn by water's `RunningWaterAt`, the lattice's rivers' look, its current down its triangle's
  own slope from the fragment's derivatives of the world's place (`meshFlowAt`), `Flow`·√fall:
  no vertex carries a way, and level water lies still. The kinds image's third row holds a
  still kind's shine in red, a running one's in green and its `Flow` over `water.FlowSpan` in
  blue. A GPU test of it sleeps between its frames: the frame's clock is the composer's own
  where no source keeps a game's.
- **The sea's shallows over a mapped grid** (stage W9g, 2026-11-28): the depth is the
  picture's alone, the sea's ground staying at 0 (a negative height would reach the mesh's
  measure, the cage, `SetGround`, the far ground and the cells' corners). It is the level's
  `sea` image (`mapfile.Sea`, 128 m a pixel from gramap), the mesh draw's image3 (the four
  slots then all taken: kinds, sectors, copies, depths), read with the linear sampler a sea
  pixel at a time (`meshDepthAt`), land pixels reading nothing. Tried and dropped: four depths
  in two free bits of a vertex's shade byte, which banded where the sea shoals over a
  kilometre (plateaus with jagged edges along the triangles).
- A unit bigger than a cell stands on the highest ground under its box, its middle and four
  corners (the ground alone, never a deck): its figure is drawn flat at its altitude, so a slope
  under a corner higher than the middle showed through it. A body within a cell reads the ground
  under its middle alone.
- **Over a ground laid as a mosaic the light's lattice is sampled** (`mesh.Ground.Lattice`,
  2026-12-18): off the ground from afar, read whole as the level opens, so it does not move
  with the meshes read; anew as the far tiles are (`FarChanges`). The mesh ground hands the
  frame `GroundHeights` of it, which the shaders that drew by `groundNone` there now read. The
  cost is the shade read a pixel of ground (`groundShadeOf`), as on a square ground, not the
  bake.

## atmosphere

- Its root keeps no shaders and draws nothing of the world: every part is a package that never
  imports it; `celestial` is imported by `sky`, never the other way.
- **A component never holds a pointer, slice or map, and nothing of the weather is saved but by
  goke** (the user's rule): the weather lives in fixed-size `air.Patch`es on entities.
- The dome (`air.Dome`): levels of cells, the finest over the world, each further one coarser,
  out to `Config.Horizon` past it, every level a ring of patches. Cells entering the coarsest
  level take the mass born there, a finer level's the coarser one's. The climate makes the
  patches in `Init` (from a save it keeps those that fit, lays anew when any is missing) and
  `Hold`s them every step, since their memory may move.
- `climate.Weather.Lanes` are the weathers the horizon brings, lanes across the wind, each its
  own chain, a neighbour's state twice as likely; lane 0 is the weather of the time, `Over` the
  state over the world's middle (the panel, the temperature, rain or snow there).
- A change shows within seconds (the user's word, 2026-10-16): `Change` and `Set` jump lane 0 to
  its targets and settle the dome over and upwind of the world in seconds of game time, all of it
  the first step; without wind the whole dome settles. `Left = max(Lasts, crossing)`: a weather
  lasts till the wind carried it across. A natural front from the horizon reaches Madeira in
  about an hour of game time.
- A weather asked while the clock stands (the settings screen's pause) is entered at once, the
  climate run with no time passing (`Climate.Asked`). `Running` is not saved.
- The sky: noon lies `NorthWest` by default, beyond the isometric view's sea; below the horizon
  the moon lights (`sky.Moon`, a knob: the relief demo's blood moon is a rule of
  `sky.Moonrise`).
- **The wind's gusts are one field** (2026-11-17, the user's variant: bands 16 m of life wide, 60
  to 100 long, some 40 apart, at the figures' scale): `gust.wgsl` among the air's materials
  (`gustAt`, `windLean`, `windLeanUnder`) and `Weather.Gust` its twin, thrown by whole numbers so
  Go and a GPU agree (a `sin` hash does not). The ground's grain, the billboards, the sea and a
  flat board's tiles all lean by it; nothing keeps a wave of its own. The bands are anchored to
  the world, carried by `Drift` (`U.Blown`) and each turns about its own middle: the heading
  wanders every tick, and a pattern laid in coordinates turned with the wind swings far off its
  pivot (the old wave; why the sea's noise is carried, never turned). The squares' side is fitted
  so they come round whole as the drift wraps. `GustCell` and `Blown` sit in the padding of the
  shared uniform block (864 bytes before and after): a new uniform of the air's is checked against
  the block's size, the terrain's being at the edge of what an Intel GPU keeps in registers. The
  winds are still world units a second, not metres through the scale.
- The clouds laid over the screen (`aloft`'s `lay.wgsl`) lie as deep as the nearest of the 3×3
  coarse pixels their blur draws on (2026-11-17): as deep as their own coarse pixel alone, one
  with no cloud (depth 0, the farthest) cut its neighbour's edge into a square. What stands nearer
  still hides them; a cloud a coarse pixel off a thing's edge bleeds over it, softly.
- A game's sky (`atmosphere.Sky`): `Renderer.Dress` panics on a uniform or module-scope name two
  parts declare, or a part and the library (`render.SharedUniforms`); a part without WGSL draws
  nothing; a later part replaces an earlier. naga's traps are `gram-render`'s.
- GPU and CPU agree: `airAt` reads a level in one filtered sample as `Dome.At` does (a test keeps
  them within 2.5/255, after the windows moved too); `Weather.Shade` matches the shader alike.
  Dropped: four `textureLoad`s a level with the ring's arithmetic, which cost the terrain about
  15% of its frame rate; a level's cells are laid in order so the sampler blends them.
- **Two layers of clouds** (reshaped at the user's eye, 2026-10-16). The low heaps lie in
  **three bands over the relief** (the user's design, 2026-10-17: the same show over peaks of
  1900 m or 4000 m): under the peaks, covering them, over them, as shares of the relief from its
  low ground to its highest (`Plugin.Over`; `OverRelief` for a ground no board holds, the
  mosaic's island, 2026-11-25: unfitted, its peaks of 1862 m pierced every band); a relief under
  1 km counts as 1 km, so hills never pierce. The heaps are lumpy, never flat. The high shreds
  are sheets, each at its own height, crossed, never marched.
- Trap: a hand-built `air.Weather` (tests) without a `Relief` has one deck on `Bases[Low]`, and
  without `Bases` its clouds lie at 0: tests set them. `Weather.Base` and `Share` answer for
  `OneLayer` (the flat demo) too.
- From above (`aloft`) the heaps are marched at random offsets a pixel (an even pattern showed
  stripes; slices showed as stacked discs from the side). From an eye under the layer the low
  bodies stand before the ground up to the highest ground (`aloftBelow`) and the sky's cumulus
  draws those past it (`backdrop.Clouds.Before`): neither doubles nor leaves a gap. The coarse
  pass writes a depth of its own, which the lay tests against the world's: the ground or
  anything nearer hides the clouds.
- Only the low layer is drawn from above (the user's word, 2026-10-17: from the tactical view the
  high sheets veiled the whole map like a fog); the high ones show on the sky and as shadows.
- Trap: an isometric camera is `camera.Eyed` but `Eye()` says no. The terrain and the hexes took
  any `Eyed` for an eye and hazed from the field's start, the map all fog but its corner;
  `air.Weather.Seen(cam, hazed)` decides now, `air.Under` likewise for where the weather is read.
  From above the haze is the air over the ground up to the high clouds' base along the lines of
  sight; the sky's own fog is not switched.
- `AllBodies` is the clouds' start (the user's choice, 2026-10-16); the high clouds' shadows are
  on as the game starts (the user's word).
- "Clouds follow the frame budget" (`AdaptClouds`) steps the clouds' pixels first and their
  bodies' reach last, never under half the sight, the look never (the user's word, 2026-10-20:
  the clouds stand high and far, so dimming them to shadows or cutting the bodies near the camera
  showed too much).
- The clouds' tile keeps a pixel of wrap round every level: reading it clamped half a pixel in
  left a seam where the heaps' cores rise steeply.
- Rain and snow fall only from the low clouds, drop by drop in the world (the user's word,
  2026-10-16: realistic, with perspective): a lattice fixed in the world in three nested boxes
  round where the eye looks (one through a camera from above), each drop kept where rain falls
  at the point it left the cloud, a streak through the scene's transform with the depth test.
  Dropped: shafts of rain seen from afar (from the side the air under the clouds showed as
  rectangles over the horizon; laid coarse, they showed through hills); screen-space streaks
  before the eye (unreal: the same at any distance).
- **Clouds at the peaks** (the user's design, 2026-10-17: the piling is the climate's Go, the
  rain and the gathering the game's rules over the board's cells). The masses carry their
  weather's damp; the weathering walks the cells into an `air.Land` of their ground and `Wring`;
  the climate's `Dome.Lift` has ground standing into the low band hold the low layer upwind (a
  bank piles before a ridge, spills over, the lee clears); `Wring.Falls` wrings rain out (a rain
  shadow past it), `Gathers` turns damp into low clouds, never clouds out of dry air.
  `weathering.Overhead` takes no places: the board's `AroundPlaces` takes its own moments alone.
  Madeira's uplands' rules put effects lasting 2 s anew each second.
- **The weather in places** (the user's word, 2026-10-17: a map wholly under cloud loses the one
  looking at it): the knob `climate.Spread` has rain on a quarter of the world at most, a storm
  in its middle, fair breaks fewer the cloudier the spell. Its parts are laid by the rank of a
  periodic noise as wide as the world, so any stretch that wide holds the shares exactly (storm
  ⊂ rain ⊂ cloudy, fair at the other end). The climate lists `Spread` among its `LoadComps` too,
  its query registering the type. On a world only a few of the dome's cells wide the places
  blur: tests measure over 6400×3200. The panel names lane 0's weather and, where it differs,
  the one over the middle.

## collision

- Its tick is aabbworld's `collide.Engine.Tick`, the system its `Handler`; the arithmetic is
  `collision/internal/response`. The box is the shape.
- A push the engine's later passes would leave over worse ground goes back to the box the tick
  found, kept at the entity's first `Touch`.
- What a wall leaves of a speed below a ten-thousandth is a stop, facing on; a unit under orders
  glances along the wall.
- A body carrying `sector.Abstract` (abstract travel, 2026-11-04) is not excluded from the space
  (that would drop it from sight and selection till the world's next gather): the walk reads the
  mark as a column and a marked chunk goes `still()` as a far one does, Caps Plain, contacts
  cleared, a resting pair with a marked side dropped in `rest()`.
- `Fixed` chunks are skipped in `rebuild` (`f/space`, 2026-11-08): a `Fixed` collider's caps are
  constant from its physics (`CanCollide|Static`, `CanCollide|Sensor` for a sensor), never
  changed in place; the first tick after a `Fixed` collider spawns, and when a `Collider` is
  removed, the system calls `Write.Restill()` (`CountRestills` in `export_test.go`).
- **Outlines** (`Outline`, `WithOutlines`, 2026-12-15): collision's own `Walled` beside the
  game's, a wall a side of each ring, gathered anew only as a chunk of outlines changes or the
  world's Restills move (what carries one stands for good), bucketed by the widest ring, a
  ring told once a query. Those walls are for a body with a path behind it (a `Sweep`) alone.
  A body where it stands gets one wall a ring (`rested`, `outlined.out`): the shortest way
  out of the ring, square to a side of it or of the box round it, as a slab from that line
  into the ring thick enough to hold the body's middle on its outer half. The sides handed
  one by one threw a walker into the ring: aabbworld pushes a box across a wall to whichever
  side of its line the box's middle lies on, and beside a corner the next side's line runs
  outside the ring (2026-12-16: the buildings demo's hero walked into the well). A `Solid`
  cell under a ring stops a body at the cell's edge before the ring is met.
- **A walk goes round the rings** (2026-12-16, `traffic/round.go`): the finder and the route's
  cells know nothing of an outline; `drive` bends the first places of the way a unit is led
  along round the rings `collision.Plugin.Standing` gives (a place within one dropped, a
  stretch through one by the corners of the ring pushed out, the shortest way a small Dijkstra
  finds), and a goal within one ends where the unit meets the ring (`clearOf`). The rings are
  asked in a band of heights grown by the box's reach: by the unit's own band, a crate a few
  metres down a slope was met or not as the unit moved, and the side chosen flipped each time.
  The side is chosen knowing every ring by the one gone round (`reach`, a second gather), or a
  cart was led between two crates. For things smaller than a cell: under what covers whole
  cells the cells are still the game's or the map's to close (a building's).

## navigation

- **Walled cells** (a map's buildings, 2026-12-13): the grid's walk goes round them by corners
  `wallClear` (a metre) off: a body's box does not turn with a wall, so a walker a metre wide
  needs 0.64 m from one turned 20 degrees, and its lookahead cuts a corner besides; at 0.75 m
  it struck and slid. A way is barred by a wall it passes nearer than its ends stand, measured
  from the wall's corners (`wall.bars`): by the walls' lines alone a walker past a corner was
  sent straight along the next wall half a metre off. A door is crossed squarely, before,
  sill, past (`tiling.door`), and `rejoin` stops at the sill: the goal within the house lay
  nearer through the wall than the way round, and the walk was taken on from there. Near its
  goal a unit goes straight at it only where no wall lies between (`walledOff`). A room on a
  walled cell is walked as the cell's ground (`walkedOn`), never as a storey's way. The
  finder's door step measures a body across the portal's normal. **A ground cell lies on
  both sides of a road laid over it**, and a cell is one node priced from where it is first
  come into: a route to a door may enter it across the road, so a unit on a road's cell over
  the ground cell its step crosses keeps its route (`beside`), else it planned again from the
  carriageway and turned back for ever. A ground cell takes 30 neighbours at the most
  (`roadNears`): the bake links doors before the roads' sides.
- **Flights of steps** (2026-12-17): `pathfind.flights` makes a floor come onto by a
  `cell.Stair` a step between two levels of one cell, priced as a slope along the flight's length,
  through the adapter's `Stairs` interface asserted in `spacing` (a signature changed on one side
  alone leaves every flight unclimbed); `passes` lets a floor run on into a neighbour's only on
  its own storey, and the clearance under a floor skips one come onto from the ground (a
  landing, no roof). `traffic/flight.go` walks it: `flightEnds` skips the cell's middle on the
  way onto a flight and off it, `alongFlight` walks the line, `offFlight`/`leaving` leave its
  head aside past the rails; `walk.doorway` crosses between two rooms of a storey squarely through
  the middle of their edge. **Along a flight a walk looks ahead as far as it turns at the paced
  speed** (`flightStep`: the reach times `Mover.Share`): at the top speed a walker up a winding
  flight cut the turn and the inner fence threw it back down. Every other walk keeps the reach
  of its top speed: paced everywhere (tried 2026-12-17), navigation/square's wagon turned
  tighter in the ford and went round the river twice, 32 s late. A route
  drawn does not show the flight. A unit taller than a floor's `Clear` driven by hand up a flight
  is not checked.
- **Over a map's own cells** (stage W6b, 2026-11-27) a route is walked into each cell in turn as
  `grid.Into` tells it from where the unit stands, never by a cell's middle, the walk to the
  goal's place by `grid.Through` the last (`traffic.walkInto`); a lattice keeps `ahead`, middle
  to middle, bit for bit. A waypoint is passed as the unit walks into its cell (`catchUp`, any
  of the next `maxAhead`: a cell cut through passes with it), `passed` and `planeFrom` kept for
  the lattice and a queued goal's place; the far mode from L4 passes and aims the same. The
  walk begins on a line by the unit, which it may stand past: `rejoin` takes the walk on from
  its place nearest the unit, else the lookahead ran back to the line's end and the unit circled
  it; aimed at least a metre on (`steering`), a unit standing still on the line's place was
  aimed at itself. It looks no further than where the walk goes onto another level than the
  unit's (`upto`, the walk into the next cell at least): a bridge's deck further on passed
  nearer than the way across a 90 m field to its head, and the walker went under the bridge
  along the deck's line; bounded at the unit's cell instead, twenty walkers told one place
  stood a body further out. A railing's test had a walker on the deck walk off its side by
  that shortcut, to a place told on the ground beside it: its player's hand walks it there now
  (`driving.Toward`), a route never leading off a deck. A step is passed by its cell and its
  level (2026-12-03): by cell alone a walker crossing a deck's cell on the ground on its way to
  the deck's head was told it stood on the deck its route ended on. At a head as high as the
  ground the held ground keeps the unit on level 0 a while; the level its feet stand on by the
  floors alone (`walker.stoodAt`, `stood`, read before `keepHeld`) takes it onto the step's
  storey, its occupancy entered there. A stall is told by the walk's length to the next cell
  (`walkedTo`), the place aimed at moving with the unit; near the goal's place it goes straight
  at it. The walk begins
  in the step's cell (`walkFrom`), never the third cell a unit beside its step stands in: from
  there the way to the next cell was none and the unit went straight for its middle, on the
  island 80 m off its route. A route of 64 steps spent short of the goal stands a tick for the
  head to ask the rest: passing on entering, the same tick's waypoint was the goal itself, a leg
  to it held and nothing asked (60 m off). A step within the
  cell walks from where it stands (the step's walk from the middle missed the half of a strip
  folded back). A unit off its route but beside either end of its step keeps its route and walks
  back (`traffic.beside`; `onRoute`: one standing in a cell of the route ahead keeps it too): a
  walk crossing a third cell, a verge by a square, a junction's corner, replanned from it flips
  the unit in and out (without `beside` one of Funchal's walkers entered 75 cells for 343 m).
  The board's keep moves `unit.At` before navigation runs, so the test is against the route's
  cells, never `At`. The lookahead is the turning radius from the steering's speed, not the step
  motion lets: the island's walker told 75 m/s looks 8.3 m ahead and cuts a strip's bend into
  the cells inside it (at its real 18 m/s, 2 m: a lane looped round 141 m is walked whole). A
  passage narrower than the body is taken where the cells under its box at the passage's middle
  take it (`pathfind.squeezes`); `laneOf` folds the passage in, so the hierarchy's `bodily` is
  true on every step of a mapped grid.
- **Levels** (2026-11-04, second design): a unit's `bodies.Member.Level` is its own sector's
  mark (`bodies.Levels`, once a chunk). At L4 or coarser the unit walks the same refined route of
  cells the climb gives (`Finder.Climb`, 64 steps, re-asked when spent; the hierarchy not ready →
  the ask waits: Madeira's first build ~20 s of game, the runs after load it from
  `navigation.Cache`'s file, 2026-11-10) in the **far mode** (`traffic/far.go`):
  `goFar` releases the Leg, leaves the cells and puts `sector.Abstract`; `tailFar`/`driveFar` is
  pure path-following (waypoint, lookahead, `passed`, `turnFactor`, `approach`, `Index++`,
  `keep.Watch`) without `reserveLeg`, the occupancy, `keep.Steer`, the queue or the formation,
  at `MaxSpeed · stepPace` from the planner's price of the step (`MoveOrder.Pace`/`Paced`
  cache); entry is lazy (the cell path walked out, or the unit off its route with no step in
  flight); `descend` (the mark gone or the level under L4) anchors the route to the cell under
  the unit (its current step, one of the next 8, or a neighbour of the next) and enters it, or
  `Snap`s off a taken one (`Snaps`) and asks anew; a folded aggregate goes far at once; a unit
  told Stop in the far mode stands unmarked, on no cell (open). Groups at L4 march as units
  (`Place 0`, no field). A marked body is `still()` for the collision, out of the occupancy's
  keep and at pace share 1. The straight legs of hpastar's `Search.Abstract` were tried and
  dropped (the user, 2026-11-04: the unit walks the road, not the chord); gram does not call it.
- **Aggregates** (2026-11-04): `MoveOrder.Aim`/`Aimed` hold the aggregate a `To` named; `aims.keep`
  recounts the orders aimed at each target every tick (units marked `order.Aiming`) and keeps
  `sector.Keen{L3}` on it, recording its own Keen in `order.Sought` to restore it; a running count
  would miss orders ending unseen. `Inherit{From}` (`traffic/inherit.go`, at the step's start so a
  fold's parts still exist at tempo > 1) copies the order whole but the walk; zero `From` is the
  giver's `PartOf.Whole`, or for an aggregate the least part with an order. An aggregate ticked
  finer than L4 lands as a unit does (`standFor`, `land` shared with `descend`), drops the mark,
  leaves its cells itself (a `Release` Seek would not) and stands out of the keepings with its
  order kept while `world.Unfolded`, whatever its level, for the parts to take
  (`kind.Entry.Told`); after the fold it is marked and marching. An abstract route inherited
  below L4 is dropped for a cell route. `aims.heed` re-records a target's own Keen given or
  calmed while an aimed order holds it (a game Keen at exactly L3 cannot be told apart and is
  lost when the order ends). `Inherit` copies the `Path` with its `Index` (and Target, goals,
  Aim); a heir not standing on the route keeps it as given (dropped below L4, walked straight to
  its waypoint far).
- The route renderer draws a selected unit's route whole (2026-11-04): past the order's 64-step
  window it computes the rest with the same hierarchy (`previews`, keyed by the window's last
  cell and the passage counter, one computation a frame, 16 units at most) so the line matches
  the roads the unit will take; nothing of it is state.
- **A route once planned is followed**: a better way opening (a road laid, a wall opened)
  changes no route; the unit takes it only on an impulse — a new order, a plan's step, a rule's
  command (rules/guard: the alarm's `MoveTo`, `StepAside` when `Stuck`, `Onward` on the round).
- A goal taken or out of reach is waited on `TargetWaitTimeout`, then the order's target becomes
  the nearest free cell the unit reaches.
- Entity ids start at 0: never use 0 as "nobody" (`MoveOrder.HitUnit`).
- A search reads each cell it asks of once, into a table by ordinal stamped with the search:
  nothing may change the board while a search runs; every public method of the `Finder` begins
  one. Its hot loop walks `Degree(c)` with `Toward`, never `Neighbors`, asking the lattice's
  `DiagonalNeighbors` only for a corner and `Along` only where the bare ground would price a
  slantwise step otherwise.
- A route leaves the `Finder` only through `dst`; a `Path` holds its steps in its own array, and
  the kept answers keep Paths by value.
- A search asked again is answered unrun, kept by its question (start, target and level,
  domain, `pathfind.Body`, the cells gone round as a set less the target, round or any way) till
  the board's `Passage` moves, all let go when full; a finder asking the occupancy keeps none.
  The flat steps (`flatStep`) are kept by `Passage` too, the routers' cleared every Update.
- `TestRoutes_AsPinned` pins every route, step and price on three boards (square with bridges and
  relief, a torus, hex) to `testdata/routes.golden`: a change meant to keep the routes keeps it;
  one meant to change them rewrites it with `-update-routes` and says why.
- The keepings allocate nothing per unit: method values bound once, their state in fields.
- A search that finds nothing is not run again from the same cell round the same cells for
  0.5 s, 1 s, then 2 s, the plain route taken meanwhile; a way found, the next goal, a new
  order, another target, cell or cell learnt starts it over.
- It always plans by levels (the plain mode is the planner's tests' alone): the goal is reached on
  either level, the goal's cell met mid-route is a waypoint; a slantwise step on or off a deck
  goes only along it, one on the ground cutting a corner of water only along a deck lying there
  (the flat map's slantwise bridges). A zero `Size` fits any lane.
- A step is refused where the floor it enters does not bear the body (`Body.Weight` from
  `unit.Mover.Weight`) or where either cell's gap does not fit its width across the step or
  its height, a step and its way back alike; a corner is cut past a cell only where it bears
  the body and fits its narrower side; a class stands only on nodes that bear it. Weight is
  part of the body, so another weight is another class even on a board limiting nothing.
  Trap: when the passage moves, traffic re-checks a planned route by kinds alone, so a load
  lowered or a gap narrowed under it does not break it.
- The lookahead is the turning radius, so a turn's corner is cut by about that; at a bridge's
  head the unit lands on the band past its railings' ends, and collision pushes it back. Trap: a
  unit wider than the lane slid along a railing's end over the water and stood there, frozen in.
- `MoveTo.To` names the goal: a cell's `Plot` or a unit's `At`; `Face` turns the unit on arrival
  (a right click on its own cell).
- Crowd: another is `Ahead` within a quarter turn (cos > 0.7) of the way the unit's route leads
  it next (`Body.Way`, from the order's `Way`, which `tail` writes and `arrive` zeroes), or of
  its facing without a route; two units are never ahead of each other. `InTheWay`,
  `ClearsTheWay`, `Blocks` and `GoalTaken` ask `Ahead` of a groupmate alone: one of the group
  pressing from behind or beside is the unit's queue, not its way. Dropped: `Ahead` asked of
  everyone (the crowded tick +28%: strangers stopped veering, the jam at the gap lasted longer).
- A `Resting` or `Sensed` contact bumps nobody; a body never moves into those it touches.
  `StepAside` goes only where the slope leaves a third of the pace on the level (`YieldShare`, a
  ratio: a flat forest is stepped into, a cliff not). A stall is no headway of a quarter of what
  the ground lawfully lets the unit make in a second, at most a quarter of its body.
- `Trail` (the default rule `WalksMyWay && Groupmate`, before `Blocks → Detour`): for
  `TrailMemory` after the last touch the unit asks no more than the trailed unit's ground speed
  over its own share; the trail holds while it touches the trailed or has it within a body's
  width ahead, as long as that one is under way and ahead; headway is judged at the lower of its
  own lawful pace and `TrailPace`, passed down the queue; no wait is a stall while the trailed is
  under way (`maxTrailWait` only a safety); a dead queue unwinds 0.5 s a link.
- A party's routes: the orders of a MoveTo that sent four or more (`MoveOrder.Party`, written as
  it is carried out, kept by `Advance` and a step aside) read their routes off one field of the
  way to the goal, keyed by the goal's cell, level, domain and body class less its feet, so two
  MoveTos to one cell share it. The field is a Dijkstra from the goal through `Finder.step`, the
  one A* uses, so a cell's cost in it is `Find`'s from there. A route asked goes kept answer →
  field walk → climb → search. Searched as before: units with learned cells, parties under four,
  orders giving way with goals queued, boards past `1<<19` cells, finders that see the others,
  units off the field, last legs not found.
- A `March` keeps a `Formation`: `Coordinator.Form` lays every formation out before the units
  move, the members ordered by the field's cost at the body's point, continuous from cell to cell
  (a cost stepped at the cells' borders reversed neighbours). A member asks no more than the
  speed that stops it a room short of the one ahead; one behind in the formation is never
  trailed (no loop of trails); a closed column's head waits while a gap over its slack closes,
  `StallAfter` more once it stops closing; no stall counts while paced or while the head waits;
  a step aside keeps the formation.
- Over a map's own cells (`grid.Mapped`, reached through `BoardRead.Mapped`) the hierarchy's
  `Layout` is the squares of the grid's index (`Mapped.Squares`, `SquareOf`, `Centred`: a cell
  in the square its middle lies in, counted once as the grid is read), `squareFold` of them a
  coordinate; `Side` and `From` are told in those squares (32 a side by default, 1024 m) and
  `near` is in metres, the grid's `Distance`; the cache's head carries `Mapped.Geometry`. The
  walks are worked out from the first Update on one goroutine (`Hierarchies.Warm`, `Warming`),
  or read from the cache's `walks.bin` (`Mapped.ReadWalks`, refused for other cells or corner
  heights; its magic moves with how a walk is reckoned) and written there once worked out; the
  far routes, the parties' fields and a first build wait (`NoRoute`) meanwhile, near single
  routes work theirs out lazily. Walks worked out on the tick held the island's first far route
  and a group's first field for seconds. A hierarchy's file
  over a map's own cells is read off the tick (`Finder.Lay` on the tick, `Hierarchy.Read` on a
  goroutine, taken in by a `Sweep` once the regions' fingerprints are found, `printBudget`
  cells a Sweep; `Hierarchies.Loading`), the far routes waiting till it first stands: an exact
  search across the island meanwhile held a tick for a second; a lattice's is read on the tick
  as before. A cell's fingerprint there takes the level's height under its middle
  (`Mapped.HeightOf`), never the ground drawn (`Heights().At`, the finest mesh read round a
  camera, metres off the level's away from it): reading what the camera had loaded, every warm
  start built the regions round it again. Trap:
  hpastar keeps one crossing per border state and cluster across, the cheapest; on a lattice
  the steps across are alike, on a map's cells a state has up to 32 of slopes apart, and the
  one kept may lead into a costly corner where A* takes a dearer first step, so a climb over
  steep ground and small regions costs well past hpastar's bound now and then.
- Long routes: ends `From` cells apart or more (64 by default; the relief demo 32) climb a
  hierarchy of hpastar's, one a domain serving the classes of its units' bodies: the table comes
  from `board.Plugin.UnitKinds` at Setup (at most 8 a domain, the nearest merged beyond into a
  class no laxer), and a unit is planned everywhere as its body's class or the nearest no laxer
  (fields and kept answers key by class), else by A*. Built steps carry `Refuses` (the body-free
  part read once, a fast path where `bodily` is false); a class refuses every step out of a node
  it does not stand on; `At` lists the nodes any class stands on; a domain of one class builds
  over its body's steps; a query computes only its class's body. Trap: a kind defined by hand,
  not through `board.Units.Define`, has no class, so its units are searched by A* (the test
  rigs class theirs with `asKinds`). It is built and staled by the one finder that made
  it (another panics) and asked by every finder through its own `hpastar.Search`; the `Layout`
  is pure. A `Sweep` before any ask stales each where the passage moved (`CellPassage`: the
  changed cells and a ring of one) and builds the one not ready asked for latest by
  `buildBudget` steps of hpastar's work, the same work on any machine, since readiness decides
  whether a route climbs. `Climb` refuses a pair nearer than two level-1 sides (hpastar's
  `WithNear` alike), a start the class cannot stand on and a hierarchy not staled since the
  passage moved. Trap: `Finder.Build` with a budget of 0 builds nothing, hpastar's `Update(0)`
  builds all. The solver's own skill: `/home/karol/CODE/hpastar/.claude/skills/hpastar/SKILL.md`.
- A body bigger than a cell stands on a node only where every cell of its footprint's window
  takes it on its level (the domain, the limits, no railing along the band, no deck lower than
  it overhead), a slantwise step's flanks too; it steers to the window's middle (a corner for an
  even side), and traffic reads its node from its place less that offset. Each finder keeps its
  footprints by `Passage`, re-read within the window of the changed cells; the hierarchy's stale
  ring widens to the largest extent plus one. Such a body keeps to one level. Known gaps: no side
  check on hex steps (under 1% overhang), neighbours' diagonal bands unseen, its footprint not
  held (one cell), traffic's route re-check and BodySpacing's spots reading kinds alone.
- **A walk is built anew each tick from where the unit stands** (`traffic/walk.go`), so a step
  it adds before the route (out of a door's jambs, `outOfDoor`; off the wall before a door,
  `offDoor`) is put back before the unit as it turns and the unit circles till it happens to
  stand right: each is done once an order (`MoveOrder.SteppedOut`, `SteppedOff`, done as the
  lookahead reaches its point). Dropped (2026-12-18): a speed held under what the turn takes
  (`v ≤ ω·D/(2 sin θ)`), which mended no loop and stalled crowds. A unit struck steps aside by
  its order's `Way` and not at all off what the way leaves (`stepRound`); several sent to a
  floor stand where its ways lead (`BoardRead.LeadsIn`), one takes the board's place as told.
  Judge a walk by its turns a leg (the sum of the heading's changes) and by a recording of the
  walk tick by tick, before any rule is proposed.
- A unit of a square shape is round (`aabbworld.Round`, the circle inscribed): measured by its
  radius against jambs, leaves, walls, flights and others, planned through a gap by its
  diameter; a box's class holds a round one of its size.

## selection, players and owner

- Every unit carries the selection's and the owners' families, all off, and is told `Allow` and
  `players.Give` as it is made: through its first step it is nobody's and unselectable.
- `KeyReleased` does not fire after a chord with modifiers fired while the key was down (Shift+P
  is no throw); `Context.Held` is real time (`players.ClockWith` in the players' tests).
- The cursor's triggers fire only while the window has the cursor: a zero `InputEvents` has none,
  so a test or a probe moving it says `CursorInWindow: true`.
- The settings screen names its parts for tests and probes: `setting:<section path>/<label>`
  (twin sections, as the cameras' profiles, side by side), `frame:<section>`; the controls
  screen `frame:<group>` and `section:<group>`.
- A click selects a banner's units (2026-11-05): `SelectionSystem.banners` (set in `Install` from
  `world.Read.Banners`, the constructor's signature unchanged) is read in a `Select` with a camera
  and a screen rectangle; every banner whose drawn box (`Drawn(cam, b.Box, b.Z)`) or whose badge
  (`Banner.BadgeAt`: a square of `Reach` round its middle; `f/badge`, 2026-11-08) meets the
  rectangle adds its ids, the units drawn in banners are skipped by the ordinary pick, and
  `applySelection` still enforces `Allow` and the owner. The selection's outlines of such units stay
  at their real places. A banner's `Count` is the units its entities stand for, not the entities
  (2026-11-09): a folded aggregate counts for its `Aggregate.Strength` (`farGroup.heads` beside
  `count`, the entities, which slices `ids`), the world rewriting a declared Strength with the parts
  folded in at each Fold (`wholes.gather`), so the band's banner says 30 from the start and the
  army's its soldiers left; a kind declaring none (the caravan) counts for one.
- A part stands for its whole (2026-11-07, the user's word: an aggregate is selected whole, never
  its parts): `standsFor` maps every id a `Select` or a hover hits — by ids, by a box, by a
  banner, by the pick — to its `world.PartOf` whole where the part carries no `Selectable` and the
  whole does and obeys the issuer; `applySelection` is unchanged, so `Allow` and the owner still
  rule; `drawnIn` is false for an `Unfolded` whole, so it is hit nowhere at the empty spot it
  stands on; the renderer outlines each part of a selected unfolded whole (a `PartOf` query
  walked only while one is selected), the whole alone when folded. `Pointed` keeps the part under
  the cursor. The knob is `Allow` on the part (2026-11-08, the user's word: a group is a thing of
  the coarse levels, one of its units seen is picked itself): a group of individuals tells its
  parts `Allow` as it spawns them (forest-army's soldiers, the topography's band), a unit of
  pieces does not (the caravan's wagon and porters); a whole selected before it unfolded stays
  selected, its parts outlined, till the first pick of a part. Trap: `Chosen` of a selected caravan is the whole, which stands where it unfolded
  while its wagon walks away, so C/V follow an empty spot (roadmap).

## dialog

- What an answer changes is a function of the speaker's component, whose fields are of a fixed
  length, no strings. A `Choice`'s `Do` names commands of `world.Commands()`, a `ui.It` in them
  the speaker. An answer to an undefined node panics as the Stage is set up.

## cameras

- Every camera is `camera.Snapped`: a feed takes a copy for the frame drawn (a relief camera's
  with its own stick, its ground's extent frozen, no cage read), for drawing alone — no `Pick`,
  no command.
- A camera's save begins with its form (`top 1`, `stick 4`): one saved in another form begins
  afresh, logged.
- **Behind a unit** (TPP) is the perspective's alone: no tactical view (the user's word,
  2026-10-18), no isometric one (2026-10-27); the arm (`cameras.Arm`: pitch, distance, aim,
  `Tilts`, `Zooms`) is the user's one camera for a Zelda, a racing game or a Warcraft
  (2026-10-27). Entering behind keeps the view it came from, saved with the camera, and gives it
  back on letting go, the orthographic camera untouched meanwhile; fastened behind where the
  Config reaches no perspective, a camera goes `Centred`.
- Behind, the mouse orbits the camera; it eases back behind the unit only while the unit moves
  and a second after the mouse.
- The corners: `CornersTurn` turns as Q in the bottom-left and top-right, as E in the other two,
  the corners of a diagonal alike, the world under the cursor sliding along the edge towards the
  middle (the user's word, 2026-10-26); `DefaultBindings` set it where the Config turns (the
  user's word, 2026-10-18; nothing turns or bows at the world's edge). A corner's square is
  `control.CornerReach`, at most a quarter of the shorter side (a 200-px test viewport would be
  all corner).
- The zones are drawn on the glass over every picture but one of the whole world, after
  everything the scene lays over it, so the HUD never covers them (the user's word, 2026-10-20):
  translucent yellow, clear at the inner bound, deepest at the edge, the strips a gap short of
  the corners (the user's sketch, 2026-10-14). The strips reach the very edge; dropped: a dead
  strip there (`EdgeDeadZone`), since the engine reads the window's leave and the cursor out of
  the window scrolls nothing. The edge scroll goes a quarter speed at the inner bound, rising to
  the whole at the edge.
- `CursorAtEdge` fires once an `Engine.Update`, before the ticks, not once a tick.
- The plugin's `DefaultBindings` read its settings through `Keys.bindings(p)`; a game's own
  `Keys.Bindings()` does not. A demo whose WSAD drive binds
  `cameras.Keys{Wheel, ZoomIn, ZoomOut}` alone.
- The grab (`Config.Grab`, no default; on in the relief demo and the flat demo) pans by the whole
  way from the press on its first pass, and yields to navigation's `LookAt` while there is a
  selection.
- A setting's zero is its default, since an older save decodes to zero: `StillEdges` (a zero
  scrolls), `Knobs.SoftFigures` (a zero draws the figures at every pixel), `Knobs.filled()` (a
  zero float takes its default).
- The adapter's ladder: going coarser the `Config.Levers` in order (light, atmosphere), then the
  pictures' level shift +1 (`camera.Shifted`, at most 2, every camera but a minimap's, a sector
  seen at L2 or finer spared; a world without sectors has no rung) while "Detail follows the frame budget" (`Settings.StillDetail`
  zero, `cameras.Detail{Follows}`), then the resolution; finer: levers, resolution, shift. It
  steps coarser once a window falls under the budget, finer only once two windows meet it. A
  measurement stills the shift too (`Detail{Follows: false}`).
- A camera's `Sight()` is a multiple of the world's (`world.Config.LOD.Sight`), 1 as made,
  saved as the multiple; `world.Read.Sight(cam)` the distance; a world sight of 0 has no end.
- `Visible` is no exact test: the top-down and the orthographic cameras' test the bounding
  rectangle of a box's picture, so a box up to its diagonal off `Bounds` is shown
  (`camera.Reaching` grows `Bounds` by it); the perspective's shows boxes past its far and
  behind its eye (corners behind pushed far off the screen), so it tells no reach.
- `cameras/cameratest` imports neither render nor the world, so their own tests use it too.
- **The eye and the cursor stop at the walls, the stick's foot rides the ground**
  (`Config.Walls`, 2026-11-19, the user's word): the Cage is the ground's (the foot: `middle`,
  `plant`, `topOf`), the Walls (the buildings) composed with it for the cursor (`Pick`), the free
  eye's lift (`need`), the arm and the riding eye, asked by the camera's how (`Opens.FreeTo`: a
  house open before it); the foot on the roofs jumped as a view crossed a town.
- **The arm marches as the cursor does** (`sight.pick`: the grain, bisection, `armMargin` short of
  the first solid; it stepped a quarter of a cell and stood a step out at least, in the rock under
  Madeira's tunnels) **and drops under a low roof** (`Keeper.drop`), only where a roof stands
  over the aim as high as the arm rises: a wall under the sky shortens it, it never slips in at a
  door. Dropped at once, eased back.
- **A riding eye comes down under a roof, up out of the ground** (`Keeper.riding`, 2026-12-16):
  marched up from the unit's feet, what is solid over the upper half of it is a roof and the
  eye stands `armMargin` under it; only an eye in what its feet are in rises. Rising alone, a
  leap that brought a walker's top to a tunnel's roof (gravity stops it there, the eye its
  top) put the eye over the hill.

## driving

- With no hand a unit brakes and is let go once it stands or `Keeping.Ordered`; held still by a
  wall, it stands at once.

## gravity

- A zero `Pull` is the Earth's as the figures feel it (`world.Scale.Figures`).
- A leap no higher than a railing never clears it: the relief demo's walkers leap 1.5 m over
  1 m railings.

## vision

- Over a relief the ground is read inside aabbworld's scan off the relief's lattice
  (`Cone.Heights`), re-read every scan, wrapping as the world does, with its `Bend`.
- aabbworld's cone knows no vertical angle: an `Eye.Vertical` field filters what the scan found
  by elevation afterwards.
- The cover the GPU views are held back by is walked as the observers are published, anew where
  the cover or the ground changed; the drawing only uploads it.
- The same views bit for bit with and without SIMD (`gram-perf-sight`).

## bridges

- `storeySystem` takes a board's raised floor for a deck unless it is a room's
  (`cell.Floor.Room`, dug or standing): asking `Dug` alone despawned every house's room at the
  first `Retell`, a road built in play (mended 2026-12-14).
- `Types.Define` registers three kinds: the name itself over `Row{From, To}`, never spawned, the
  type a level's `{kind: bridge, from, to}` is read as; `<name>.deck` (a `Graded` band through
  `board.NewEntities`); `<name>.pier`, spawned only over a relief (without heights a bridge is a
  deck at the ground, no piers). Each takes its `SpriteID` from the world's registry as it is
  registered; the plugin never calls the atlas: the look is the figure's.
- `Spec.Load` is every deck's `Floor.Load`.
- A level's bridges are planned at `Populate`, an error with the line; a player's `Build` levels
  the heads (`WithShaper`) and spawns the parts at the next step; a player's `Build` is a
  `Res.Orders` entry (its kind by name), saved, so a bridge confirmed in the pause is built after
  a load. The renderer draws the hands alone: a bridge confirmed in the pause is not seen until
  its step builds it.

- A bridge is on a handle (`t/whole`, 2026-11-07): `Types.Define` registers a fourth kind,
  `<name>.whole`, over a private row, with `world.Whole`, `world.Fixed`, the box round the span
  from head middle to head middle `spec.Width` wide (no side under `Entities.MinSize`),
  `Velocity{Dir}` along it, `Z{Altitude: Deck, Height: Thickness}` (the light reads a lying
  thing from its Altitude down, as a deck), `Lie`, `Shadow{Baked}`, `vision.Transparency{1}` (a
  diagonal bridge's box would otherwise cut sight at the deck's height) and no look; `parts()`
  returns the handle and the pieces, `build` spawns them by `SpawnWhole`, a level's bridges by
  `SeedWhole`; the decks cast `NoShadow` (the handle casts the deck whole, the block equal to
  what the old `joined` made), the piers keep `Baked`; the pieces carry `PieceOf` the handle
  and take its cell's level (world), so the deck stays whole across a seam. A save from before
  keeps its decks' `Baked` and has no handle: they cast piece by piece, within a colour step. The
  handle sits in the spatial index with a big box: selection and hover may pick it nearest but
  it carries no marks; vision still sees it (a `Sighted` slot).
- A deck of a model is the world's lying mesh (`AddMesh(t.Deck(), ...).Lying()`, 2026-12-16):
  a stretch a piece, drawn out over the piece's `Lie` (a head's is half as long, a diagonal's
  1.41 times: the model's posts go with it), its foot the deck's Thickness under its top,
  whole at every level under L4, never a card; each piece level at its own Altitude, as the
  sprite lies.

## underground

- Made after the topography (its shaper levels a tunnel's heads) and before the players; its
  `RunPlan` beside the bridges', before the world. A world without heights panics.
- **A cell has levels, never "a deck or not"** (the user's word, 2026-11-10: N levels, a
  sensible small number): the ground and three storeys, `cell.Floor.Storey` naming one, raised or
  sunk by the sign of its `Height`. Bridges build on storey 0, the underground from storey 1 up
  (`site.vacant`), so the board's bridge keeping (`keepBridges`, a level deck) never reads a
  tunnel and a bridge stands over one. A sunk floor needs `Clear`: the board panics on one
  without.
- **A level is asked of the board by its feet**: `LevelFor`, `KindOn` and `Surface` put on a sunk
  floor whoever has its feet under its roof and within a step over its floor (`stoodOn`); feet
  at +Inf (a pick from above) never. A sunk band's floor is graded between its pieces
  (`surfaces.graded`), the tube's stretches drawn to the same mean at the edge.
- A tube turning in its cell is `bends` pieces along a curve (`bent`: from the edge it comes
  in by to the one it goes out by, the cell's middle the control point), each cut on the
  plane between it and the next at either end (`joint`; the shader's `c.z` at b, `c.w` at a,
  a frame's piece told by a bit of its faces) and square to the grid's way at the cell's
  edges, where the straight stretches beyond meet it; cut at b alone the outer wall left a
  slit at every piece. The lamps are counted along the curve, and the course drawn from
  above follows its pieces (2026-11-16, the user's word: a tunnel turns in arcs).
- **A mouth is square to its tunnel** (2026-11-11): `site.Plan` refuses a tunnel out across its
  head's corner, since the tube, wider than the corner, runs under the two cells beside, whose
  ground stands in it or, cut, leaves holes under the frame; `site.Square` leads the tool's
  slanting line out across the edges, two cells on before it slants, for a turn in the first
  cell is refused too: its stretch runs along the slope the mouth opens in and its wall
  stands out of it. The same under the
  ground: beside a corner a tunnel crosses the two cells' ground must close over the roof half
  the width off (`Rules.Width`, the plugin's from the kind), or a wall shows through a slope.
  The frame runs in level as far as the topography cuts the ground (`frameIn` over
  `mouthPast`), as high as the cut (`frameOver`, the plugin's `mouthClimb`): a floor falling in
  under a frame laid along it left a gap one saw under the ground through. A mouth is looked
  at with a probe putting the camera before it (`cameras.LookFrom`, `LookAt`, `GRAM_SHOT`); the
  cage lifts an eye put inside.
- **In the finder a sunk storey is entered and left along its links alone** (`crosses`), by a
  body no taller than its room (`roomy`), from piece to piece whatever lies between their floors
  (they run on as one), and the step on the ground from a head into the cell over its first
  piece is refused (`mouthed`): the way there lies down the mouth, where `Surface` drops whoever
  walks it. A head is plain ground with a mouth standing on it, no floor.
- **The seams a search asserts on the terrain fail without a word**: `built`, `lanes`, `limits`
  and `railings` are found by assertion, so a signature changed on one side alone is a board
  searched as though nothing stood on it (it cost the slantwise bridges twice in this stage);
  `spacing/path_finder.go` asserts `*board.BoardRead` against them all.
- The pieces carry `world.Unseen` (the world draws none of them, the plugin's tube does),
  `vision.Transparency{1}` and no shadow; the mouth is the one part with a look. The tube and the
  marks read every dug floor of the board (`Floor.Dug`), whoever built it; a standing room is
  its builder's to draw.
- **A kind's look is a place in the shader's table** (`Spec.Look`, 2026-11-19: a mine is no road
  tunnel): `TubeLooks`, eight looks of five vec4 in the tube's uniforms, the road's first; the
  index rides in the faces' float past `lookShift`, the kind found by `world.Base.TypeID`, so a
  floor dug by no kind of the plugin's is the road's; the marker masks the index off
  (`faceBits`). A stretch runs from a cell's edge to its middle, so its along-coordinate is
  mirrored on a cell's second half: the lamps and the sets are symmetric about it, a texture is
  not and takes the world's coordinates (the rock's noise seamed twice a cell from `at`).
- **A room is a floor with `Clear`, dug or `Standing`** (`Floor.Room`, 2026-11-19), never one
  worked out from its height: a tunnel's piece at a mouth lies at Height 0 and is no room. A
  structure's handle carries `interiors.Room{Sky}` and a `Lamp` by day, so whoever walks in is
  lit as the tube draws it; the chambers' cells link to each other, a room walled but where its
  links lead.
- **The tube walls a chamber as collision does** (`across`, the board's `field.rooms`;
  2026-11-19: opened wherever anything was dug beyond, the world showed round a shaft's end):
  open where its links lead on, a wall round the doorway where a tunnel's links lead in (a
  `doorway` stretch: one wall across at `a`, its four faces the pieces beside, over and under the
  doorway, closing the tunnel's end past the chamber's roof or floor), else whole. A chamber's
  row of lamps hangs over its middle (`span`, `lampsFrom`): counted from the world's x, a 7 m
  cave had none.
- **The courses lie as deep as the tunnels** (`coursesOf`: along the floors, the units' marks at
  their feet; the user's word, 2026-11-19): on the ground over them a tunnel going down under a
  hill looked as though it climbed it.
- The ground is cut over a mouth by the terrain's shader from marks in the lattice's free
  channels (the heights' blue and alpha, the normals' alpha at the cell's corner), found by the
  topography in its Publish as the board's passage moves; `U.Mouths` keeps a board without
  tunnels from reading them.
- The cameras needed no change: the cage is free in the room over a sunk floor
  (`topography.Read.Free`), so the eye inside a unit is the unit's and the arm behind it
  shortens before the walls. Over a map's storeys the room is at the storey's height at the
  point (`BoardRead.DecksAt`): at its middle's, the eye of a walker riding a long climbing tube
  stood over the ground or in the rock (2026-12-01). It ends `sunkCover` under the ground drawn
  and `Grain` tells that cover as thin there: else the arm behind a walker in a shallow tube
  stepped over the cover (a quarter of a cell a step) and stood in the air over the ground.
- **A map's tubes are drawn as a lattice's** (`mapped.go`, 2026-12-01): a stretch a pair of a
  way's stations (closer than `stationApart` merged: a mitre longer than a tiny stretch left its
  walls apart), the ways walked from a head on, so the lamps count on across ways and storeys;
  a crossing into a neighbour's storey is one meeting with its partner, mitred where two ways
  meet; a head framed (`sloped`, following the floor's climb: the lattice's level `frame` run in
  far hung its lintel into a climbing tube), a dead end walled, a landing open. Laid once on the
  game's goroutine by board version and gathered a frame by complex for each camera whose view
  draws one of its sectors at L4 or finer; the lattice keeps its own lay, pinned
  (`testdata/lattice-stretches.txt`). The roofs and frames are fitted to the ground drawn
  (`board.Heights`, the meshes read) as a complex comes into view and as its finest ticked level
  changes, and once `fitAfter` publishes later, the finer meshes read meanwhile; never a frame:
  the level's height image is the ground before the map holds it behind a portal, and clamped
  by it every roof dipped right behind its mouth. At L4 the margin grows by the L4 meshes'
  tolerance (the level's manifest). A roof's sink rides in the faces' float, 7 bits an end past
  the look's place, so a lattice's instance is unchanged.

## interiors

- Made over the world and the board (`NewPlugin(w, brd)`), its `RunPlan` after the board's; it
  is a `world.Self`, without which it was never installed. A room is a `world.Whole` marked
  `Room`, a tag (a query takes it by `goke.Include`), whose pieces are floors with a room; the
  handle's `world.Z.Altitude` is its floor.
- **Whoever builds a room says what gets in**, on its handle's `light.Shelter`: the buildings lay
  a house's openings once, from the panes the shader draws (`paneOf`'s constants) where the
  ground outside lies under their sills, and its door; the underground none. Never a second
  copy of the windows worked out apart. A component holds no slice (a save could not encode it):
  `Shelter.Openings` is an array of 32, `Opens` adding one.
- **The light inside is the GPU's** (the user's word, 2026-11-19): the interiors write
  `light.Sheltered{In}` alone; the light lays the shelters in the frame at places kept by entity
  (`shelters.place`), so its publish and the world's marks agree in either order, and the
  shaders work the sun through the openings out at the pixel (`gram-render`). A room's identity
  may be 0, goke's first entity: whether one is in a room is the presence of `Inside` and
  `Sheltered`, never a zero.

## forest

- A tree is the world's entity: the fell pass removes one through `world.Write.Despawn`, as
  everything a plugin takes out of the world, or the world's count and its cascade miss it.
- The world has no canopies (2026-11-18; it held them as `Slot.Canopy`, `CanopyLook` and a
  setting till then, a specific thing in the general plugin): a tree's look is
  `Slot.GivesWay()`, what it gives way to is what a game's looks declare `Slot.Uncovered`, its
  units, and the mechanism is render's (`gram-render`, "What gives way"). Before which cameras
  is the world's, general for whatever gives way (the user's word, 2026-11-18: only in the
  tactical view, a checkbox on a boolean of the resource, on for the tactical view and off
  for FPP and TPP from the start): `Settings.Covers` (a negation, the zero the start) and
  `Settings.GivesWayRiding`, `GiveWay{On}` and `GiveWayRiding{On}`, two switches under
  `control.Game` shown where a look gives way and one is uncovered, read at the publish and
  asked a camera in Compose by how it is fastened (`camera.HowOf`: `Behind` and `Inside`
  ride).
  `Slot.Cutout()` has a look drawn in render's cutout pass (`flagCutout`, `CutoutLook`),
  spread to kin like `Lying`; `renderer.mark(cutouts)` and `renderer.ways(bared, giving)` from
  `SetAtlas`.

## forest

- The world refuses, without a word, a part standing for good whose box lies over another's
  outline (`spawnSystem.taken`), and a tree's box is its crown: a tree asked of the outlines
  by a measure of its own (`Config.Clear`, a stand's `Within`) is spawned
  `SpawnPart{Outlined}`, or a town's trees by its kerbs and walls never stand, whatever the
  stand's own test says.
- A tree's `Side` is drawn on a square stretched to its crown across and its height down: a
  drawer must squash what it draws by the tree's height over its crown, or a round crown is a
  tall ellipse (the topography's `side` helper counts in crown widths); the sprite is
  `spritePx` times that ratio, up to four, so a tall tree's crown keeps its pixels. A crown
  wider than the world's `MaxSize` is refused as the part spawns, a line in the log, no panic.
  `Types.Entry(name)` is a tree for a rule of another aggregate (the settlement's palms); it is
  checked with the stands' mixes as the looks are declared, since the Rules of a board's figure
  run before the forest's kinds are defined.
- `Spec.Sway` is the tree's look `Slot.Swaying` (the world's renderer hands the look that sway
  where the entity's `Appearance.Sway` is 0, so an effect may still turn the knob); the
  billboard's instance carries it and the shader leans the top by the air's gusts. Seen from above
  the lean is the CPU's (`Weather.Sway`).
- Made over the world and the board (`NewPlugin(w, brd)`), no pass of its own: the trees come and go
  by the world's `Unfold`, `Fold` and `Folding`. `Types.Define(name, Spec)` registers a kind of tree
  on `board.StandingTemplate` (so `Fixed`) with the plugin's `TreeRole` (its rule despawns the tree
  at `Folding`) and the game's `Spec.Roles`; `Spec.Solid` adds a `Collider` of infinite mass; a zero
  `Shadow` is `Baked`. The looks are declared by the plugin's own world figure: `Side` at L2, a
  billboard, or on `Slot.Upright()` where `Spec.Body` says (one sprite on the four sides and the
  top: a top look of its own needs the world; measured 2026-11-08: 26 000 bodies in the frame at
  zoom 1 over Madeira cost 6–7 ms of drawing, 60 → 49–55 FPS, so the body is the kind's choice and
  the topography's trees are billboards; the GPU scene of stage `v` is where 130 000 quads belong),
  `Top` at L3, `.Nothing(L4)` (an L3 look counts as declaring L4, so without it `stand()` would
  refuse the photograph; a tree draws nothing at L4 till its sector's photo is ready, and a world
  without sheets draws them far off itself, below); nil drawers are drawn of `Colours`.
- `Spec.Parts` (`model.Part`s in the paints `forest.Leaves` and `forest.Wood`, 2026-11-18) gives
  the kind a body (`world.Atlas.AddBody`; the rule is CLAUDE.md's, the seam `gram-render`'s): its
  sprite and, with no `Top` of the game's, its L3 look are the body photographed, so a game
  draws no picture of a bodied tree, and `Colours.Bears` dots its leaves. A part reaches no
  further than half the crown's width off the foot, its own half width counted (`Body.Check`,
  at `Define`, naming the tree): a card is as wide as the crown. Madeira's trees are all bodies
  (`relief/tree.go`: a form lays clumps, limbs and fronds in crown widths).
- `Stands.Define(name, Stand, rules...)` defines the role a game's forest kind (`Aggregate` +
  `Field`) plays: one `Unfold` rule a plot. The lattice cuts a cell into k×k squares (k the
  smallest even number with k²/2 ≥ `Density`), plots on alternate squares, jittered from a fixed
  PCG(7, 11) table; with `Density` 1.5 and `Jitter` 0.25 the plots are the old topography demo's.
  A plot is sown when it lies in the part, on a listed cell and `lod.Seed(forest, sector·plots+k)
  & 0xFFFF` is under the density's share; its kind is drawn by weight (bits 16–39 of the seed)
  among the `Share`s whose band (`From`, `To`, world height units, zero unbounded) holds the
  ground's height at the jittered spot (the board's heights; 0 on a flat map); no band holding,
  nothing is planted. A single share with no band spawns straight and reads no height. `Felled`
  holds for a `Fold` with fewer parts than the stand plants in that stretch; a `Stand.When` is an
  effect of the forest choosing between stands (forest-army's thinning).
- Every tree's look is `.GivesWay().Cutout()`: whole sprites (the `seeThrough` of 3/4
  opacity baked into the pixels is gone from the plugin's `crown`/`standing` and the
  topography's drawers since 2026-11-09; it made the trees translucent in every view and in
  the sheets), left out in part only before what is uncovered, drawn in the cutout pass
  throughout.
- A stand tests the spot the tree stands on, shaken (`shaken[k]`, where it spawns and reads the
  height), not the plot: `grows(at)` is the cell's bare kind among `Cells`, no way's band of the
  cell or of a neighbour reaching it (`onWay`: the hub of `Width/2` and a strip to `StepOf/2` per
  `Links` bit, the geometry of `terrain/decks.go` `inBand`, widened by `Width/4 + widest crown/2`,
  the widest crown of the Mix read lazily from the Types, defined after the Rules section) and no
  deck over it (`DecksOver`). A road built later through a standing forest is issue #57.
- **Far off, where no sheet stands in** (`far.go`, `shaders/far.wgsl`, 2026-12-01, the user's
  word: from Pico do Arieiro the woods were colour, not trees; a sheet's texel on the island would
  be 17 m): an `Overlying` Direct in the cutout pass, off while `Read.Sheet` has images or texels
  (a lattice's board opens them). A sector's list is what `sown`/`drawn` give under the same
  `(whole, sector, box)` an Unfold tells (`Read.FieldParts`, the roles off the field's tags; a
  stand with a `When` is left out, its effect not read), each at the box the spawn lays and
  `Space.Place` places, `GroundAt` its middle, `world.TurnOf` its turn; ranked by the seed's high
  bits (a share is the trees ranked under it, a prefix), a plot's rank and share sown read before
  the board is asked, so a list is laid only as far down the ranks as a share asks, 16 384 plots
  a publish, nearest first; kept by sector (8192, the least lately wanted let go); the feet set
  anew as the view draws a sector finer and once more 60 publishes on (no signal tells a finer
  mesh read). A camera's draw gathers the sectors its view wants
  into one `render.Instances`, kept while the set and the shares (steps of an eighth of a
  halving) stand. L3 or finer only where `Read.Unfolded` is false (the stretches as the last
  step began: the parts spawn the step after the Unfold), L4 all, L5 `thinned`: (s/From)², grown
  by From/s, shrunk over the range's last eighth. The card: the side by `atan2` in the vertex
  stage from a table of the kinds' photographs (a texel a float, `pack4x8unorm`), the billboards'
  upright and lying geometry, a ball's mean tone in place of the per-pixel ways, four linear taps
  over the pixel's span of the photograph (one nearest texel a pixel sparkled with the bodies'
  dots far off), under 12 px turning to the photograph's mean (`mean.wgsl`, once, on the GPU:
  minified, the bright dots read as pale green specks on a dark wood). Test: the far list equals the trees an Unfold spawns, tree for tree.
- The sector's side comes from the world (`Read.SectorSide`). The demos: topography's `woods`
  (`forest.go`: laurel, pine, heather by height; `tree.go` the specs), forest-army's `forest`
  with its felled role and two stands.

## buildings

- Made over the world and the board (`NewPlugin(w, brd)`, after the forest, run right after the
  world in `update`); `WithAir(sky, ground)` in the scene beside the topography's
  `WithAtmosphere`: the buildings are hazed only where the ground is (its `Haze` setting, read
  at the publish), or in bad weather they stand in the fog's colour on a clear ground.
  The buildings are lines kept by sector in `Res.Stood` (`Write.Spawn` off a level's file,
  `Write.Stand` from a game's code), saved with the game; `Restore` lays them anew.
- A building is drawn by the plugin's own Direct (`renderer.go`, `shaders/solid.wgsl`: an
  instance a part, the vertices from `vertex_index`, eight vec4, kept on the GPU a sector,
  `render.Instances`), at every level, from the lines, never from the entities, and is in no
  sheet (the user's word, 2026-11-12; CLAUDE.md). Its foot is the lowest ground under its
  body's corners, its storeys are counted from the highest; the buffers are laid in `Publish`
  once the board's heights are there.
- The level is the sector's in the camera's view (`view.Sectors`): fine parts under
  `Strategic`, coarse (bodies, no windows, no `Fine` parts) from it. **A picture drawn in
  layers draws the Direct once a layer**: `Draw` keeps the sectors showing in the layer's
  window and not wholly within the next layer's (`camera.Inner`, `Transform.Shows`), a
  sector's box widened by `overhang`, half the widest building.
- The shade and the lamps are worked out a vertex, not a fragment; a wall takes no shade of the
  blocks (`standingShadeAt` would shade it with its own block), so buildings shade the ground,
  not each other.
- A building is an entity only in a stretch unfolded: the game's settlement gives `Raise`
  under its `Unfold`; the plugin's system, run after the world's in the same step, finds the
  stretch (`world.Read.Unfolding`; a preview is skipped) and puts a `world.SpawnPartIn` a line
  in the settlement's name. Its box is the turned rectangle's, so `Entities.MaxSize` must hold
  it: raising `MaxSize` doubles the space's buckets (`MaxSize × capacity` up to a power of
  two) and `Sectors.Buckets` with them. Madeira 100 m keeps `MaxSize` a cell and stands
  buildings of 6 by 4 m (29 by 19 units at 15 times life), turned by quarters alone.
- **In the Spawn section the board has no cells yet** (seeded, populated after): a game
  standing things by its cells there reads `board.Level.Kind` (the demo's `settle`), never
  `Board().Bare`, which tells nothing till the first step; its rules read the board.
- Madeira's settlements (`building.go`, `settlement.go`): a building a built cell no way
  crosses (nothing stands on a road or in a river), against the edge its cell's seed picks
  (`lot`), the quarters across the cell its yard: the lamp of a part's heart and a garden's
  tree stand there, by the same `lot` in the rules as in `settle`.
- **A house with a door** (the user's word, 2026-11-19: a unit walks in, a level floor also on
  a slope, the sun through the windows): square to a square grid on whole cells (`houseOf`
  refuses one turned or off them with its line), its room on `RoomStorey`, the last (bridges
  the first, the underground those between); the floor at the ground in the middle of the
  door, laid off a level's heights in the Spawn section, where the board has none yet. Its
  pieces carry `world.Unseen`, the plugin drawing the room with its building.
- **On a board of a map's cells a house is its walled cell** (2026-12-13): the map maker bakes
  one cell a building (`site.Building`, `grid.Mapped.Walled`), `houseOn` finds it under the
  line's middle and takes its door from the stretch it shares with its one neighbour, the room
  one `cell.Floor{Standing}` on it `mapfile.FloorOver` up; a footprint whose cell meets none
  stands without a door (`footprints` drops it). The map's `entrance` width is the gap in the
  walls, the kind's `Spec.Door` what is drawn and what limits a body. A leaf opening
  outward is a wall to bodies a door's width before the front: a walker passing close along a
  row of fronts strikes it, so a house opening so stands back with a path; the demo's row
  opens inward (`Spec.Inward`) and stands on the pavement, whose cell the bake joins to the
  house's across the door. A building
  gaining or losing its neighbour by a road built at its door keeps its door as laid till a
  load.
- **Near, the solids are drawn among the figures** (`near.go`, an `Overlying` source, so they
  give way: `world.Write.GivesWay`, asked `Read.GivesWayDrawn(cam)`); far, at the strategic
  scale, with the ground as before. Three forms by the feature's table: whole to L2, plain at L3
  (the user's word, 2026-12-12: L3 is the first simplification, still the solid, its door and
  windows a texture: the same parts drawn with `SolidPainted`, no insides, no leaves, a house
  round an uncovered entity whole all the same), the body under a lid from L4 (`SolidFar` the
  lid, `SolidPainted` the painting, apart). A room's lamp rides in a part's floats over its
  stone flag (`lampStep`), so its painted windows are lit as it burns.
  A house open before the camera (an uncovered entity in its
  room, the settings saying so) is cut away as The Sims 1 cut a house (the user's word,
  2026-11-20): drawn apart (`cut` takes its parts and its inside out of the sectors' ranges,
  `SolidOpen` on), the walls showing the eye their outer faces a low wall where they stood
  (`openWalls`), the others as high as the room, no roof, no other part; `interior.wgsl` draws
  the walls' tops (split at a door in a wall cut low), the ends of those standing over the low
  ones and a door's threshold, the sections in the walls' outer colour lit as the outside. Its
  floor and far walls still
  go into the uncovered depth (`bared.wgsl`), so what stands before it gives way. One shut with
  an uncovered entity in its room is drawn apart too, giving way to none (the switches govern the
  house with a unit inside, the world's `GiveWay` what stands before a unit). A unit's live
  shadow lies on the ground's
  depth alone, so it falls on no near building. The rooms' insides are kept on the GPU with the
  stock, a buffer of their own (the user's word, 2026-11-19: nothing sent a frame that has not
  changed): a frame finds the bared rooms by their places, a range of one each, and a lamp
  burning other than the stock was laid with re-lays it.
- In the board's field a standing room's cells skip their solid kind and stand a foundation
  under the floor (`footed`), and its door's gap is half a wall's thickness wider either side:
  a walker stopped at the cell's edge and in the doorway before.
- **The walls' look** (the user's word, 2026-11-20: Madeira's houses, lime white the most,
  pastels, basalt cantaria): `plaster` over every wall, `ashlar` for the plinth under the
  storeys' ground, `quoined` and `framed` for the dressed stone (`Spec.Stone`), all sized by the
  storey (`storeyMetres`), their detail faded by the pixel's span taken before the first
  `discard` (`fwidth` must not run in non-uniform flow). **A shader laying out windows lays them
  in the units `paneOf` does**: the frames counted in storeys took 3 bays where the panes had 4
  (48/18 over 12/18 floored). A building's colour is picked in Go (`washOf`: the kind's
  `Washes` by their shares, or `Walls` tinted a third warmer and a sixth rosier) and written to
  both its parts and its room, so the cut sections of an open house match its walls.
- **A house's walls are thick** (the user's word, 2026-11-20): `Spec.wall()` (a twelfth of a
  storey unless the kind says, thinner than half a walker, so a riding eye never stands in it) in
  the room's instance; `solid.wgsl` draws the outer faces, `interior.wgsl` the inner a thickness
  in and the reveals of the door and of the windows through it (four faces a bay, the most bays
  a wall of a room has, `innerVertices`). **Which windows a wall has is said in three places that
  must agree**: `paneOf` (the faces and the sun through them), the reveals and `openings` (the
  shelter's light); a window of the door's storey nearer the door than half the pier between
  panes is left out of all three (`byDoor`). `wallOf`'s run is the way `facing` takes a wall:
  `shows` of a wall with the run reversed answers for the wall across it. They stop a body where
  they are drawn: the room's floor carries their thickness (`roomFloor`, `cell.Floor.Walls`) and
  the board's `field.rooms` stands a Standing room's walls inside its cells, its door's jambs
  free ends (a body brushing one slides past, one sideways in the doorway is not thrown across
  the wall). **A wall is handed by the cell it lies in** (`Field.Walls` walks the cells under the
  box): standing outside its cell, a wall met a body from outside only once the body was in it,
  then threw it back by its depth, again and again (2026-11-20: 0.5 m off every house's wall).
- **A kind of a model** (`Spec.Mesh`, `models.go`, `shaders/model.wgsl`, 2026-12-16): the
  plugin draws it from the lines, as its solids: an instance a building a kind, kept on the
  GPU a sector, the mesh whole in `wholeForm`, its coarser one in `plainForm`, and far off its
  boxes (`modelled`: `Mesh.Boxes` as blind parts in `Mesh.Mean`) through the solids' own
  shader, so the far path knows nothing of models. The meshes are readied in the Looks
  (`world.Atlas.Mesh`, the plugin's own figure). What only an entity carries, the outline
  that stops a body (`collision.Outline`) and the shape its shadow is baked by
  (`light.Shadow.Shape`), is there only where its settlement's sector is unfolded, as every
  building's entity; a world's `MaxCount` reached, the spawn is refused without a word (the
  demo's fountain stood drawn, stopped no one and cast nothing at 64). A model's foot is the
  highest ground under its box's corners (2026-12-16: at the lowest the hill cut its uphill
  side), its last part a footing (`footingOf`, the box round its walls' foot) from the lowest
  ground up to it, the one part of a model laid near too. Its wash (2026-12-16) rides its
  instance's third vec4 and is multiplied into the paint by `modelMark`'s share, the far boxes
  taking `Mesh.MeanIn` of each wash (`spec.washed`). In a marked material the image's alpha is the
  share of the picture's own colour, so `Marked` drops its cut and the world's L3 images take
  plain means of such a mesh (`smaller`, not weighted by alpha); Blender's exporter keeps an
  image's alpha only where the material's alpha is linked to it, and the picture's colours
  under a clear alpha must be the lime's white, never black.
- **A model's inside and door** (2026-12-17): the file's plan (`model.Plan`: cube empties
  `room*`, `door*`, `stairs*`, points `lamp*`, the part `leaf*` hung on an upright hinge) is
  told the shader by the vertices (`modelRoom`, `modelGlass`, `modelHung` in the last word)
  and by rows of the poses' table (`Buffers.Lamps`, a row a room), never a uniform array. A
  triangle is of a room where it lies in it whole or its part hangs on the room's cube in the
  file (`gltf.Vertex.Room`), else it is lit as an outside: the demos hang there the inner halves
  of the reveals, the flights and the sides of the holes upstairs, which cross a room's box. A
  pane whole is every other pixel glass (the cutout pass blends nothing), none of it seen from
  within. A model's door has no `Spec.Door`: it is the plan's door its leaf hangs by (`doorOf`),
  an entity of the kind `doorName`, a part spawned beside its building at `Raise` (`hungRow`,
  its key `freeDoor(sector, n)`) or, where the model stands its rooms, a piece of its rooms'
  whole keyed by its room's cell (`layModel`; `hinge.Key`: `p.turn`, `leaves` and the frames'
  `swinging` go by it); the instance's float 6 is the row its leaf is posed in (`Meshed.Bent`,
  patched in place by `stock.swing`; a positive turn about the upright swings a leaf running
  along +y towards -x, `modelDoor.way`), its rooms' lamps a nibble each, six a float (the 24 bits a float32 holds
  exactly) in float 7 and two more vec4 (`lampsOf`, `lampRooms` 32 over all storeys), the last
  the room its door opens from (the leaf lit as that room).
- **The steps before a model's door** (`stairs.go`, 2026-12-17, the user's word: straight where
  they fit, winding only where no straight flight stands; along the wall where the path lies
  that way; railed where long and steep): `Spec.stairs` tries straight, along the wall right,
  left, then the winders, a shape refused where it falls past `Spec.Stairs`, lies over anything
  standing for good (`surround.taken`), ends on water or a hole (`wet`: never on solid ground no
  walker crosses, a town's block a house stands on, which took most of Funchal's steps away) or
  before something barring the door; the one ending nearest
  what the door is joined to wins, else the fewest steps. They are solid instances laid near,
  leaning rails and tapering winders (the eighth vec4), the socket at their foot; they stop
  neither a body nor the camera but where the house stands its rooms (`fences.go`).
- **A model's rooms** (`plan.go`, `mapped.go`, 2026-12-17, the user's word: a room a cell, a
  storey a level, stairs a flight within one cell): `laidOut` on a square lattice (turned by
  quarters, each ground-floor room on whole cells, the door in the middle of an outer edge, each
  flight in a cell of the rooms it joins), `laidOn` on a map's cells (a room on the walled cell
  under its middle, the cell's middle kept by the bake, `CellCenter`); otherwise it stands as
  before, door and lamps, no one inside. Storeys by floor heights (`storeysOf`), the top on
  `RoomStorey`, those under it before. **The landing before the door is a band** (`Width > 0`)
  linked towards the door, laid on the room's storey: a floor over a whole cell with no room
  and no links the finder takes for a ramp from every neighbour's ground. **Nothing but
  `fences` stops a body round a flight's hole**: one crossing the band otherwise than along it
  falls onto the flight, so the fences stand both sides of each flight and the hole's foot
  upstairs, and the walls between two rooms of one storey (on a map's cells the board leaves
  the edge two walled cells share open: the building stands it, `shutOn`). On a lattice the
  walk off a flight's head goes aside, past its rails, and on by the room's middle, or, where a
  flight covers the middle (a stair hall's half turn), by the board's `Stand`: the place
  farthest from walls and bands among those the floor's own ways reach (under a flight the
  clearest place may lie past its head, come to by nothing but the flight). The house is cut
  round the storey the feet stand on (`model.wgsl`, `SolidRoomFrom`/`SolidRoomTo`: nothing over
  the room's top, the near walls low), so a model's walls must be closed at their foot; on a
  flight a unit counts to the room below till its feet are a step under the upper floor.
  `cage.go`'s `modelHall` is hollow in the rooms' boxes, the doors, the passages and the
  flights' legs. On the streets demo the doors, doorways and flights are 1.5 m: a walker's box
  does not turn with a house askew.
- **A model's rooms hung on a lattice** (`hung.go`, `grid.Roomed`, 2026-12-17, the user's word:
  walking into a house on a lattice is a change of the search graph alone, the board and the
  map untouched): a model standing otherwise than `laidOut` takes has each ground-floor room
  and its porch a kept number past the lattice's cells, in the HPA* cluster of the lattice
  cell before its door, that cell one way more a door (32 ways a cell at the most). Hung as it
  stands as a fact, not as its sector unfolds (`hangPending` at the first step for what `Spawn`
  stood, `rehang` after a load); **many at once go through `HangAll`**: each `Hang` copies the
  kept numbers' table behind its atomic pointer. The count of kept numbers is part of a save.
  The outline of a model standing its rooms is its ground floor's walls (`Spec.walled`), never
  the mesh's hull: eaves over the door barred its own threshold. A landing before a door whose
  ground rooms lie on storey 1 is a band on the bridges' storey: `keepBridges` leaves out a
  band linked into a room. A spot for a goal keeps the asked level wherever that level is a
  room's floor over the whole cell (`wholeFloor`): aloft the top storey was taken. The walk
  to a door starts as far out as the leaf swings (`doorClear`, `offDoor`), the way out told
  by the room's middle, never the lattice cell's, which may lie inside the house; across a
  room it rounds the bands of the flights it does not climb (`BoardRead.Bands`), their
  corners drawn back into the room. A walker's box does not turn with a house: a 0.9 m door
  at 45° passes a body up to about 0.63 m.
- **A house's insides are laid at the close scale alone** (2026-12-18, the user's word: rooms,
  storeys and stairs matter riding a unit; the tactical view ignores them): `raiseSystem.near`
  over `world.Read.CloseSectors`, which the world holds past the levels' own by the ladder's
  `Fold`, so a sector on the edge does not lay and take down. Farther off a house is whole to
  the cameras and the routes, and a unit sent in stands on its ground floor. A building
  standing is an entity (`Stood`), a hung room one (`Hung`): state in the ECS, found anew after
  a load. Trap: a building that is no entity (a level's house under no settlement's `Raise`,
  board/streets) gives the light nothing and casts no baked shadow.
- **The buildings hold the cameras** (`Read`, `cage.go`): the parts as `lay` lays them, a room
  hollow within its walls' thickness, its door open through it, its windows glass; indexed by
  the board's cells and
  laid at `Publish` with the drawn parts (laid at the first query, it took the ground before the
  board had one: every building at 0). A house an uncovered unit stands in opens before the
  cameras `Res.Settings` say (`Shut`, `ShutBehind`; never inside a unit; 2026-11-19, the user's
  word: Madeira's tactical shut at the start, TPP open): cut away there (`opens` over the frame's
  settings), free to the cursor and the eye; a unit behind a building stays the world's switch. An
  eye in a room: `interior.wgsl` draws its four walls and its ceiling, `solid.wgsl` leaves the
  body out (`eyeIn`).

- **A kind of a kit** (`Spec.Kit`, `assembled.go`, 2026-12-25): assembled along its line's
  outline (`Row.Ring`, kept in `Res.Rings` by `Stood.Ring`, the row's box worked out round it),
  the ring told with a positive shoelace area so a wall from a to b has its outside at
  `(d.y, -d.x)`. A bay's model lies along x about its middle, **its outside the way its y
  falls**; modelled in Blender with the wall in the YZ plane, its outside towards +X. Whole, a
  bay is an instance of the models' shader stretched along the wall (`way.w`) under a stock
  key of its own (`kind + "\x00wall"`); the walls are thin slabs of the solids' shader, all of
  them plainly and far off with painted windows, whole only the party walls, those too short
  for a bay and the footings; the roof is triangles of `roof.wgsl`, a hip the outline moved
  in by halves till it holds (`moved`), level over what is left. No door of it is walked
  through, no courtyard is cut, its shadow is its box's. A part past the world's
  `Entities.MaxSize` is refused and still drawn: the lines draw, the entity is missing.
## mosaic

The ground as a mosaic of cells round points (`github.com/kjkrol/mosaic`, joined by `go.work`),
gram's third grid. The package is the map maker's and no plugin (stage W3, 2026-11-26): it lays
a level's board (`Map.Lay`), counts it (`CensusOf`) and bakes its ground into the level's tiles
(`Bake`); a game plays and draws what the tiles keep through the board
(`grid.DefaultGrids.Mosaic`) and the topography, nothing of the diagram worked out as it runs.
`examples/look/ground` does so too, its level baked by `make level-look-ground` (the demo's
`-bake`) into the user's cache.

- **The library speaks metres, gram levels**: `Baking.Tolerances` is the one place a level
  becomes a tolerance; the ladder is the world's, untouched.
- **The board is `mosaic/site`'s** (2026-11-24, stage 3): `site.Lay` lays the map's network
  (`roads/site`), the proof's rules written anew; the package maps the board's kinds onto the
  kinds of the ground's surface its meshes carry (`shownAs`, `Kind`). A road is laid twice on
  one path, in full up to `fullUpTo` and plainly from `plainly` (the board's `Plain`, ribbons
  at the strategic scale), a junction the same.
- **A strip's rows hold its edges**: each strip's row is the mirror of the row inside it
  across its inner edge, from the carriageway's lanes outward, and where that would stand past
  the strip's far edge the strip inside gets a row as near the edge as the narrower lets
  (`rowsOf`); the verge's outer side meets the ground's own points, the bank (drawn alone)
  closing it in the picture. A cell is a group of the library's (`plane.Group`): its points
  may stand 12 m apart (4 m beside another road or a junction's ground) and the view's own
  between, and it stays one cell.
- **Every cut across is a pair of rows mirrored in it**: a junction's end line and a cut of a
  strip every 400 m by the library's `Head`/`Tail` (a station 0.5 m either side) with the
  middle's points across from the arm's lanes; a joint of two cross-sections by points either
  side at every row of both, or either side of the other's edge where a row lies on it (the
  proof's 0.45 m). A corner's pavement and verge rows are the arm's strips (the From's unless
  only the To's has a pavement), so the end line between them needs no pair.
- **What gives way is the proof's order** (`turn*`): lanes, middles, islets, joints, squares,
  pavements, the land between roads, verges, caps, islands, banks; a road's point gives way to a
  road with the say (`rank` by highway, then the network's order) by the proof's distances, a
  junction's to any road not its own. A verge gives way to the verge of a road with the say too:
  without it two one-way carriageways side by side chopped each other's verges into dozens of
  cells (a lane had 94 neighbours). Its points stay, standing as that verge's (`vergeOf`,
  2026-11-25): dropped, they left the kerb of the road giving way held by nothing past it, its
  lane's cell bulging ~0.8 m into the land with a tooth at every station (the dual carriageway's
  teeth); and no bank stands within another road's, where it would stand amid that verge. The
  view's own points (every 4 m) count as a row's presence when a point keeps its distance; the
  game's alone left verges in hundreds of pieces. A road ending inside another at an angle with
  no place there is cut back to clear it.
- **The pieces' rule needs the ground's own points of the game's**: the far side of a verge
  meets them, and a verge's far reach falls in pieces where they stand. `Map.Lay` hands
  `Config.Terrain` the relief of every rung (`Keep >= within`), as a part laid in full and the
  census hold it (2026-11-25, stage 12f), each square worked out once for every block asking
  it and every tile of a level kept read while it lays: with the level's 16 tiles held, the
  blocks' squares decoded the tiles' images again and again (look/ground's 8 km board took
  3 min to start, 3 s so). A cell's pieces and neighbours are the plane's
  (`Neighbours`, as the census counts them), the mirror in an edge telling only its length: on
  an edge of millimetres it goes astray. Points past the world's edge are dropped
  (`Config.Area`): the plane holds none, and a verge on the edge came out in pieces. Judge the
  rule on the true diagram (the board and the relief, groups put), never on the board's own.
- **A level is files** (the user's word, 2026-11-21), read by `board/mapfile` (the user's
  choice of place: the mosaic is the board's third grid, so a map's format is the board's; no
  package of its own in gram's root). `Load` and `Cut` are thin entries over it: the network
  by `roads/site` from the level's road table, the manifest's `mosaic:` part. The ground's own
  points are worked out from the level as it is laid, never stored in it; the board's are
  (below). The tests load their map from a level's files
  (`board/mapfile/testdata/level`, `roads/site/testdata/funchal`), never a `Map` built in Go
  (the user's word); a network of one road built in Go serves the count of cells a kilometre.
- **The board is laid by the map maker, never by the engine** (the user's word, 2026-11-24:
  worked out live it would run very slowly; the island's takes 40 minutes): gramap lays it with
  `Map.Lay`, keeps it in the level's tiles (`mapfile.CutBoard`) and holds it to `CensusOf`; a
  level whose tiles carry it is laid from them, `Map.Roads` nil, no network built. A tile keeps
  points with their groups, never cells' shapes: the plane makes the same cells of the same
  points (`TestABoardReadFromTheTilesIsTheBoardWorkedOut`, its seams `networkOf` and `layOf`
  panicking). It holds only while a part reads its own tile's points in the board's order
  (`BoardWithin` leaves out a tile a box only touches; the part keeps those `partAt` gives it)
  and the masks as the computing path gives them (a box's overlap, edges counted). Whatever
  moves a point of a board (`mosaic/site`'s constants, `roads/site`'s network, `Map.Lay`'s
  terrain) is a new `site.Rules`: a board of other rules is refused, never laid. The census
  is counted a window of parts at a time (`censusSide` 2048 m, laid with `censusReach` 512 m
  round it): a cell by its first point of the game's, a junction by its first place, a sample
  by where it lies, the ground's own cells (`Census.Ground`) where their points lie, those of
  windows the board has nothing in from their parts' relief alone, never laid: their cells'
  pieces and neighbours go unjudged (the open sea, the empty mountains; laying them was some
  six seconds a window, 435 on the island with its sea). A window lays farther than its reach
  where a cell it counts reaches farther (2026-11-25: a separator wider than the reach, met
  once the island's frame moved the windows); what is sampled near a core's edge still wants
  the reach. A group whose points are all the view's (`Census.Bare`:
  four on the proof's 2 km at the level's edge) is in the table and on no cell of the game's.
- **A ground wider than `layBlock` (2048 m) is laid as its board a block at a time** (2026-11-25,
  stage 12, the island): the island's whole `site.Lay` passed 9 GB unfinished. A block is laid
  with `layReach` (512 m: a strip's longest cell, 400 m, and what it meets) round it, half the
  processors' blocks at once, taken a row at a time once the rows round it are laid;
  `site.Lay` lays nothing lying farther than 64 m off its `Config.Area` (`away`), so a block's
  memory is its own. A cell is told by its least point of the game's, and a point takes what
  the block holding its cell's least point made of it (`owned`, 2026-11-25, stage 12f): two
  blocks seeing a cell's ground apart mend it apart, and a separator's picture's own points far
  off (one land's narrow spots share a piece of its spine) gave two of them one name, the
  census seeing it in pieces. The cells of land no road's (`numberOf`'s, a counter of one
  laying) are numbered anew as the blocks meet them. Held to the board laid whole on the test's
  stretch and on the 2 km of Funchal, the 9 032 cells alike; a reach too short splits cells
  at the blocks' edges.
- **The flat ground is one cell a square** (2026-11-25, stage 12b: the island under the user's
  ceiling of about 409 600 cells): a square of 256 m from the world's corner, its heights within
  `within`, nothing of the board in it (a point, plain or not, or a mask's box), is one cell of
  its points of the game's but those reaching past 384 m across, of the largest piece they
  make (`flatten`, in `make` and in the census's windows not laid). A point's reach and its
  neighbours are its region among the ground's points of the game's of every rung within
  `flatBand` (64 m) of the square, read in a band round the part, and of the sparser rungs as
  far as 256 m, sorted by place: the same set and order whatever part holds the square. The
  true diagram has only more points, but for one a mask nearby hides: the 16 m under the
  user's 400 m are its slack. A square wider than its part
  reads its relief whole and the board of every part under it. The board's laying sees the
  ground ungrouped (`Map.Lay`'s `Terrain`): the board stays. Traps: the coarsest rung is far
  from a maximal packing (a place up to ~124 m from its nearest point), so a square's points
  alone reach ~500 m across; a reach fixed per point (64 m past the square) left 4 % of the
  sea's points single where the bound on the whole cell leaves 0.5 %; a point by a square's
  edge may have only other squares' round it, the square's cell in two pieces (three on
  Madeira); over the flat sea a point of the finer rungs with no plane to be judged by stands
  at every tolerance, a point of the game's the coarser rungs alone miss (the same three
  pieces, read among those); the band alone, nothing past it, leaves a point by the square's
  edge a region not known whole, single (two a square, the island 44 000 cells over the
  ceiling). Dropped: quarters of 128 m for the coast (at most 900 of
  Madeira's cells: its sea points lie where the shoreline crosses). Paul da Serra is not flat
  at 4 m (its squares span 15–65 m).
- **A level in tiles** (`Cut`, the layout in the README): two tiers, `0` and the overview `3`
  (eight times the side, every eighth pixel, the roads and the squares, no way to walk, and
  what `Cutting.Overview` says is seen from far off: the network is read from it). A feature whole in every tile it touches
  within the margin, read once by its id; an area wider than a tile clipped; a tile absent the
  sea, so a level's land lies over zero.
- **The ground is laid a few parts at a time** (`ground.go`): one plane, which is what leaves
  no seam; a part is a square of `Map.Tile` (a level's tile; 512 for a map made in Go), and the
  census and the bake have the parts of a window and its reach stand in full (`stand`), the
  rest taken off, the parts worked out on every processor and put in their order. A part puts
  the board's points that lie in it and every mask that reaches it, an origin a kind: a cell
  lies in every part its points do (a group is the plane's, not an origin's), so no road is cut
  where it leaves a part. The roads' network is read from the overview, which `Cut` always
  gives them to. The run time that laid the parts as the cameras moved (an outline, the ground
  told from afar as a grid, a batch swapped whole) went in W3, `examples/look/ground` with it.
- **Few cells of the game's is the point of the mosaic** (the user's word, 2026-11-22: dense
  where needed, as few as can be elsewhere; a road built of cells every 12 m "kills the
  optimisation"). With groups a strip is one cell however close its points stand: a
  kilometre of a straight road of two lanes is 18 cells (`TestARoadIsFewCellsOfTheGames`;
  the 96 m spacing was the stopgap before groups). The verge's row is the game's: it closes
  the pavement's outer edge, and drawn alone it let a pavement's cell spread over the ground
  beside the road. Look at the game's diagram, never the view's, when judging it.
- What the library was given for it (mosaic v0.2.0): the points scattered rung by rung from
  the sparsest down, so a part's are the whole's (the greedy thinning before depended on the
  area asked); `TerrainPart` origins under masks found by place; a kept queue of the cells
  waiting, so an update costs its budget; buckets in blocks, so a sparse cell's cut passes the
  empty ground by. Measured: a 512 m part made full costs 0.37 s of updates at tolerance 0.
- A pixel may show through where many slivers meet at a corner's middle: the cells' corners are
  kept to a millimetre.
- **The land beyond a kerb is told station by station** (stage 5, 2026-11-24): a stretch's and
  a corner's stations are the plane's own (`stationsOf` reads them off two rows), every row
  put by hand, cut again (`Head`/`Tail` 1) where the network's reaches change what stands
  beyond, so a pavement ends on a line across. Separator cells are the land's (the network's
  face), cut along its longest stretch every 400 m: a tip, a nose and the reach between are
  one cell without the proof's joining. The proof's bundles (one road's stations carried
  across) are replaced by each side laying the pair at the far edge too (`rowsBeyond`):
  without it a 1.5 m median had teeth a metre deep between the two sides' stations. Every pair
  along a narrow land's edge is as deep whichever side lays it and square to that edge (W7c):
  pairs of two depths, or laid square to the road across where the land narrows, sawed it. The
  two sides' reaches may disagree on a pavement kept: the kerb across that keeps one by its own
  reach gets no pair from across (a lane's point stood amid its pavement's pairs). Traps
  met: a dead end the board cuts back still faces the kerb in the network's reaches (`beyondAt`
  asks the road laid); across overlapping carriageways the ray leaves through the far kerb, so
  the kerb across is the near one, else the mirror rows take the far lane and the lanes
  fragment; a row folding back over its road on a tight bend (the library's `Line` keeps it)
  is dropped, the middle's alone kept; a square's fill captures the kerb between stations 12
  m apart, so a road beside a square stands 2 m apart, and the square's outer row there is the
  land the kerb keeps (`kerbsLand`, a corner's too), else its edge scallops. Judge on the
  proof's 2 km (gramap's level), the pavements sampled only where the network keeps them.
- **A junction's outline holds its cells** (stage 5, 2026-11-24): the rows alone left the
  middle leaking past the outline wherever a corner folds or steps (a wide arm ending a metre
  from its place, a narrow road going on wide), where lanes are wide (one row on a 4 or 5 m
  strip) and round tight bends. The mirrors (`mirror.go`) run after `accept`, so they check the
  area, clashes and other roads themselves; a mirror is taken across every piece of the outline
  in reach, not only the nearest (a point by an end line's kerb needs both). Traps met: a mirror
  into a lane of an arm of more lanes bends the line between them (lanes astray), one deeper
  than a metre or near a kerb steals the pavement's places back along the road, whose rows
  stand 12 m apart: end mirrors go into an arm of one lane alone, a metre deep, clear of the
  kerbs, which the end line's own kerb pairs hold; a corner's mirror stands nowhere nearer
  another carriageway or junction than its kerb, else it steals a lane's places across narrow
  land. The keep rule measures from the end line's foot to its rows, not a flat distance: a
  step's stations put the middle's row half a metre from the line amid two lanes' rows. A
  junction's stray of up to half its gap where it faces another junction or a square across no
  land (the line amid) is by design. A mirror across a corner's kerb comes with the corner's
  whole station at its foot (`kerbHeld`, stage W7c): a lone point of a strip between its pairs
  put a tooth into every edge beyond it, up to half the stations' spacing deep (the island's
  pavements' teeth); within half a metre of a reach's change, a corner's end or a footway the
  old lone mirror stays.

- **A crossing's kerbs are dropped** (W7c): the pavement's points within the crossing's way and
  the pair either side stand at the carriageway's height at their foot, the ramp past them at
  one in ten. It holds only with the mosaic reading a corner beside a step from the cells of
  its step meeting at it: read from the whole step, the lowered pavement's corners took the
  raised pavement's height from along and across the lane (12 cm stayed). An end line's rows of
  the middle stand at the arm's height across, else a crossing at it kept a step of a few cm.

- **Whatever closes a cell with nothing laid past it is closed by a bank row** (W7c): a road's
  end meeting nothing (a portal onto a level not laid, a joint with no road), a cap, a loose
  footway's end, a square's or a car park's closing row, a junction's closing verge. Without it
  the cell reached on to the ground's own points, wedges of 10–48 m. A road at the world's edge
  stays open.

- **Footways and green strips** (stage 6, 2026-11-24): a footway is laid by the board as a
  road is (rows, stations, pieces of 400 m), its sides told by the kerbs' reaches that meet it
  (green) or its own verge. A cell as narrow as a footway is bitten through by any point of
  another cell standing near it between its stations: so a footway's cross-section is laid
  whole wherever a kerb's far pair puts a point on it (`foot.across`, extra stations), footways
  stand 4 m apart and a road with a footway near its rows too (`space`), the far pair is laid
  only across a green strip narrower than 4 m, a junction's mirrors keep off footways
  (`overRoad`), and a ray from a kerb entering a footway by its end faces no land (it once put
  a lane's point across the footway's far edge, a lane cell reaching 30 m into the ground). A
  footway's end's own point of what it meets is what lies at the place (`endTarget`), never a
  road's strip past its ends; past its verges' rows too, and a road it meets stands its
  carriageway's rows there (`stationAt`): the road's own stations stand 12 m apart, and the
  targets alone bent its lanes' lines (lanes astray) and the end's verges took the lanes. A
  green strip's cell goes on along its land's kerbs from a reach ending at a kerb's end into
  the reach beginning at the next's, a stretch's left kerb running against its path
  (`greenJoined`), cut only where a footway's end comes onto a kerb and every 400 m: cut at
  every reach and where the footway it faced changed, it doubled the green cells and crowded
  the junctions' middles. A footway another ends on is cut there, as a road at its junction
  (`cutAt`): a long one by many branches ran along dozens of its verges' pieces. A road's land
  in a junction not its own gives way, as its own's does; a square is a mask. A group no
  point of the game's is left with is dropped in `compact` (its picture's points of none).
- **A middle of more than 32 neighbours is cut** (2026-11-25, the coordinator's decision under
  the user's limit of 32; the proof's `onecut.go`): in `settle`, after the pieces, straight
  along the axis of its widest opposite arms through the mean of its places, then through each
  place (`axes`; stage 12f, a junction of several places whose mean cut left it over), the
  next where the halves would not both come under 33 or stay whole, the cut held by a pair of
  rows (`holdCut`, `cutHalf` either side) and the diagram worked out again; the half is the
  middle's cell with `Piece` 1, which `CensusOf` counts (`Split`). One cut is the rule.
- **A strip's cell of more than 32 neighbours is cut into runs** (`crowd`, 2026-11-25, stage
  12f, the user's limit): its points of the game's by their stations along the road, the
  fewest runs that bring each under, cut amid two stations, nothing moved (each station a row
  across, so the cut is straight and a lane stays on its line); a cut cell's neighbours gain
  one, so it goes round again (`crowdRounds`). What crowded the island's lanes (80 neighbours)
  was no crowd: a median between two carriageways the network walks open (a portal at both
  ends) was two lands, the two sides' rows two separators chopped into dozens of cells of a
  few m². Open lands two kerbs face each other across are one land's cells (`joinLands`), its
  spine the network's longest stretch of them, alike in every block. What is left crowded is a
  mountain road's verge among the relief's fine points.
- **A roundabout's sector is all its cells** (2026-11-25, stage 12d): a place of a junction far
  from its ring takes its sector by angle, and the pieces rule makes such a piece standing
  apart a cell of its own of the same description; `closes` took the last group of a sector,
  that piece, and counted four of the island's rings open, the one that opened as the frame
  moved among them. The junction's middle, its islands and its plain fill stand on a grid from
  their own box's corner, not the world's; a ring's cut narrower than its rows' room gets one
  pair amid its carriageway; an island too small for its rows its innermost point (a turning
  loop's). Left open on Madeira: a ring half of it on a bridge (stage 7's levels).
- **The board is the same wherever its map lies** (2026-11-25, stage 12e): a float32 holds a
  place to 4 mm at the island's 48 km and to a hundredth of that near the corner, and the
  rules turned such crumbs into other cells (a ring open, separators in pieces as the frame
  moved). So a place `roads/site` or `mosaic/site` works out is kept on 1/256 m (`placed`,
  `Floor(x+0.5)`: `Round` takes a negative half the other way), the library's `Meet` and
  `Line.Points` run in the place's and the path's own frame (`armsAt`, `laidAt`), a station's
  way left read off the frame's own points (off the rounded ones it was 0.8 % out at 0.5 m),
  the points the mirrors' index of squares finds are met in the board's order (`near`: the
  squares fall elsewhere, and a mirror's or a donor's tie went the other way) and a square
  filled from its own corner. Held by `TestABoardIsTheSameWhereverItsMapLies` (nine cuts at
  four places, the same points within a centimetre). Still at the world's coordinates: the
  diagram the pieces rule measures (the library's corners in float32), the kerbs' rays
  (`cast` keeps the first of two hits alike far) and the ground's own points (`Fill`, by
  design).

- **Crossings, steps and car parks** (stage 6b, 2026-11-26, the island's board under the user's
  ceiling of 409 600 cells): a crossing is one cell across its stretch's whole carriageway (one a
  lane cost a cell a lane), at an arm's end line where the map draws it within its width and 8 m,
  the lanes shortened there, not cut (a stub between it and the middle costs every lane a cell);
  midway it cuts every lane in two, the costliest (three on two lanes). A link through a green
  strip is the footway's own cell, a refuge through the land between two carriageways the
  crossing's own: a cell of their own cost one more each. A flight's verges and a car park's
  closing row are their own cells. A crossing meeting nothing walkable past a kerb (the
  network's `Sides`) is none: on Funchal's 2 km 251 of 489, the board reaching nothing past nine
  in ten of those either. With them all and every flight the island was 1 043 cells over its
  ceiling (410 643): a crossing costing more than two cells is none (`Crossed.Dear`, the user's
  word made a rule) and a flight meeting nothing to walk on at either end too
  (`Footway.Laid`; the old town's stairs meet alleys the board lays none of, so most are loose).
  Traps: a car park cut into pieces by its aisles was a dozen cells,
  their necks flipping as the map moved: a service road within a car park is its ground, as a
  pedestrian street in a square; the corners' land a car park gives way to was asked of the
  junctions in the square of `segCell` a place lies in, and a corner's land past the junction's
  box was missed or not as the squares fell (`juncsWithin`, by a reach). The census tells a
  crossing's cost on the plane, its cell and one of every strip with a cell either side of it,
  a stretch whole counted as one: an upper bound, held to the board laid without crossings on
  the cuts (`TestTheIslandsCrossingsStepsAndCarParksAreLaid`).

- **The level carries the ground baked** (stage W1a, 2026-11-26): gramap runs `Bake` after the
  census; every window of the census's shape (core 2048 m, reach 512 m, widened by its cells'
  boxes) is laid on a plane of its own, a few at once (a dense window ~3 GB), and writes its
  tiles' `cells.bin` and `ground.bin`, the overview's the ground from afar (mapfile's README).
  Traps: **a plane draws by its history** — once shown at a finer tolerance it draws a coarser
  one otherwise than shown it fresh (corners' heights kept once worked out, a few cells; on
  Funchal's test 97 of 2 193 triangles at L4 after L3), so a window is laid fresh and shown at L4
  before L3, never reused; the same plane laid in another order still differs at L4 by up to
  10 cm in a few corners and turns the ways up off slivers (0.1 % of the triangles), the
  standard scale exactly, so the tests match within a unit and count the rest. A bake is the
  same files every run only while the library brings points into the view in one order: a
  plane showing a box of more squares than it holds walks the squares it holds sorted as the
  box's (`refresh`); walked in Go's map order the kerbs' faces went to either cell run to run
  (the flat testdata's road row), so bakes compare byte for byte. The plane snaps its sites:
  an anchor is the plane's lead, never the board point's place. A board's cell is told across
  windows by its group, found through any of its points laid, never by its lead in the window:
  a neighbour reaching past the window laid has another lead there. A step's face is the
  cell's the plane numbers first: its kind follows the order of laying, its facing not (below).
- **A mesh's corners are welded** (stage W7b, 2026-11-27): the library tells a corner in each
  cell apart (a unit or two off, its way up of that cell's two faces), so the bake welds a
  window's surface once (`welded`): places within two units one, the least; the way up at a
  place and height of every face of the ground meeting there by the ground it covers (by its
  area in 3D an upright sliver, a corner told at two heights a unit apart and welded, tipped its
  corners); a step's face (two corners at one place) its own, facing the side whose ground meets
  its edge lower. A triangle's kind and shade are its first vertex's, as the shader's flat
  values are, so a corner is one vertex whatever kinds meet; a corner on another's straight
  edge (two sites at one place cut the diagram so) is put in that edge (`mended`).
- **A road told plainly holds its lanes against its neighbours** (2026-11-27): its ribbon's
  stations stand 24 m apart, the lanes' two rows and the banks' at each, so a lane's edge amid
  two holds only against points farther than about 12 m; another road's banks a few metres off
  cut it into dashes at L4. `holdRibbons` lays stations closer between two where another
  ribbon's point stands nearer than the lane's own (junctions' plain points are not counted).
- **The level is lean** (stage W1c, the user's word, 2026-11-26): the view's own stations of a
  line stand only as far as the drawing needs them (`mosaic/site`'s `needs`: the height and the
  rows' places, out to the line's reach, against the line through the game's stations either
  side; every row of a station takes it, so mirrored rows go together; a line's end stations,
  bracketed by no game's station, stay at `Detail`; `holdEdges`, once the board is laid, keeps
  at `Detail` a station a place of whose rows would fall to another cell's point standing at
  every tolerance: a road's end against a junction's middle filled every 3.5 m, a crossing —
  without it a lane's stub by a roundabout vanished, 2–3 m. The ground's own points it cannot
  see, so a bank's place may fall to the ground beside it, nearly its colour), a sector keeps
  its standard mesh only where its triangles draw some of the board (`lean`), and the ground
  from afar stands on the relief's points no nearer than `Baking.Far` (twice the sparsest
  rung's spacing unless set: about a pixel's triangle with the island framed whole at 1280 px),
  its nearer rung thinned at L5's tolerance, no roads unless `Baking.Afar` asks (a ribbon is far
  narrower than a pixel there, and sparse ribbon stations need masks as wide as their spacing).
  Trap met: a plane's buckets as small as the board's (10 m) under points 128–256 m apart cut
  some of the sea's cells short (a cell is looked for 64 buckets round its point at the most):
  two neighbours told their shared edge apart and the frame showed through; the far plane's
  buckets are as wide as its points stand apart. The game's cells are untouched; their heights
  are read from the drawing at the standard scale, which in a sector without the board is
  finer than the mesh drawn there.
- **The ground's own takes covers** (stage W7a, 2026-11-27, the user's P4: one kind a cell, the
  one over most of its area, as a lattice's cell has one): the map maker tells a cell its cover
  (`Baking.Cover`, gramap's land cover and ground rules), `Bake` asking where it sets
  `GroundCell`; a triangle of the ground's own takes the cover of the game's cell its own point
  lies in (a fan's first corner; a step's face its fan's), so a cover's colour runs along the
  view's edges beside the game's. Traps: `lean` asks for the board's kinds (`drawsBoard`): asked
  for anything but `Ground`, every sector of the land the strategic mesh alone draws takes its
  fine mesh back and the island's level passes its bound. The cell's cover needs the standard
  scale's heights, so a window packs both levels' meshes once its cells are found, the L4
  surface kept aside (showing L2 first would change L4: a plane draws by its history); a
  triangle in the band whose cell another window anchors is told it as that window tells it, at
  the standard scale, after the surface is taken. The ground from afar finds the cover cell under
  its points among the cells the windows found.
- **A stream's and a channel's water are rows of the picture's points** (stage W9e,
  2026-11-28, the user's word: summer water, the bed cut 3 m at the most): the beds are worked
  out once for the whole level (`newBeds`), a line going on from the one ending where it
  begins, the longest first and a line giving way in another's corridor, so a window sees the
  same bed as its neighbour; a window lays them after its parts stand and before its first
  show, Drawn and standing at every tolerance, so the strategic mesh, which serves L2 to L4
  wherever no board lies, carries them; a bank's kind is the game's cell's under it
  (`bedKind`, one small function), a road's own strip ending the run, one nearer than a wall
  holding the bed. A station is five rows (the water, its edges' mirrors, the walls' mirrors;
  a channel three), all at the water's height but the walls' at the ground's, the bank rising
  across a cleared corridor (12 m and more) to the ground's own points; stations stand no
  farther apart than that corridor lets (`apartMost`): farther, a point past it takes the
  water's line between two and the water breaks into dashes (Funchal's first bake, the road's
  bank points). A game's point in the corridor cannot be moved: a station stands across from
  it where it would reach the edge, and near the water four picture's points 5 cm off hold it
  a thin post. A Step of their own for the water (walls as step faces) cost a fifth more
  triangles and was dropped. The dry floor is laid under an origin of no surface (`dryBed`),
  told as the map maker's stone once the surface is taken (`stoned`).

- **Roads off the ground are drawn, not walked** (2026-11-30, the user's order: bridges and
  tunnels in steps, seen first): `site.OffGround` tells a deck over what lies under it, a
  junction off the ground within its outline and a tunnel's mouths; `Off.Held` holds the map's
  heights under them (the ground 2 m under a deck, a ground road under one in a cutting along
  its own corridor with ramps, the ground raised behind a portal alone), the points chosen by
  the heights unheld, so no cell moves; the decks, the hubs and the headwalls are triangles
  appended to a sector's meshes after the ground's (`offGround`), out of its mending. The
  surface `Mouth` stands after `Channel`, so the covers' surfaces moved by one with
  `site.Rules` 15: a level and the code that draws it enter a clone together. A bank's foot is
  laid on the held ground (`slopeFoot`), else a bank under a deck came up through it. Walking
  them waits for the user's choice: cells of a level's own joined at the portals, or storeys
  on the cells beneath.
- **From afar the roads and the open water are a map's lines** (2026-11-30): `KeepLines`
  (`Bake`'s last step; `gramap -lines` writes them alone into a level baked before, in
  minutes) keeps pieces by rank in the overview's tiles, the topography draws them over the
  ground from afar no thinner than their rank's floor (`painter.Lines`). A road in a tunnel is
  a broken grey line over the ground above it (the user's word, 2026-11-30: from afar as the
  square game marks a tunnel's course, near nothing), its dashes counted from the line's
  start (`LinePiece.Along`). They cost the whole island's view a third of its frames
  (197 to 131), the price of roads that stay.
  A road built in play is told to them (2026-12-14): `Regrounding.Lines` tells the roads'
  pieces of the overview's tiles an area overlaps from the network as it stands, at the
  heights the level's ground from afar keeps, and keeps the tile's own water; the ground from
  afar is never baked anew (a road across a 15 % slope lies on it as a ribbon, neither hung
  nor sunk). The roads' plugin tells them in the edits' bake, never a projection's, and after
  a load every tile it ever told (`mapped.lined`), so a road the save has not is taken back.
  Traps: the lines are thinned by rank (`painter.Lines.Ranks`), so a residential road built is
  gone at about 0.3 px a unit as the level's own are, no fault of the telling; a level's
  cache folder is named by its files, not by the bake's rules, so a change to a rule of the
  bake is seen only after the level is baked anew.
- **A painted line is never narrower than a pixel** (2026-12-14): 15 cm is under a pixel at
  L3, where a line was drawn only on the pixels whose middles it crossed: whole along a
  straight deck, in patches wherever the road bent. A line's triangles are tagged
  (`laidLine`), the weld leaves their corners' ways up as told (the way out across the line,
  level: `mapfile.GroundVertex.Line`), and the ground's vertex shader draws such a corner
  `meshLineOut` of a pixel out. A crossing's stripes are not marked: their gaps would close.
  Nothing cuts a line's triangles today; if something comes to, the level length of a cut
  corner's way up must be its share across the line, which the shader multiplies by.
- **What a shore is drawn as** (2026-11-30): a face down a step a man high is the cliff's
  cover (`Baking.Cliff`), near and from afar; a piece of land apart from the land, no longer
  than `isletSpan` (under a window's margin, so every window sees it whole) and with nothing of
  a board's on it, is the islet's (`islets`: the land's triangles joined by their welded
  places); from afar a triangle whose cell's point lies out at sea takes the land it reaches
  (`coveredAfar.shore`), else a town's front was the islet's rock in blocks 300 m wide. The
  ground from afar bakes in two seconds once the level's cells are at hand (`baking.afar` over
  the cells read back from a level): a change to it alone needs no write of the island, though
  gramap has no mode for it yet.

- **Roads laid as bands** (2026-12-03, the user's word: the ground a mosaic, the roads a
  model of their own as in Cities: Skylines, built and razed in the game later; a level's
  `mosaic: {roads: bands}`): the board's points are the ground's alone, `site.OnGround` tells
  the beds and the junctions' grounds, and `window` lays them into the surface (`onGround`,
  before `offGround`). The old way is untouched: `examples/look/ground` bakes to a byte as
  before. A unit stands on a road with no code of its own: the game reads its height from the
  mesh. Traps met:
  - Stitching a bank to the ground's cut edge (one polyline, through the weld and `mended`)
    was tried and dropped: 250-700 cracks on 8 km. Cut lines nearly parallel meet 4-10 cm off
    in float32, two cuts leave a corner twice a height step apart, a run of corners lies 2-3 cm
    off the edge it should be put in. A bank and the ground lie over one another instead: a
    falling bank runs on 0.3 m under the ground, a rising one a 5 cm lip over it, the ground
    is cut 12 cm short of the foot, and a foot is told amid two sections wherever the ground
    bends (a rising bank ending short of where it truly meets the ground left a slit of sky).
    Holes are counted so: an edge of one triangle with a side nothing covers.
  - The ground is cut by convex pieces, a bed's cuts across it first (`span`): cut along
    first, what is left beside one stretch reaches along the next and is cut again by a line
    nearly its own. No sliver is dropped (`without`): one dropped is a hole and a gap in the
    run of corners a neighbour's edge is mended by, pinholes along a whole edge. Where roads
    lie on the ground `mended` takes every corner standing on an edge, in height too.
  - A road and its bank shade apart from the ground (`laidOn`, the groups of `groundUps`): a
    bank's lean smeared a dark wedge over a triangle of the ground a hundred metres long.
  - A corner's bands go by kind and rise or sink along it (`Section.Lifts`): matched by their
    order an avenue's green met a street's pavement in a notch, and a verge kept kerb-high
    round to a road with none left a wedge. A verge with no pavement on its side is the road's
    shoulder, level with its lanes.
  - A bank's foot is never held out to the bank's least run: at a deck's head the ground lies
    level and then falls, and a foot clamped out drew a 30 cm lip across the carriageway. A
    deck told plainly (L4) has no abutment: the ground taken under its whole width lay open
    beside the carriageway alone.
  - A corner mended into an edge takes the edge's way up there (`leant`): a sliver of the
    ground beside a bank's foot stands on edge by a rounding, and its corner put into the
    triangles round it smeared a dark wedge 30 m long over the grass.
  - A bed's profile is its own (`sloped`, `lowered`), never the network's lowering taken off
    the ground: that falls 12 % off the ground, 20 % on a street climbing 8 %. Heights evened
    by their order, not by how far apart their stations stand, left a bump of 0.45 m in a
    metre beside a station put in at a cut's end (`evened`, `marked`).
  - A road under a deck: its banks rise to the ground held under the deck's slab (`heldUnder`,
    `Deck.Over`), and the deck's abutments read the ground as the roads leave it, run wherever
    the ground lies near under the deck (a cap of 40 m from an end left the ground standing
    through a long deck's surface) and leave their own banks out where a road's stand.
  - A bed ends on the line of the deck or the tube it goes on to (`deckLineOf`): a bend at a
    bridge's head left a wedge of sky across half the carriageway.
  - The library steps a kerb across at the place where a wide arm runs on into a narrow one
    (its `stepped`); the bands run the kerb before the step straight on to the other
    (`eased`), within the junction's own ground: a longer taper needs the arms set back, the
    library's part. A corner's edges past its kerb are cut where they cross themselves
    (`unfold`): gathered at one place they drew a roundabout's pavement out into a spike.
  - The roads' cells (`roadcells.go`, in `keepCells` after `pair`): numbered after the
    ground's, over them (`grids.Mosaic.cellAt` tells a road's first), strips with a `Way`,
    a junction's ground cut into pieces by the triangles nearest each arm (more round a
    roundabout's island). A neighbour's `Kerb` is the step at the shared edge alone, read off
    the two outlines there, a road's to the ground's own by the map's ground (`unheld`) at the
    stretch's middle: the difference of two cells' mean heights stopped a walker at a 2.4 m
    "kerb" on a 12 % climb. A road's free side meets the ground in 4 m pieces where no bank
    over 1.2 m stands between them (`meets`), the first run of them a link 1.5 m within its
    ends (`inset`), and over an overlaid level the finder steps the ground over no kerb higher
    (`banked`, `kerbMost`): a walker climbed a cutting's bank under a bridge. A loose end links
    the ground past it whatever stands between: a storey's crossing needs the two neighbours
    (a tube's mouth, 6 m). Banks made the road's cells' own (the strips carried out to their
    feet) were tried and dropped: a road's cell is what is paved, and the walker's trouble was
    the walk's `rejoin`. Off a road onto the ground the walk keeps to the road's line abreast
    of the stretch first, else it grazed the edge where the bank stands; into a cell whose line
    begins at the edge, a road at a bridge's head, it ends past the edge (`inward`), else the
    walker circled the edge's place. A test or a probe sending a unit onto a storey before the
    first tick gets the ground's level: the board's storeys are built on the first tick. Open:
    a long route through the hierarchy prices a big field middle to middle (its builds keep the
    old prices), so from far off it may take a road round (the streets demo: through the
    cutting and back over the hill to the bridge's head, 90 m more) where a near start crosses
    the field. One of the ground's
    cells has room for 30 neighbours and lies along hundreds of metres of road: the roads'
    cells run up to 48 m and where room is short those linked are spread evenly along the
    road (first come, a walker went 55 m along a pavement to leave it). A deck's head lands
    in the road's end cell because that cell is a neighbour of the ground's past its end.
    A route over an overlaid level is priced as its cells are crossed (the user's rule,
    2026-12-03: the entry point, then straight to each other wall, "i tyle"): each cell's entry
    point is carried in the search's reads (`read.entry`, `entryOf`: where the walk across the
    cell before leaves it, `Mapped.Leaves`), the first from the unit's place, the last to its
    goal's (`Finder.Placed`, set by `spacing`'s `find` and the routes' drawing, key of the
    answers to 2 m). Segment to segment (each wall's nearest points) was tried: the walls of
    90 m cells let a route slide along them for nothing and it wandered over the fields. A
    cell with storeys is priced middle to middle as its storey steps are (`storeyed`), a
    crossed cell to its middle before such a step: priced by crossings the ground under a
    bridge undercut the deck and the walker crawled along its rail aiming under it. The
    hierarchies' builds (`Forward(s, s)`, no places) keep the old prices. On the old board
    (strips cut into the ground) the rule is off: its walks along lines strayed under it.
  - A tunnel's mouth is open in every bake (the user, 2026-12-03, in anger: never a black
    portal, the tube's inside at once, as the square shows it): `mouth` lays the headwall
    alone, as high as the ground behind it. The surface of kind `Mouth` a game had to paint
    clear is gone; a demo without that line showed a black face.
  - A tunnel of a bands level is cut where it is covered (`open.go`, `opened` before the
    network is built: ground 6 m over its floor, or a road passing over it): the map's tunnel
    began 33 m before the hill covered it and stood as a box over the slope with grass in
    its mouth. Its open ends are roads of the ground reading the tube's floor for the ground
    within 20 m of their line (`openGround`, given to `offOf` and `OnGround` alone, the
    terrain's own heights untouched); a cutting's banks end on a face at the portal
    (`Bed.Faced`, `wing`). An end lowered to a tube's sunk mouth is not kept at the ground's
    height (`bedOf`: free where its ceiling is told).
  - A road going on from a tunnel's own end is no road passing over it (`opened`: a crossing
    at the shared end): counted, the portal fell back to the map's mouth. A portal stands
    where the ground covers the tube by 8 m, two more than its headwall: the ground told from
    afar lies lower and bared the roof. A bank reaches 16 m before a wall stands: at 12 m a
    cutting 8 m deep sat on the limit and left slits of sky by a portal.
  - A bank told from afar is shaded nearly as level ground (`laidFar`): its lean in triangles
    as coarse as the ground's showed as dark shards along a road. A corner's bands are led to
    the next arm's where the kerb turns (`leadOf`), the places it begins and ends at the
    junction's outline's too, snapped to the file's places as the bed's are.
  - **A tube's floor is its road's** (2026-12-04, the user's word: a tunnel matches its road,
    lanes, pavements, verges, the same surface): a bands level lays a tube's bands as a
    deck's (`offMesh.floor`: no faces down its edges, which the tube's walls would fight;
    a carriageway across told plainly), tagged `laidUnder`, so their vertices say `Under`;
    the storeys' manifest says `floors` and the tube draws no floor of its own
    (`TubeFloored`). Its mouth opens and its room is cleared as wide as the tube
    (`walkedHalf`): on `d.Half`, the carriageway's, the headwall covered the pavements in
    either way of laying roads. The topography lights an `Under` vertex by the game's roof
    (`topography.Config.Under`; the demo hands `underground.Roof`, the light a walker in the
    tube takes): the roof's lamp averaged, no pools under each lamp as the tube's walls
    have, falling from over it as far as a surface faces up: lit evenly a kerb's face was
    the pavement's own colour and the pavement read as lying level with the carriageway
    (the user's word, 2026-12-04).
  - A bridge is on a level of its own only where it crosses a road (`levels`), and a road's
    point lying on the bridge's own line is no crossing (`meet` is strict): the demo's track
    bends 8 m off it.
  - `Entities.MinSize` is whole units: a walker of a level in metres is a metre across.
  - **What is walked lies as bands too** (2026-12-13): a footway and a flight of steps a bed
    each, a crossing on its stretch's bed, a square and a car park a `Plaza`. Their order is
    the trap: an end stands on the edge of what was laid before it (`rims`: the roads' beds,
    then the footways, those meeting a footway after it, then the plazas), and in the bake a
    bank gives way under any other owner's surface and a verge under a footway's or a
    plaza's (`yield`, rank 1 over the roads' 0), cut at its own plane's heights. A footway's
    verges near a met end fall to its way's edges, the way alone lying onto what it meets.
  - **A floor under them all** (`floored`, 2026-12-13): two surfaces cut one against the
    other stand millimetres apart along the cut with the terrain under both cut away, so the
    sky showed in pinholes. Tried and dropped, each closing one joint and opening another:
    cut corners snapped to the cutter's height (slivers along the edges shared with uncut
    neighbours), risers along the cut (a riser's sides make the cut edge not lone, so the
    mend leaves its T unmended), the mend ignoring walls (broke edges along steep banks), and
    the terrain itself kept sunk under the roads (twice the tiles, rows of pixels where its
    cut pieces met a bank). The floor is of no surface's corners, two triangles a stretch of
    a bed, 5 % of a level's tiles. A sky pixel left is a bank's foot or a flight's riser, the
    count by eleven views of the demo 31 before and 16 after.

- **A bridge's piers and railing are the game's models baked in** (`Baking.Pier`, `Rail`,
  `structures.go`, 2026-12-16): the bare triangles of a mesh (`Mesh.Corners`, `Ways`) laid as
  `Pavement`, a pier's box mapped onto the deck's width and from the ground to the slab, a
  stretch of railing repeated along each edge following `Deck.Along` and `Height`, the far
  side the same stretch turned about. The standard scale's two levels share one mesh, so a
  railing stands to L3 and goes with the piers at L4. A game counts its models' bytes into
  its level's name, with `BandsRules`.

## roads, with site

- Made after the board and the topography (it grades through the topography's `Write`), before
  the cameras; `RunPlan` after theirs. A road is a `cell.Way` laid cell by cell, no entity: a
  bridge is a structure, the road (one day a railway) lies on its deck.
- `Res.Orders` (roads confirmed, waiting for their step) and `Res.Receipts` (built, not read by
  the game yet) are saved with the settings; the hands are not: a load forgets a road in hand.
  The renderer draws the orders as waiting.
- **A network's roads lie in the world by their outlines** (the world's entry on outlines):
  a band round each road, laid anew as the edits change (`network.outline`); a plan asks what
  its road would lie over (`Estimate.Over`, the word `roads.Over`), no generic "overlapped"
  moment yet. Roads laid cell by cell report no outline (the forest's `onWay` still serves
  them).
- **Three ways a road lies, one plugin** (2026-12-08, the user's word: the old roads stay an
  option): cell by cell through the cells' middles (a lattice, no `Config.Table`); a network of
  lines over a mosaic's bands (`mapped`); a network of lines over a lattice (`lattice`, with
  `Config.Table`). The two networks share `network` (features, roads, snapping, `fits`,
  `estimate`) and differ by their `bed` alone (`edited`, `want`, `step`, `restored`): the
  mosaic's bakes ground and retells cells, the lattice's sets `cell.Way` on the cells each
  road's line runs through (sampled a quarter cell apart, linked along the line) and draws the
  bands itself (`bands.go`, its own WGSL, `mosaic/site.OnGround` at height zero). A lattice's
  road way is `Fade` 1: walked and priced (the passage hash ignores Fade) and drawn by neither
  the board's tiles nor the painter, with no new field, which would refuse every earlier save
  (goke's layouts). A unit still walks cell middles under the road, not its curve. No bridges
  or tunnels there; over a relief the bands are not drawn to the ground yet.
- **Over a level whose roads lie as bands** (2026-12-04): `Res.Edits` (`site.Edit`: a road
  laid along a line, or one razed between two meetings by its vertices) over the level's own
  features (`mosaic.Map.Features`); `site.Edited` replays them, taking back a point it gave a
  level's road once nothing shares it, so a road built and razed leaves the level's features to
  the point and the bake its tiles to the word (the patch dropped, `Patch(nil)`). A junction put
  into a road re-stations its whole stretch (the bank's feet move centimetres), so the area
  baked anew is every road between meetings the edit meets, before and after, grown by 64 m.
  One bake at a time on a goroutine of its own, edits meanwhile gathered into the next; only the
  squares (a sector's side) within 64 m of the pieces of the line and of the roads it meets are
  baked (`mosaic.Regrounding`: the window's relief, surfaces and kinds laid at its first bake and
  kept while the roads off the ground hold the same heights, `heldBy`; the window's surfaces cut
  to 128 m round the squares, the two levels, the squares and the corridors' cutting each on
  goroutines of their own, in turn). The demo: `Retold` ~80 ms, a first bake ~1.2 s (the
  window laid), a road of 70 m meeting a street ~0.4 s; a load bakes what its edits reach
  (`touched` over the level's own roads and the loaded ones) and every tile told before it,
  whole, so a road the game had and the save has not is taken back. A road in
  hand laid out and planned (or one picked to raze, asked) is baked the same way before its
  Build, never drawn (2026-12-06, the user: the band alone till it is built): `mapped.want` from
  `planAhead`, the last order waiting first (a Build between two steps keeps it), else the hand
  changed last while it is not aimed, its aim keeping what is wanted, so no line the cursor only
  passes through is baked; once no bake of the edits waits, one at a time. A Build of exactly
  it draws the tiles baked (`adopts` over `ready`: the same edits, nothing of theirs waiting or
  baking) or the bake running of it as it ends (`adopting`), else a bake as before, after the
  bake running ends (a bake is never cut short: `Regrounding` is one goroutine's at a time).
  Over a level baked in windows (8 km: 2 km a window with its reach) the first road to reach a
  window waits for it to be stood, 2.4–2.7 s each and up to four by a corner, the standing
  already on every core; kept after. The roads of a window are laid as far as the triangles
  its squares keep reach (`reachOf`), else the ground of one window lay over the carriageway
  of the next along their border. A building's cell is laid with the roads' (`groundCells`
  counts a walled cell among them): a junction's cells are numbered before the buildings'.
  What is walked is an `Edit` too (2026-12-13; `Edit.Walked`, `Outlined`): the hand's class
  by its highway (`classOf`: a line, an outline closed by OK, a crossing one point asked at
  once), a razed one picked by `lyingAt` (a crossing before the road under it). A build's
  bake outlasts a short probe: some 6000 frames before a shot shows it.
  The tool (2026-12-06, the user): its ends first, then points it bends through, a centripetal
  Catmull–Rom through them (an interpolating curve: with no preview a corner's control point
  could not be aimed), asked about at OK (`Done`), never at the second click. A hand was kept by
  its aims alone (`forget`, 30 ticks), and `CursorOver` stops over any window, so its own OK
  window lost it: `control.ToolHeld` (a binding `Held`) keeps it while the tool is, and an aim
  not renewed for 3 ticks lapses (`aimLapse`), so the road OK accepts is the one shown.
  The board's cells follow the edits (2026-12-04, the user: a walker sent after a build ignored
  the road): every bake job lays the level's cells over the roads of each edit not yet told
  (`Regrounding.Cells`: the ground's own as the level numbers them, their links to roads' cells
  stripped and laid again by `roadCells`; over the level's own roads its cells to the word, the
  widths in whole centimetres, `mapfile.Cell.Kept`), never a projection's (2026-12-06, the user:
  the routes' refresh once built: a Build leaves `celled` behind and the next job lays them,
  ~0.2 s), and `board.Write.Retell` lays them in turn (`celled`), so a load
  replays the game's numbering. The
  `Mosaic` grid is a `tiling` behind an atomic pointer (the frame and the lines' worker read it
  on other goroutines), keeps numbers free past a bands level's cells (1024 and a quarter of its
  roads' cells; `KindOf` false where none lies), and `Retell` matches a road's cell by anchor and
  outline to keep its number, takes free ones for the rest, never one freed by the same retell;
  the board sets the kinds by `Laid.Board` and touches every cell (the hierarchy built anew).
  The traffic heads every ordered unit anew in one pass, not paced (`headAnew`: the leg let go,
  a target whose cell lies no more found at its `Spot` or `At`, the route asked again); without
  letting the leg go a walker crossed a 90 m field cell on its old step first. A cell laid anew
  plays no role its kind plays: roles are cast as the cells are made (`Cells.Cast` panics after).
  The demo: 784 cells laid anew ~60 ms beside `Retold`'s ~80 ms.
  `Config.Baking` must be the level's own bake's, or no tile matches. Snapping and the raze
  tool's hit are over `mapfile` roads (between meetings); the estimate's earth is
  `mosaic/site.Profile` over the level's relief (`Map.Ground`), never the drawn mesh.
- **Bridges and tunnels in play over a level of bands** (2026-12-13): one hand, three tools,
  all the roads' (`Tool`, `BridgeTool`, `TunnelTool`; the level in `Held.Level`); over a
  mapped board `bridges` and `underground` bind nothing. One built in play runs from the
  ground to the ground alone: a junction off the ground, a bridge over a bridge and a tunnel
  under a tunnel are refused, a level's file may have them. Its storeys come from
  `Regrounding.Storeys` with the cells, go to the board in `Write.Retell`, and the wholes
  follow the grid's `Retold` count (`board.Relaid`). After a load the cells and storeys of the
  edits are laid in `Restore`, at once, where an edit is off the ground (who stood on a deck
  would fall while the bake ran); the ground's tiles still come from the bake. Traps: a deck's
  end with no road beyond is a head only by `footed` (within a metre of the ground), a
  `NodeLanding` is walked by nobody; a way whose stretch from its head lies in the head's own
  cell lands there and is told (`toldLandWithin`), so a bridge with both ends on one cell is
  refused; the placed search (`Finder.Placed`) prices a step onto a storey and off it from the
  head (`grid.Mapped.StoreyHead`), never from the head's cell's middle, which in a big cell is
  tens of metres off and sent a walker round the valley.
- `site.Rules` are what the game allows, zero allowing nothing (the user, 2026-11-02), but for
  `Longest`, a cap, 0 no limit. The price is the game's (`Config.Tariff`), the decision its
  rules': `Estimated` and `Built` are `host.StepRules` on the plugin's own entity, run in the
  hand pass at once (the pause too), a hand at a time, the `Refuse` commands drained right after
  each hand's run being that hand's; a rule of a role the plugin `Plays` reads the game's states
  as effects (`cond.On(world)`, an effect on the plugin's entity). Ceremony's doctrine: a price
  is never a rule's.
- `site.Route` is plain A* on hpastar (no HPA*: the ground changes between routes, leaps have no
  backward, the tool wants the cheapest; gramap, whose Madeira is 640×320, keeps each leg's
  search in a corridor round it instead); a `Planner` re-reads the ground on
  every route and allocates nothing once warm, one per (Rules, Graded, Levelling). A step is
  priced by the slope left after the permitted levelling (Cut + Fill), never by the earth; a
  graded cell that cannot be levelled is searched once per way the road came in and left only
  straight (A* would otherwise settle it from the side and never try the climb); a diagonal step
  or a bend lies level, so both cells must level to one height; no corner of water or of a road
  standing is cut; a deck is entered only along its links, a head from its ground side; a ford
  is judged by `Ford` alone, whatever `Wet` says; `Price` is clamped to 1 at least (the
  heuristic), `Metre` 0 counts a step of the grid's Distance as 1.
- `site.Plan` ports gramap's `grade()` to both grids: corners matched across cells by position
  (1e-3·span), union-find classes (a level cell all its corners, a ramp its entry and exit
  edges), ramps relaxed to `min(Slope, RoadSlope)`, `Fixed` corners frozen, a hex ramp's side
  corners on its plane; the ripple is modelled on `relief.settle` with the road's corners pinned;
  `Estimate.Corners` are what grading the `Ways` cells in order leaves, so the plugin reads every
  cell's targets (`Estimate.Levelled`) before it grades and grades the `Ways` cells in order; a
  standing road's cell whose links the plan extends gets its `SetWay` before its `Grade`
  (`KeepRoads` keeps a road under its old links). No way is laid on a deck or a ford: the road
  leads onto them. Two consecutive cells that are no neighbours (gramap's legs, a bridge's heads)
  get no link and no refusal.
- The plugin's `boardGround`: `Wet` is water without land, `Ford` water and land with no deck,
  `Fixed` what stands on the cell (a village, a bridge piece), water and a Graded road's cell,
  `Held` a unit holding the cell; `Price` 1 everywhere (no hook yet).
- Traps: a diagonal run or a bend on a slope needs a level platform, so on a hillside the planner
  prefers straight ramps and the demo's map keeps its natural trips straight; `Earth` is small
  change (a corner moved a metre on a 32-unit cell is ~256 m³); the hand is forgotten after 30
  ticks without a command unless it asks, as a bridge's.
- **A road in metres** (`site.NewNetwork`, 2026-11-24, the mosaic board's stage 3): the
  proof's road rules written anew, for the mosaic to lay its cells by knowing no road. A bridge
  crossing no road lies with the ground, joined into its road (the proof's span: Funchal's
  rings hold bridges over its ribeiras, and a ring's piece on a level broke the roundabout);
  levels from tags and crossings alone, the levels themselves are `bridges`' and
  `underground`'s. Junctions are a level's own. Traps of composing several places from the
  library's one-place `Meet`: it clamps an arm's end to its path, so every end is given its
  road run on straight (`onward`), never a short road as it is; a place's corner may reach
  past a neighbouring place along their inner road onto the arm beyond, so arms are led out
  past it (`reachOn`); a junction still crossing itself takes in the stretches between two of
  its places (`swallow`), and a stretch the shaped junctions leave no room joins them into
  one. Judge a change on the proof's 2 km of Funchal (gramap's level of its data), never on
  the test's small one alone: the several places' junctions are where it breaks.
- **The land between the kerbs** (stage 5): a kerb runs with its land on its right, a stretch's
  left side against its path; lands are the walk from kerb to kerb (round a corner, on at a
  joint, round a dead end), open ones too, so every kerb has a land. What lies across is one
  ray a kerb's place every 0.5 m against an index of the kerbs' and squares' segments, its
  ends counted (rays through a shared vertex slipped past), a ray leaving a carriageway telling
  an overlap. Reaches (parallel) and tips (at an angle) are one run, narrow where nearer than
  both sides' pavement and verge and half the least land each; the angle decides only the
  pavement. A pedestrian street or a square needs a `pedestrian` section in the table, else
  aside, so an old level reads as before; a junction no road leaves whose loops close round
  nothing (three pedestrian stubs) is the hull of its inner roads.
- **The exceptions of real maps** (stage 5, 2026-11-24) are met in gram's own structure, where
  a road of another level is no arm of a ground junction, so the proof's junction gluing a
  bridge's foot to the road under it cannot happen. What did: a junction gathering a portal by
  a short inner road rounded on past it, Meet's cap of a one-armed place and the far place's
  corners along the inner road, over the road the bridge passes over; it now ends on the line
  across the road at the portal. Corners are drawn in along the line run on past its end
  (`onward`): on the bare path the foot clamps to its end and keeps them. The proof's C (the
  stretch kept apart) is not built: the stretch it keeps ends open at the portal till the
  levels are laid, and the cases got worse. Judge with `Census.Strays` and `testdata/cases`.
- **Footways** (stage 6, 2026-11-24): the map's pavement lines, where the table has a section
  for `footway`. A road's side is told every 5 m by the footway nearest beside it (within 12 m
  of the kerb, running along within 45°): lying on the kerb (nearer than `LandLeast`) the
  road's pavement stands for it, beside farther off the road has none and the land between is
  green, none beside as the tags say; the road is cut into stretches where that changes, never
  within 25 m of a line's end. A footway is no road: never a junction's arm, never gathered;
  it is cut where it lies on what the ground keeps and its end stands there, the first reach
  pass (roads alone) telling where a kerb's pavement is kept, the second laid with the footways
  across. Traps: an end where the road's pavement begins to stand for it met that pavement only
  along the overlap, so it is drawn over onto the pavement's line (`ontoPavement`, ends running
  along the road alone: a footway square to the road drawn so put a pavement's point in the
  lane); a piece between two pieces a kerb pavement stands for is the corner's only between two
  roads turning one (in narrow land the board keeps no pavement and the line was lost). The
  pieces a kerb's pavement or another footway stands for are `Walked.Stood`; the census looks
  3 m off them for something walkable, not 1.5 m (a kerbside line may lie up to `LandLeast`
  past the pavement). Tried and dropped (2026-11-25): a line on or over the carriageway's edge
  keeping the side's pavement however short it runs, past `evenSides` — it left a Warsaw
  junction unlaid and won 37 m there; most of "on a carriageway" lies deeper in.
- **Junctions of service roads** (2026-11-25): a driveway or an aisle meets roads at every
  angle and distance. A stretch the shaped junctions leave less than `bodyShaped` of is taken
  in: `reachOn` lengthens arms past the settled sets, and the board drops a stretch under a
  metre, the corners it owned laying no land and the middles flooding it. Two consecutive
  arms of a composed junction whose carriageways reach into each other meet `amid` (the
  catalogue's A2, the library's rule for one place): their spliced kerb crossed itself. A
  ring is cut at the nose of the land between two arms (`nose`), midway only where the nose
  lies past either place's angle: the mid-angle cut let an islet's or a separator's nose part
  a sector, and an oblique arm's end line lies past its own place's angle. A road coming back
  to its place (a turning loop) is its edge twice at the place: the joint's run along the
  edge must be unbroken along it, else no island; a's tail is read on the road's first half and
  b's head on its second (`foot` took the start's pass for the end's corner, the loop's kerb
  cutting across it).
- **The island's junctions** (2026-11-25, stage 12d): a road ending loose shorter than it is
  wide is dropped before the places (`crumbs`): taken into a junction, its dead end's cap stood
  past the far kerb of the road it leaves and the outline crossed itself. A junction still
  crossing itself after `swallow` is composed a third time, two arms meeting `amid` where either
  reaches into the other (a service road drawn along a secondary road from another place) and
  its outline its widest loop; only there, so every other junction stays as it was. A
  roundabout whose kerbs close round no island has the ground its carriageway's inner edge
  closes round (`within`, begun amid a stretch so the edges' crossing at a place lies within
  the path). Traps: one of the island's six, and Faial's ring, failed only at the island's
  coordinates (float32 at ~48 km; millimetres flip a joint), so a case is cut exactly (a point
  less its corner, north up as mapfile reads it) and laid at its corner and where it lies;
  centimetres hid both. A ring is cut only where the land between two arms is its own: a kerb
  whose nose lies more than `noseOff` past the ring's carriageway (between two places of the
  junction farther on, Machico's corridor and arm) cut a sector by angle that never reached
  the island.

- **Crossings, steps, car parks in the network** (stage 6b, 2026-11-26): a crossing's sides are
  told twice, the crossings across numbered anew once those meeting nothing past a kerb are gone
  (`Crossed.Idle`); a car park's service roads are its ground by `squared`, as a pedestrian
  street in a square. Trap: a footway's end led on (`leadOn`) read every footway piece's line
  for every probe; the island's flights of steps took its network from 7 to 23 minutes, so the
  pieces are found by place (`piecesNear`), met in their order as before.

## addresses

- Made from a level's map's features whole (`mapfile.Feature`, their tags): a level's cut tiles
  keep no tags, so a game hands the plugin the features it laid the level from.
- A street's name is a mark along its line (`render.Labels.TextAlong`), tested against the
  depth, so the ground hides it; a building does not, and a bridge's name lies on the ground
  under it (open, 2026-12-25).
- No name before a camera riding a unit (the user's word, 2026-12-25): there the scene places
  `Plugin.Address(cam)`, the street the unit stands in and the door it stands before.

## telemetry

- A reporter runs on the ticks' side, read after the ticks; the panel only wraps and draws the
  last reading.

## minimap

- The lens of a bounded world holds its centre `Reach` from an edge of an axis that does not
  wrap, at the world's middle on an axis narrower than the circle; a torus is not held
  (2026-11-04). The marks walk a query over `Base` and `Appearance` excluding `world.Unfolded`
  and `sector.L6` (2026-11-08, `f/still`: a space query round the minimap and a `Seek` an entity
  cost 2–5 ms a publish over 31 000 unmarked trees); a sprite→mark table filled lazily, an
  unmarked entity one sprite read and no `Base`; a marked box tested against the covered box, a
  world away round a wrapping axis.

- Its lens is no camera of the cameras' (no anchor, not saved) and nothing of `ctx.Draws`: aimed
  by the ticks, drawn as published.
- The marks are published at most 30 times a second and the minimap drawn anew as they are, the
  last picture in between.
- The compass is `Passing` and hides with the minimap: laid over the minimap's box, which reaches
  the screen's corner, it took every press, the wheel and the corner zone.
- A press on it is its own (`cameras.CenterAt`), and the player's picture under it is covered,
  so the cursor there neither scrolls nor turns.

## bullet

- The next step the nearest contact lands a shot just short of it, else its `Ending`; a shot
  that does not `Lands` lies one more step and is despawned.
- A thrown shot gets the `Climb` that brings it down on the ground `WithGround` gives; untargeted
  it goes `Power` of its `Range` (0: the whole).
- No default bindings: motion/bullet throws by Shift held (`control.KeyReleased`).
