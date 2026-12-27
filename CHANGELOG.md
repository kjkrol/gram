# Changelog

## v0.36.0 — 2026-12-27

**Added**
- **A landmark known from afar** (`buildings.Spec.Landmark`): a kind of a model told so stands
  as its model at the strategic scale too, in its coarser mesh where it has one, in place of
  the boxes a model is told by there.
- **A building assembled along its outline** (`buildings.Kit`, `Spec.Kit`, `Row.Ring`,
  `Row.Doors`): a kind of a kit stands on its line's outline, whatever corners that has, each
  wall as many bays of the kit's models as lie nearest its length (a storey's, the ground's, a
  door's), stretched to fill it, a wall another building stands against rendered blind, under
  a flat roof behind a parapet or a hipped one running in from the eaves as far as the outline
  lets it; whole near in its models, plainly and far off its walls painted with their windows.
  A level's map gives such a kind its buildings' own outlines and entrances
  (`mapfile.Footprint.Ring`, `Doors`): an area tagged building of no rectangle is a building
  now, where it was left out. The demo `board/buildings` stands three tenements so.
- **A town's trees** (`forest.Config.Clear`, `forest.Stand.Within`): a forest told `Clear` has
  a tree's trunk stand that far off what lies in the world by an outline, where a wood keeps
  half a crown off it; a stand's `Within` names the kinds of outlines its trees stand within
  on its cells, a road's for the trees of its pavements and verges.
  Breaking: `mapfile.Footprint.Outline` returns a slice, the outline's corners however many.
- **A level's addresses written over the world** (`plugins/addresses`): of a map's features,
  a road's line tagged `name` is a street and a building tagged `addr:housenumber` with an
  entrance a numbered house; the streets' names lie along them where they fit the stretch
  shown, the greater streets first, none before a camera riding a unit, and the houses'
  numbers stand over their doors from near, each a setting (`Streets`, `Numbers`;
  `ShowStreets`, `ShowNumbers` at the start).
- **A label lying along a way of the world** (`render.Labels.TextAlong`): text by a point,
  turned as the way shows there and read from the left.
- **A door held to what is walked** (`mosaic/site.On.Flaws`): a building's door with no road's
  way or pavement on the ground, no footway, no flight of steps, no square and no car park
  within 3 m before its sill is told, with how far off the nearest of them lies; a rule not yet
  held, logged by the bake.
- **A built-up block's ground paved** (`mosaic.Paving`, `Baking.Paving`): of a level told its
  covers, the open ground of a block, the ground its roads' kerbs close round, lies under the
  paving's cover all over where the block's buildings cover at least `Whole` of it, an old
  town's from wall to wall; where they cover at least `Fronts` of it, a skirt of 2 m round
  each building and the ground between a wall and the road's edge it faces within `Reach`; a
  sparser block keeps the covers the map maker tells, and the ground under a building is paved
  wherever it stands. The paved ground has edges of its own: the ground's triangles and the
  banks' are cut along them, none drawn paved by the cell its point lies in (`BandsRules` 46).
- **A junction on one plane, a plaza smooth within** (`mosaic/site.OnGround`): a junction's
  ground on the ground lies on the plane nearest its arms' ends, each arm's bed drawn onto it
  over 20 m, tilted across as the plane is, where it lay between its arms' heights, each the
  more the nearer, in folds; one a road leaves for another level and one an arm comes to over a
  plaza keep their arms' own heights. A square's and a car park's ground is cut into triangles
  no longer than 8 m within, each corner of them as far off the plaza's plane as its outline's
  corners near it are, where an ear from one side to the other lay as its three corners did
  (`BandsRules` 48).
- **A low wall at a road's edge** (`mosaic/site.OnGround`'s roads baked): where the ground
  lies more than 0.15 m over or under the edge of a road, a footway, a square or a car park, a
  wall of the pavement's stone stands at the edge, as high as the ground lies off it up to
  0.6 m, and a bank past the wall takes the rest, where a bank ran from the edge itself and its
  foot wandered with every fold of the ground. The ground under a building is laid with no
  bank: a face of stone under its edge, the building's own walls standing down to the ground.
  A sliver of the ground too thin to cut, left within a road's ground or in the seam of two
  pieces of it, is dropped, where it stood on edge across the road (`BandsRules` 49).
- **The address of the unit ridden** (`addresses.Plugin.Address`): a label for a scene to
  place, saying before a camera behind a unit or inside it the street the unit stands in and
  the number of the door it stands before, where no street's name is written along it.
- **A door's approach** (`mosaic/site.On.Stand`): a footway whose loose end lies within a
  metre of a building's door is laid anew as the building stands, its end on the sill level
  with the floor: a path where it climbs no steeper than a footway, level for 1.2 m before
  the door where it climbs more than 8 %; else a flight of steps down from that landing, half
  a metre a metre, as far as the path laid from the street, the whole of it a flight where no
  2 m of path are left. The floor of a building led to so comes towards the street its
  approach leaves for, by 3 m at the most, till such a flight reaches it; a footway that
  would still climb steeper than a flight is not laid. A bake refuses a level where a door's
  sill stands more than a riser off the end of the footway leading to it (`BandsRules` 50).
- **A town's estates on planes** (`mosaic/site.Estates`, `EstatesOf`, `Estates.Level`): of a
  level whose roads lie as bands, the buildings no farther apart than a street is wide are
  gathered, the two whose ground lies nearest one plane first, while a plane no steeper than
  5° lies within 0.3 m of the ground under them and between them: an estate, which ends where
  the ground turns. The ground lies on the estate's plane within 12 m of its buildings, its
  own again 28 m off, between two estates from the one's plane to the other's, for all that
  asks its height: the roads through it, its buildings' floors and the ground's own meshes
  stand on one plane, no cell moved (`BandsRules` 51).
- **A square's plateau** (`mosaic/site.Estates`): a level's squares and car parks are gathered
  into plateaus, those no farther apart than 6 m, the junctions by them and those the ground
  would climb between steeper than a road does, each on one plane no steeper than 3 %. The
  ground lies on that plane on a plateau and within 14 m of it and comes back to its own
  gently beyond, before a road or a building is laid on it: a road on a square stands place
  by place as the square's ground, its bend onto it dying away along it, a junction by a
  square lies on its plane, and a building by one has its floor at the square's height. A
  bake refuses a level with a road or a building's floor off the square it is by, and counts
  the roads that come to a square steeper than a road climbs (`BandsRules` 61).
- **Flat by a square**: within 8 m of a square or a car park a road's bed, a footway's and a
  junction's corner lie as the square's plane does, across too, with no kerb between
  carriageway, pavement and footway, the kerbs back over 4 m more. The ground round a square
  is paved as before a building (`mosaic.Paving`): a skirt, and as far as a wall or a road's
  edge facing it within the paving's reach.
- **One surface between the kerbs and the walls** (`BandsRules` 63): a footway within reach
  of a kerb or a square's edge lies on one surface spanned between the kerbs' tops and the
  squares' edges, with no kerb of its own there and drawn as the pavement; and the ground
  lies by a road's edge and a square's as high as the edge within 3 m of it, its own again
  8 m off (`mosaic/site.On.Ground`), its mesh keeping the points that tells, so no low wall
  stands between a pavement and the yard or the lawn beside it. An edge more than 2 m off the
  ground keeps its bank; a pedestrian street's verge is drawn as its stone's skirt. A
  `Regrounding` lays a window's ground anew as the roads near it change.
- **No step and no sliver of green on what is walked** (`BandsRules` 66): the ground lying
  within 0.6 m over or under a road's edge is drawn to the edge, as high as it, where a low
  wall stood from 0.15 m; a corner of the ground standing on an edge so drawn is put in it, so
  the ground is torn along none, and the ground meets a bank where it is cut short of the
  bank's foot. What lies between two hard edges nearer than 5 m (a carriageway's, a
  pavement's, a square's, a building's, the kerb of a junction's corner) is paved, the verges
  across it too; an outer verge and a footway lying on paved ground anywhere across them are
  drawn as it, a path to a door no patch of its own on the pavement before it. The floor under
  what stands on the ground is drawn as what lies over it, where it showed green in a seam; a
  surface's own triangle too thin to be cut is kept past a cut, where it left a slit; a
  mesh's corners weld within 5 cm whatever step a level keeps its heights by, and the face of
  a step so evened away goes with the ground, where it stood a fin over it.
- **Where roads' grounds meet wrongly** (`mosaic/site.On.Flaws`): a bake counts, as rules not
  yet held, a band turned over in a bend tighter than it is wide, a road's bed lying on
  itself, and two roads' grounds no junction joins meeting at two heights, each with its
  worst place.
- **Roads laid nearer than they are wide meet cleanly** (`BandsRules` 60): a bed stops halfway
  to another leg of its own line and fans round a bend tighter than its bands, none turned
  over; of two roads' grounds lying on one another the weaker is cut to the firmer's edge (a
  carriageway over a pavement and a footway, those over a square's ground, that over a verge;
  of two as firm the one laid first holds); what is cut meets the other at its height where
  the two stand little apart (a verge within 1.5 m, two ways within 0.5 m, two carriageways
  within a kerb's height; a square's ground keeps its plane), back at its own a metre off or
  four times the difference, a kerb's face going where the grounds either side of it meet
  so; a painted line goes with the ground it is painted on, cut and raised with it; a verge's
  outer edge is eased to the ground just past it, and a footway stands as high as the square,
  the carriageway or the way it lies on.
- **A stand beside kinds of cells** (`forest.Stand.Beside`, `Near`): its trees stand on its
  cells only where a cell of those kinds lies within `Near`, a street's trees on the lawn
  along its pavement.
- **A town's tree off the edge of its ground** (`forest.Config.Clear`): a tree of a stand
  within outlines stands `Clear` off the edge of the cells such stands grow on, none on a kerb
  or on the edge of its road.
- **A level's roads held to their rules** (`roads/site.Flaw`, `Network.Flaws`,
  `mosaic/site.On.Flaws`, `mosaic.Flawed`): the places where roads as they are drawn break a
  rule are told, each with where and by how much: a junction's outline crossing itself, running
  within an arm's carriageway or reaching onto a road that goes on to another level; a bridge or
  a tunnel leaving the ground at another height than the ground's; two roads end to end at two
  heights or not edge to edge; a road entering a junction at another height; a building on a
  carriageway, a junction's ground or a bridge's deck, a rule every map holds. `mosaic.Bake`
  refuses a level breaking a rule every map holds, a `Flawed`, and logs the flaws of the rules
  still open (`Flaw.Open`).
- **The ground round a level's buildings laid on terraces** (`mosaic.Baking.Terraces`,
  `site.On.Terrace`; levels of roads laid as bands): each building's plot, the ground nearer it
  than any other's as far as a reach from its walls (narrower where a step to the ground would
  stand higher than a wall's cap) and never over a road, lies on one plane no steeper than a cap,
  fitted to the ground and to the road it fronts; neighbours whose planes one plane fits share
  it. A platform is drawn as a top of its own with a wall down every step, to a lower platform,
  to a road and to the ground, and up the hill behind it; the heights on it are its plane's for
  the cells and everything else that asks them, no cell moved. A game saying nothing bakes as
  before; a level of roads laid as bands is baked anew (`BandsRules` 17).
- **Aprons, footways along streets and kerbs on the mosaic ground** (`mosaic.Terraces.Apron`,
  `site.On.Aprons`, `site.Apron`; levels of roads laid as bands): a narrow pocket of open ground
  the roads, the terraces and the buildings enclose (its area over half its outline no more than
  4 m) is laid as an apron at the heights of the roads along it, a kerb standing down to a
  carriageway, where terraces are laid; a footway whose edge runs within 3 m of a street's is a
  part of its cross-section, at the street's walking edge with its kerb and with no verge between
  them on either side, its own heights coming back over 5 m where it leaves the street. Painted
  lines and a crossing's stripes stand a step of the level's heights over their road, which
  rounded them into it, the stripes painted as lines; a terrace's step under 0.3 m is drawn as its
  top; a model house on a terrace stands at the terrace's height at its door; a stretch of the
  terraces' edges under 5 mm is drawn into one corner, so no terrace is left out. `BandsRules`
  18.
- **Seams of the mosaic ground's flat surfaces** (levels of roads laid as bands): a square's, a
  car park's, a terrace's and an apron's triangles are cut at the edges of the square of the
  ground that keeps them, each square its own part, none drawn twice over a tile's seam; a gap
  under half a metre between two roads no apron holds is laid as one; a footway along a
  junction's corner joins it as one along a street does; a sector whose terrace is drawn in the
  ground's own surface keeps its fine mesh. `BandsRules` 19.
- **A road's high bank stands as a wall** (`mosaic.Baking.BankWall`): a bank of a road laid as
  a band higher than BankWall is a wall of the Structure's surface at the road's edge, the
  ground meeting its foot or its top; zero, every bank as it is. A bank is laid as a strip from
  the road's edge to its feet, no fan of slivers from the two ends of a stretch of the edge
  (Funchal's hillside held corners shared by up to 98 of them), the ground under it taken as
  its triangles, so a square baked anew lies as the whole bake laid it. `BandsRules` 22.
- **A street's surfaces meet with no step taller than a kerb** (levels of roads laid as bands): an
  apron's corner between two roads stands at the higher where they are within a kerb of each
  other and halfway where they are not, each read past its own edge, and a corner off its roads
  rises or falls from the nearest corner on one by 1 in 6 at the most, a terrace or a ground it
  does not reach standing over it or under it by a wall; a footway turning away from a street
  keeps the street's height while its edge lies within 3 m of it; a footway along a street
  reaches the street's walking edge, no strip of ground left between them. `BandsRules` 20.
- **Terraces laid anew near a road built, not whole** (`site.Terraced`, `site.On.Terraced`,
  `site.On.TerraceFrom`, `site.ReadTerraced`, `mapfile.File.Beside`): a bake keeps the terraces
  it worked out beside the level (`terraces.gz`), and `Regrounding` reads them once and lays
  anew only the plots a changed road reaches and the platforms they and their neighbours lie
  on, every other plane kept, the aprons near them too, baking anew every square a terrace or
  an apron laid anew reaches; the state is the kept one changed by the roads as they stand, so a
  load lays what the game laid. A level baked without the file lays them whole as before.
  Funchal's terraces under a road built in 0.2-0.7 s, from 29 s. `BandsRules` 21.
- **A verge along paved ground paved** (levels of roads laid as bands, terraces laid): a road's
  outer verge with a terrace's top, an apron, a square or a car park past it is drawn in the
  aprons' surface, section by section; one along open ground stays green. `BandsRules` 23.
- **A zebra's stripes from kerb to kerb**: spread over the carriageway's whole width, 0.15 m in
  from either kerb, along a zebra whose carriageway widens too (9 of Funchal's 248 stopped up
  to 0.5 m short). `BandsRules` 24.
- **An apron's face as high as a wall in the walls' surface**: a face of an apron 0.3 m high
  or more is drawn in `Terraces.Face`, as a platform's is; a kerb stays in the apron's own.
  `BandsRules` 25.
- **A verge between two roads paved, a kerb as high as a wall in the structure**: a road's
  outer verge with another road's bed or a junction's ground past it is paved as one along a
  terrace is; a kerb's face 0.3 m high or more between a bed's bands or at its edge is drawn in
  the structure's surface. `BandsRules` 26.
- **Plots left on the ground and straighter platforms** (`mosaic.Terraces.Natural`,
  `Terraces.Straight`, `site.TerraceRule`): a building's plot whose plane lies within Natural of
  the ground all over it gets no platform and is paved as an apron at the ground's heights; a
  platform's outline away from the roads runs straight within Straight of its plots' edges,
  never onto a band. Zero, as before. `site.On.Terrace` and `TerraceFrom` take a TerraceRule.
- **A straight outline's short stretches drawn into their neighbours, the ground kept whole by
  a terrace's edge** (`mosaic.Terraces.Stretch`, `Terraces.Feet`, `site.TerraceRule.Stretch`): a
  platform's straightened outline has no stretch shorter than Stretch but at its ends; within
  Feet of a terrace's edge the ground keeps every point its relief has, so the slope by a wall
  keeps its shape, no fan of long triangles at its foot. Zero, as before. `BandsRules` 28.
- **The open ground banked to the platforms** (`mosaic.Terraces.Bank`, `site.TerraceRule.Bank`,
  `site.On.Bank`, `site.On.BankFeet`): the open ground beside a platform's edge runs from the
  top's height to its own in one slope no steeper than Bank, up or down, and keeps its own
  height along a road's edge; a wall stands at an edge only for what the slope cannot take and
  for a step over 4 m, and where two edges leave a bank too little room, at the one alone whose
  top lies farther from the ground; a plot left on the ground is paved on the banked heights,
  its edges cut 2 m apart where a bank reaches them. The heights are the banked ones for the
  cells and the picture alike, the ground's points kept on a bank, along its foot and in pairs
  across a platform's edge, so its cells meet on the edge. Zero, no bank. `BandsRules` 37.
- **Sidewalks in their street's paving** (levels of roads laid as bands): a footway's stretch
  joined into a street's cross-section is drawn in the pavement's surface, its verge toward the
  street too; a footway away from any street keeps its own.
- **The mosaic ground's close tier under a walker's feet** (`topography` over a level's
  meshes): a kind's `painter.Detail.Close` is laid on a mapped grid's ground too, its tiles at
  their `Side` in patches, turned and mirrored as the lattice lays them, fading in by the shown
  pixels as there, a pixel laying either tier as often as the lattice would show the close one
  over the middle one, which is held coarse under it as there. A level whose kinds lay no close
  tier draws by the shader it drew by.
- **The mosaic ground mottled by its tiles and coloured by its steepness** (`topography` over a
  level's meshes): a middle tier's `Mottle` lays its tiles' own colours over the kind's in the
  patches its tiles lie in, and a style's `Steep` turns ground steeper than its `SteepFrom` to
  its colour over five degrees, as the lattice's albedo does, at every level the meshes are
  drawn at. A kind styled with neither draws as before.
- **A photograph of the place on the mosaic ground** (`topography` over a level's meshes):
  `WithPhotograph` and a style's `Photographed` colour a mapped grid's ground too, the
  photograph over the whole level from its north-west corner, at every level the meshes are
  drawn at, laid where its pixels span but a few shown pixels and nowhere nearer: a photograph
  of 10 m pixels tints the ground from afar and leaves it its kinds' own near the eye.
- **A bridge's structure as the game says** (`mosaic.Baking`): its piers as far apart as the
  game says of its road's highway (`Span`, a viaduct's farther than a street bridge's), its
  piers, its deck's edges and its railing in surfaces of the game's (`Structure`, `Railing`: a
  concrete, a steel), and the foot and the cap of its pier's model kept at their height, the
  rest drawn out to the ground (`PierEnds`). A game saying nothing bakes as before, to the
  byte.
- **The close scale's two levels as one, for a weak machine** (`world.CloseAsOne`,
  `Settings.CloseAsOne`, `Config.CloseAsOne` its start, a switch under Graphics where the ladder
  enters the close scale): a sector at L0 lies beside one at L2 and L1 goes at full pace where L0
  is the finest seen, so the ground's relief under a ridden unit no longer draws and ticks the
  ring round it a level finer (Madeira ridden behind: 31 and 34 FPS against 25 and 28, 28.9 k
  entities awake against 41.0 k). Off, the ladder grades and paces as before.

**Changed**
- **A model made with its walls carried on under its foot takes no footing**
  (`buildings.Spec.Mesh`): one whose file goes down under its floor stands on its own walls
  where the ground falls away, no box of the kind's stone laid under it.
- **A bridge carries no verge**: a road on a bridge keeps its lanes and its pavements whole
  and a kerb of half a metre under its railing where the road has a verge on the ground, which
  a deck drew in its slab's concrete as a walk leading nowhere.
- **A building's floor by the street it fronts** (`mosaic/site.On.Stand`): a building whose door,
  or a wall's middle of one with no door, lies within 3 m of a street's walk stands as high as
  that walk; one fronting no street stands on the highest ground at its corners, its middle and
  its door, where it stood on the ground at its door. A building standing as a model of rooms
  takes the same floor.
- **The ground a building stands on baked as cells free of buildings** (`mosaic` levels of
  roads laid as bands): a ground's own cell a building's outline reaches is cut into convex
  cells round it, each a neighbour of the others across the stretches they share, of the cell's
  old neighbours along its outline, of the roads beside it and of the doors before it, so a
  route leads round a house as it leads along a road and a walk within a cell goes straight. A
  gap between two walls narrower than a walker is a link as wide as it is, which the finder
  refuses. A level of roads laid as bands is baked anew (`BandsRules` 16).
- **The mosaic ground's middle tier laid as the lattice's, no pattern magnified far off**
  (`topography` over a level's meshes): a kind's middle tier, all its variants, laid in patches
  none seen repeating, each tile's own colours over the kind's (the grains the painter bakes for
  the lattice, the mapped board's tones gone), read from the copy its texels span a pixel in,
  fading into the kind's colour as its tiles shrink, held where blown up under a close tier, in
  place of the first tile's two octaves laid wider and wider with distance (a square's cobbles a
  metre across read as stones metres across from 150 m). A tier's `Side` is its tile's on the
  meshes as on the lattice: a game that set it eight times over for the two octaves sets the
  tile's own. The ground's shader keeps Intel's SIMD16: the sway's gust is worked out at the
  corners, and only where the grain shows.

**Fixed**
- **A house was seen through by its windows** (`buildings`): the windows of a house's room are
  glass seen into from outside, as a model's are, where they were holes; a pane seen from
  behind by an eye outside its house is the day beyond it, a model's too, where the house
  showed what stood past it from window to window; and a room's ceiling stands before an eye
  under it outside the house, where a window looked up to the sky.
- **A building assembled lost its walls at L3** (`buildings`): the walls its bays stand in are
  drawn painted there, as its doc says, where only its roof and blind walls stood.
- **A crossing led nowhere** (`roads/site`): a crossing whose side reaches another road's kerb,
  across a strip of land or with none between, where no crossing of that road stands, meets
  nothing there and is none.
- **No fold of centimetres in a junction's corner** (`roads/site`): a kerb put together of two
  pieces no longer steps back on itself where they join, which crossed the outlines of three of
  Funchal's junctions.
- **Two roads of two cross-sections drawn as one where they run on** (levels of roads laid as
  bands): a bed ended on its own line with its own widths at a joint, capped, so the kerbs
  stepped and the lines broke where a street gained a lane or lost a pavement. Both beds now end
  on one line across the joint, the carriageway's kerbs halfway between the two's, the bands
  either has led to them over 4 to 24 m, a band the other lacks running out to nothing.
  `BandsRules` 38.
- **A junction ended square at a bridge's or a tunnel's foot** (`roads/site`): where several
  roads met a road going on to another level the junction's outline ran to a point past the
  place, onto the deck. The road going on is an arm of the meeting, ended on the line across it
  at the place.
- **A junction's ground and the bridge leaving it as high on the line they share**
  (`mosaic/site`): the junction stood as its other arms' ends told, the deck at the ground's
  height tilted as the ground lay, a step of metres between them. The junction's ground takes
  the deck's end line at the deck's height, the deck level across there
  (`site.OnGround` sets `Deck.Tilts` to nothing at such an end); a corner's kerb is laid up to
  the deck's edges in the deck's own bands, none across its foot.
- **A junction's kerb kept out of its arms' carriageways** (`roads/site`): a narrow road leaving
  a wide one within its width cut a notch into the wide one's carriageway; the corner now
  follows the wide one's edge there.
- **The ground beside a terrace's wall at its own heights** (levels with terraces): a row of the
  ground's points stands on the open ground just past every edge of a terrace or an apron that
  stands apart from it there, so the ground between two platforms is no longer drawn at their
  heights by the triangles reaching it from them, leaving an open step no wall closes.
  `BandsRules` 33.
- **A junction of pedestrian streets drawn in their paving** (`site.Hub.Driven`, `Walked`, `As`,
  `Walks`; levels of roads laid as bands): a junction's middle was a carriageway whatever met in
  it, so a pedestrian street or a track ran out in asphalt at every junction of its own. Where
  fewer than two arms have lanes the junction is drawn as its pedestrian street's ground, a
  track's with none; where a carriageway goes through, it keeps the ground between its arms'
  edges, led to where they meet round a bend, and the others' mouths beside it are drawn as
  theirs, an island in one paved with it. A junction whose cut does not cover it whole stays a
  carriageway. `BandsRules` 27.
- **A pan in the perspective keeps the eye as high over the ground as it was** (`cameras`): the
  stick's foot slid at its own height whatever the ground did under it, so a camera panned
  towards a slope came lower and lower over it; it rises and falls with the ground it is slid
  over, eased, a wall or a step under it never moving the picture at once.
- **A walk round a building's wall** (a map's cells): a way round one building no longer goes by
  a corner lying within another (two houses a slit apart are gone round as one), a corner the
  way passes nearer than a walker's clearance bars it wherever its ends stand, and a place a
  walk goes by within a building is taken out of it, a door's sill and room aside: a walker on a
  pavement a building reaches onto no longer presses on its wall for ever.
- **A storey crossing into no neighbour brought a game down** (`board`): a map's deck shorter
  than the ground's cell under it, both its heads lying there over another road (Funchal's, a
  bridge of 7 m over a junction), made a piece whose floor ran nowhere, and the board panicked at
  the first tick. Such a storey stands no piece now (`board.StoreyPieces`): nobody walks onto it,
  and the map maker's report tells it where it lies.
- **A model house's landing sunk under its porch brought a game down** (`buildings`): the
  landing before a model's door was laid wherever its steps were, its height taken over the
  cell before the door; where that cell's ground rises along the wall or past the steps (Funchal:
  a venda, a quinta, a sobrado and a moradia on slopes, 2 to 13 cm), it lay under that ground
  with no room over it, and the board panicked as the house's sector came near. No landing is
  laid where the cell before the door lies as high as the threshold: the door is come in at from
  that cell's own ground.
- **The sky seen between two roads laid side by side at heights apart** (`mosaic`, roads laid as
  bands): two roads a map draws nearer than their widths overlap, and each one's bank gives way
  under the other's surface, so nothing stood between them; from the lower one the sky showed
  under the higher one's edge (Funchal: the VR1's two carriageways 7.6 m apart and 1.2 m apart in
  height, a square by the marina 2.2 m over the street beside it). A face of the kerbs' stone now
  stands down every edge of the roads where another's surface lies past it lower than the floor
  under the edge, running on under that surface. A level of such roads is baked anew
  (`BandsRules` 12).
- **Roads ending on a level's edge sunk far under the ground** (`mosaic`): past the edge of a
  level with coastlines the ground was told as the sea at zero, and a road is graded by the
  ground 12 m round it, so one ending on the edge was laid a share of the way down to zero and
  climbed back at its steepest (Funchal's window: its northern roads 120 to 140 m under the
  ground at the edge, those on its other edges 7 to 97 m). The ground past the edge is now the
  ground at the edge, the land where the level meets its edge on the land; a level whose edge
  lies in the sea is as before. A level of roads laid as bands is baked anew (`BandsRules` 13).
- **A walker sent off a road walked into the houses along it** (`mosaic`, roads laid as bands):
  a road's side was made a neighbour of the ground's own cell beside it along its whole length,
  whatever stood across it, and a walker crossing abreast of itself met a wall and gave up
  (Funchal: a pavement whose back is house fronts for 19 m of its 20, another whose end a house
  stands over). A side or an end is linked now only along what no building's outline stands
  across, by the first stretch of it two metres long or more, and one wholly built across not at
  all. A level of roads laid as bands is baked anew (`BandsRules` 15).
- **A walk in a map's cell led between two houses wall to wall** (`board` over a map's cells):
  each walled cell was gone round alone, at most eight of them a leg, so a row of houses wall to
  wall was gone round house by house and a longer one walked through. Walled cells sharing a side
  are one wall now, gone round by the corners of their joint outline's hull, however many.

- **A walker circled a strip whose line comes back beside its start** (`board` over a map's
  cells): where two parts of a cell's line lie within a metre of each other, a loop's end by
  its start, a walk goes on from the part its way lies along, where it took the nearest and
  went round the loop again.
- **A seam between a square baked anew and one kept** (`mosaic.Regrounding`): a square whose
  mesh draws a triangle of the ground reaching an area that changed is baked anew with it, a
  coarse triangle's far from where its corners stand.

**Improved**
- **The mosaic ground's far picture paid only where a kind asks for it** (`topography` over a
  level's meshes): a level none of whose kinds is mottled, steep or photographed draws its ground
  by a shader without them (`look/ground`: 108 FPS again where it fell to 102); where they are
  asked, a steep colour is worked out a pixel at a time for its kinds alone and a mottle's reads
  go side by side (Funchal's start view: its far picture 2.4 ms where it took 3.6 ms, a street
  ridden behind as before it came).
- **A level's buildings found in a moment** (`mapfile.Footprints`, `buildings`): a map's
  entrances are matched to the outlines near them by an index, no longer every one against every
  one, and the buildings plugin works a level's footprints out once whatever number of kinds
  stand on them: Funchal's 8 461 buildings in 13 ms a call where they took 4.6 s, its start
  under ten kinds of house a minute shorter, the same footprints to the byte.

## v0.35.0 — 2026-12-21

The ground textured in tiers: a kind's photographs at a middle scale and a close one under a
ridden unit's feet, several a kind laid with no repeat in their own colours, the grain a feature
on the ladder of levels; far off the ground keeps a picture, its tiles' patches, its steep
flanks and a photograph of the place.

**Added**
- **A close tier of a kind's ground** (`topography`): `painter.Detail.Close`, tiles some two
  metres across laid over the middle tier at the close scale (L0, L1) alone; under them the
  middle tier gives only what is larger than its tile where its texels would be magnified.
- **Several tiles a tier** (`painter.Tier`, `painter.Tile`, `MaxVariants`): up to four pictures
  a tier, laid in patches some eight tiles across, each shifted and turned by quarter turns where
  it lies, so no tile is seen repeating, from above to the horizon or under the feet.
- **The grain on the ladder** (`topography.GrainFeature`): on a square board the close tier at
  L0 and L1, the middle tier to L3, the kind's colour alone from L4, yielding to the frame
  budget (an entry on F10).
- **A close tile in relief** (`painter.Tier.Relief`): at the finest level the close tile's
  brightness tilts the ground's light, as deep as the game says.
- **The ground far off keeps a picture** (`topography`): a tier's patches of variants stay as a
  mosaic of their own colours (`painter.Tier.Mottle`), a kind's steep ground takes a colour of
  its own (`painter.Style.Steep`, `SteepFrom`), and a photograph of the place colours the ground
  as far as each kind takes it (`Plugin.WithPhotograph`, `painter.Style.Photographed`), all baked
  once into the ground's colour, so they cost nothing a frame.
- **A shader's Metal verdict for a plugin's tests** (`render/gputest.Metal`).
- **Demo `look/fields`**: a valley at life size, its kinds of ground side by side in
  photographs, from above to under a ridden hero's feet.

**Changed**
- Breaking: `painter.Detail` is two tiers, `Middle` and `Close` (`painter.Tier{Tiles, Side,
  Relief, Mottle}`, `Side` in world units); `Detail.Image`, `Across` and `Metres` are gone, and
  `MaxDetails` counts the tiles of every tier.
- A tile keeps its own colours, its mean brought to the kind's colour and a grey pixel staying
  grey under a kind of another hue (`Tile.Muted` turns its colours toward a grey).
- gogpu v0.56.4, wgpu v0.35.13, naga v0.22.11; the cap on a Metal frame's passes is gone with
  wgpu's fix, unchecked on a Mac yet.

**Improved**
- A kind's tiles are read from smaller copies by a pixel's footprint: sharp near, steady far,
  no longer faded out below 40 pixels a cell.

**Fixed**
- An image over 32 MiB is written to the GPU in bands of rows: wgpu (up to v0.35.13, gogpu/wgpu
  #528) copied a write over 64 MiB from its first staging buffer alone, and the next buffer's
  write crashed (a sheet of more than 30 tiles).

## v0.34.0 — 2026-12-19

Houses of models: their rooms laid out on the board's cells, their storeys on the cells' levels,
stairs inside walked up and down, steps before a door in three shapes with railings, a lamp a
room, the house opening round the room and the storey stood on, on lattice boards and on the
mosaic board.

**Added**
- **A model's plan** (`model`): `Mesh.Plan` is what a file says of its inside by nodes drawn in
  nothing: its rooms, cube empties named from `room`, on the storeys their floors put them on
  (`Plan.Storeys`); its doors, named from `door`, the one its leaf hangs in its entrance
  (`Plan.Entrance`); its flights of stairs, a cube named from `stairs` their first leg and the
  points hung on it where they turn and their head (`Flight.Line`, `Wide`); its lamps, points
  named from `lamp` (`Plan`, `Span`, `Flight`). Its part named from `leaf` is a door's leaf,
  turning about the upright line through its own origin by up to `LeafReach` either way, posed
  as a hung part is (`Bent`). `Mesh.Glazed` names the materials of its panes (`Mesh.Panes`: the
  boxes round them); a vertex tells the room it is of, the one it lies in or whose cube its part
  hangs on (up to `MaxRooms`), and whether it is a pane's, and `Buffers.Lamps`
  (`world.Meshed.Lamps`) is where the rooms' lamps lie in the table of poses (the WGSL's
  `modelRoom`, `modelGlass`, `modelLamp`).
- **A flight of steps within a cell** (`board`): a `cell.Stair` beside a `cell.Floor` on its
  entity is the flight the floor is come onto by from the level of its cell under it
  (`cell.Built.Below`), straight or turning by quarter turns of winders (`StairPoints`,
  `Stair.Check`), rising evenly along its line. Whoever stands over it stands on it, the floor
  open over it, paced as on a slope as steep from as its front comes onto it (`Read.Climb`); it
  is saved with the game (`BoardRead.Stairs`, `Stair`, `OnStair`).
- **Routes up and down a flight** (`navigation`): a floor come onto by a `cell.Stair` is a step
  between two levels of its cell, priced as a slope along the flight's length and seen by the
  hierarchy and the fields; a unit walks to its foot, along its line to its head and off it
  aside, far off as near.
- **A model's inside and its door** (`buildings`): what lies in a room of a model's plan is lit
  as a room is, by a share of the day and from dusk by the lamp hanging there; its panes
  (`model.Mesh.Glazed`) are glass it is seen into by where it stands whole, none of it from
  within, and painted where it stands plainly, dark by day and lit as its lamps burn. A model
  whose plan tells a door with a leaf has a door, its file's (`Spec.Door` stays refused beside a
  `Spec.Mesh`): an entity standing with its building (`Spec.Doorway`, its socket `Door`), the
  leaf swinging on its hinge as `Leaf`, `Spec.Shut`, `Swing` and `Inward` say and stopping a
  body as a solid's does.
- **Steps before a model's door** (`buildings`): where the ground lies under its threshold, a
  landing and steps of its footing's stone lead down to it, no higher than `Spec.Stairs`, the
  door's socket at their foot: straight out, along the wall either way or, where no straight
  flight stands, round a quarter turn of winders; of those that stand clear of what stands for
  good, on ground a step stands on, the one ending nearest what the door is joined to. They are
  railed where they climb about a metre, a rail as thick as an arm on posts a metre over the
  nosings, by the landing too.
- **A model's rooms on the board** (`buildings`): a model whose plan has rooms and a door its
  leaf hangs in, standing square to a square lattice on whole cells, stands each room a room of
  the board (`interiors.Room` under a `light.Shelter`, lit through its panes and its door and by
  the lamp its file hangs there), its walls stopping a body at the model's faces. Its storeys
  stand on the storeys of their cells, three at the most, the plan's doors between two rooms
  lead between their cells, and its flights are the `cell.Stair`s of the floors they lead onto,
  a body kept off their sides and the holes they leave (`Plugin.WithCollision`); the steps
  before its door are walked onto a landing on the board. The house opens round the room and the
  storey an uncovered entity stands on, the storeys over it gone, and lets the cameras into its
  rooms. `Types.Define` refuses a model of more than three storeys or of more than 32 rooms over
  them all.
- **Rooms hung on a lattice** (`board/grid`, `board`, `buildings`): `DefaultGrids.Roomed(lattice,
  free)` is the lattice keeping `free` numbers past its cells for rooms hung on it (`grid.Roomed`,
  `RoomedOf`, `BoardRead.Roomed`; `Room`, `RoomWay`): a room of a house standing anywhere over
  the cells, turned any way, several houses to a cell, is a cell of its own, entered by its
  house's door from the lattice's cell before the threshold, which has one way more a door, and
  by doorways from the house's other rooms. A model with rooms standing otherwise than square on
  whole cells is hung so as it is stood (`buildings.Stood.Hung`, `Rooms`), its porch a cell of
  its own where its threshold stands over the ground, and walked as one on whole cells is;
  routes are exact at every level of the ladder, and the rooms are saved with the game.
- **Doorways where the file has them** (`board`, `navigation`): `cell.Doorways` beside a room's
  `cell.Floor` says where each of its links into its storey's rooms opens (`Doorway`,
  `BoardRead.Doorway`), a storey's own apart from the one under it; a walk goes to before a
  doorway, through its middle and on past it.
- **Flights over a landing** (`board`, `model`): a `cell.Stair`'s points may be landings
  (`Stair.Landings`, `Landed`, `Climbed`, `Climb`; a plan's `model.Flight.Landing`, a point named
  `landing` in the file), level between two straight flights, so a stair hall's two flights turn
  back over one. A flight may cover its room's middle: `BoardRead.Stand` is where one stands on
  such a storey, `OffFlights` and `Bands` what a walk across the room keeps off, a flight stepped
  onto by its ends alone.
- **On a board of a map's cells** (`mosaic`, `buildings`, `board/mapfile`):
  `mosaic.Baking.Models` names the models a level's buildings stand as by their tag; one whose
  plan has rooms is baked a walled cell a room of its ground floor, turned to open its door at
  the map's entrance (`mapfile.Footprint.Facing`), the rooms either side of a door neighbours
  across it, on ground laid level with the highest at its corners. A porch is baked before a
  door whose threshold stands over the ground, a cell of its own the steps are laid on. The
  model stands its rooms, storeys and flights on those cells, turned any way.
- **A house's insides at the close scale alone** (`world`, `buildings`): a sector ticked at L0
  or L1 is held at the close scale till it has lain coarser the ladder's `Fold`
  (`world.Read.CloseSectors`), and a house's rooms, storeys, flights and doors are laid where
  its sector is held so, in a settlement or not. Farther off the house is whole to the cameras
  and the routes; a unit sent into it goes in by its door and stands on its ground floor.
- **A building and its hung rooms are entities** (`buildings`): a building standing carries
  `Stood` (its kind's number, `Types.Name`; its line, `Stood.Row`), a room of its ground floor
  hung on a lattice `Hung` with its ways (`HungWay`); the lattice's rooms are found anew of them
  after a load.
- **A round unit** (`board`, `collision`, `navigation`): a unit of a square `Shape` is the circle
  inscribed in its box (`aabbworld.Round` in its `Base.Caps`, a capability a kind's `Spec` now
  starts its entities with) where it meets a wall, an outline or another body; navigation
  measures it by its radius against walls, doors, flights and others and plans it through a gap
  by its diameter at any angle.
- **A door opening inward** (`board`): `cell.Floor.Inward` has the leaf in a room's `Door` swing
  into the room, off its walls' inner face; a walk goes round the leaf on the side it opens to.
- **Where a floor's ways lead** (`board`, `navigation`): `BoardRead.LeadsIn` tells whether a body
  comes to a place on a cell's level from the ways into it, round its flights; several units
  sent to a floor stand where they do, the rest round the place the board tells.
- **A massed stand** (`forest`): a tree of a `Stand.Massed` with trees all round is drawn by the
  plugin as a card giving way, no entity, but where its sector is seen at the close scale; a
  road through the forest stands the trees at its edge as entities.
- **Baked shadows of what is no entity** (`light`, `forest`): `light.Write.Casts` has an entity
  cast in a sector the baked shadows of `light.Block`s; `forest.Plugin.WithLight` casts a
  massed stand's trees so. `light.Write.Reshelter` has the shelters taken anew once one changed
  in place; `interiors.Read.Relit` and `Bare` tell the rooms' lamps read anew and the rooms an
  uncovered entity stands in.
- **Shelters in columns** (`render`): a frame lights under `MaxShelters` shelters, laid in
  columns of rows; those past them are lit as the open.
- `examples/board/buildings`: a house of two rooms, a farmhouse of two storeys, its stairs
  straight along its back wall, and a tower, its stairs winding round a corner, each railed with
  a lamp in every room; cabins up a bank come up to by steps of each shape; a hut askew and two
  to a cell, and a house of flats 14 m by 10 of ten rooms on two storeys, two flights over a
  landing in its stair hall, hung on the lattice; villagers sent in by a click.
  `examples/board/streets`: a cabin, a farmhouse and a tower on the hill's flank, up steps before
  its door, of models whose rooms are cells of the level.

**Fixed**
- `topography`, `light`: a ground laid as a mosaic takes the baked shadows of its relief and of
  what stands on it; the light was given no lattice there and dropped the bake.
- `navigation`: a walker is led round a house hung on a lattice to the place before its door
  from any side and out again, whatever the house's turn, between the houses of one cell and
  round one of more corners than a ring keeps; it comes off the steps before a door by their
  foot.
- `navigation`: a unit come in by a door steps out of its jambs' way once, and off the wall
  before the door it goes out by once (`MoveOrder.SteppedOut`, `SteppedOff`), where it circled
  till it happened to stand right; struck, it steps aside to the side its way leads to and not
  at all off what its way leaves.
- `board`, `navigation`: a room's place to stand lies clear of its walls as thick as they are; a
  flight's band ends square at its foot and head; one unit sent to a floor stands where the
  board tells it to; a porch's middle lies where its landing reaches the steps' head.

**Changed**
- **A building of a model stands whole on a slope** (`buildings`): on the highest ground under
  it, no longer the lowest, with a footing under it down to the ground where that falls away,
  dressed in its kind's `Spec.Stone`, drawn at every level.
- `topography`: the cage is free in every room standing on a cell, a house's storeys one over
  another, and solid under the lowest alone.
- `board`: over a map's own cells a unit holding the ground does not keep to it in a walled cell
  or on a floor a game lays over a cell (`BoardRead.LevelHeld`); a band a game lays there runs
  to each neighbour its links name; an edge two walled cells share is the building's wall, not
  the board's.
- `buildings`: a solid part's instance is eight vec4 where it was seven: a part may lean and
  taper (a rail, a winder). A model standing its rooms is outlined by its ground floor's walls,
  no longer by its whole mesh: its eaves and a porch on posts leave its threshold free.
- `board`: while the grid is shown, the rooms and porches hung on a lattice are outlined in its
  line at their ground floors.
- `world`: a field whose parts all stand for good folds kept as its rules give it, its stretch
  previewed anew before its sector is photographed again.
- `navigation`: a `MoveTo` to a level no cell has is refused, the unit's order as it was.
- Breaking: `BoardRead.Reaches` and `ReachesOn` are `LeadsOut` and `LeadsOutOn`: a floor leads
  out towards a neighbour, as the ways into it lead in to a place (`LeadsIn`).
- `mosaic.BandsRules` is 11: a level whose roads lie as bands, baked before, is baked anew.
- `model`: `Mesh.Rests` tells no door's leaf as its hung part.
- goke v3.10.0, aabbworld v1.22.0.

**Improved**
- Nothing walks every room a step: what stands on the cells, the rooms' lamps and the shelters
  are taken anew as they change, the rooms' outlines drawn in the sectors seen; the weather
  walks the ground's cells alone and the wind the cells of swaying kinds.
- `navigation`: a unit's walk is led round what stands once a tick. `minimap`: an outline's
  corners are picked again only as its camera's lines of sight move.

## v0.33.0 — 2026-12-16

**Added**
- **A mesh that moves** (`model`): `model.Read` reads a file's skins and animations.
  `Mesh.Clips` are its animations by the names they have there (Blender's actions); what hangs
  on a skin's joints moves with them, by up to four weights a vertex, and what hangs on a node
  a clip moves, turns or stretches moves with it without a skin (a mill's sails, a gate's
  leaf). Tracks run evenly, in steps or along a cubic spline. `Buffers` hold the table of the
  mesh's poses, `PoseRate` (30) a second of each clip (`Posed`, `PoseNumbers`), and
  `Mesh.Size` holds it in every pose. Shapes blended (morph targets) are left unread.
- **A kind posed by its clips** (`world`, `topography`): after `Atlas.AddMesh`, `Slot.Clip`
  has the kind go round in a clip (`WhileMoving` after it: only while its entity moves),
  `Slot.ClipUnder` round in another while under an effect, `Slot.ClipAlong` run one once along
  an effect's course and `Slot.ClipHeld` stand in a clip's last pose. The mesh whole is posed
  on the GPU between two rows of the table, where it is uncovered and gives way too; beyond
  the bodies' reach its cards show the clip it goes round in in `ClipPaces` (4) poses from
  each of the eight sides; its shadow is cast and it is seen from above in as many poses of
  whichever clip it is in (`Paced.Own`, `Above`). A clip plays at the tempo it was made at
  or, told `Slot.Striding(length)`, goes round once as its entity covers that length, however
  fast it goes: a walk's feet keep to the ground. In the sheets a mesh is as made.
- **A model's coarser mesh** (`model`, `world`, `topography`): `Mesh.Coarser(share, within)`
  is the mesh in fewer triangles, its edges folded one into an end at a time where the shape
  changes least and no vertex leaves its faces by more than `within`: every part stays a
  solid, its sharp edges, its open ones and those between its paints stay edges, its joints
  and weights are kept. `Atlas.AddMesh` folds a model to within a shown pixel of where L3 is
  nearest (`Bodied.Coarse`, none of a model too plain to fold), and a view in relief stands it
  whole in that mesh at L3 (`world.BodyForm`: `BodyCard`, `BodyWhole`, `BodyCoarse`), in its
  own nearer; the frame budget never brings the coarser mesh nearer. `Meshed.Triangles`
  counts a mesh's.
- **A patch of a shadow in its caster's outline** (`model`, `render`, `world`):
  `Mesh.Footprint` and `Body.Footprint` are a shape's outline seen from above, of `FootSides`
  (8) sides at the most. `render.Frame.CastOver` casts a patch over such an outline
  (`OutlineCorners`), turned, drawn out away from the light, the sun's or a lamp's, in place of
  the rectangle round its box; the world casts every kind with a body so (`Bodied.Foot`), so
  from L3 on, where a shape's own shadow becomes a patch, a round thing casts a round one and
  a thin one a thin one.
- **Stopped by an outline** (`collision`): what stands for good with a `collision.Outline`
  (`OutlineOf` a footprint) stops colliders by that ring, turned as it is headed, where the
  game asks (`Plugin.WithOutlines`), whatever its box; no Collider needed. Routes know nothing
  of it.
- **Buildings of models** (`buildings`): a kind of `Spec.Mesh` stands as that model in place
  of parts, by its line's middle and turn: whole at the close scale and L2, in its coarser mesh
  at L3, its boxes in its mean colour far off, the plugin drawing it at every level as it
  draws its solids. `Spec.Clip` has a clip of its file go round (a mill's sails);
  `Plugin.WithCollision` stops bodies by its outline seen from above (`Spec.Clear`: what lies
  higher is left out, `model.Mesh.FootprintUnder`), and it lies in the world's outlines by it.
  It has no room. `world.Atlas.Mesh` readies a model for a plugin that draws it itself
  (`Meshed.Clip`, `Meshed.Tall`).
- **A baked shadow in its caster's shape** (`render`, `light`): a `render.Block` of a
  `render.Shape` casts its baked shadow by the shape's triangles thrown along the light onto
  the ground, in place of its box, to `render.ShadowReach` heights as any shadow, the light
  fading in past its edge over a penumbra as wide as past a box's, wider the farther it is
  thrown, so what is thinner than a pixel of the shade casts too. A kind names
  one in its `light.Shadow.Shape`, of the light's `Shapes` (`Plugin.Shapes`, `Define` by name;
  `model.Mesh.Corners` are a model's); `buildings.Plugin.WithLight` has a building of a model
  cast its own.
- **A model as tall as its entity** (`world`, `topography`): `Slot.Stretched` after
  `Atlas.AddMesh` stands a kind's model as tall as its entity, whole and as a card, as a
  `model.Body`'s `Stretched` does a body: a pier under a deck.
- **A model's surface** (`model`, `world`, `topography`, `buildings`): a file's materials are
  read whole. A normal map bends the ways out of a surface, so it is lit as its relief says,
  whole and on its cards; its roughness and its metal, by their numbers and their image, have
  it gleam where it throws the sun at the eye, a metal's gleam its paint's colour, the rougher
  the broader and the fainter and none of a matt one, on its cards too, to the eye each was
  photographed by; a metal, the smoother the more, shows the sky where it throws the eye's
  way up and the lit ground where down in place of its paint's own tone (`modelMirror`,
  `modelMirrored`, `modelSky` and `modelGround` in the WGSL); an emissive image shines where and as
  it says (`KHR_materials_emissive_strength` to the full); a material's images lie over it as
  the file places them (`KHR_texture_transform`). `Buffers.Surface` and `Buffers.Glow` are the
  images beside `Pixels`, `world.Meshed.Surface`, `Glow` and `Images` what a draw takes.
- **A file in parts** (`model`): `ReadFS` and `MustFS` read a .glb or a .gltf with the buffers
  and the images it keeps beside itself, from an `fs.FS` (an `embed.FS`).
- **A model's material marked** (`model`, `buildings`): `Mesh.Marked` marks a file's
  materials by their names for whatever draws the mesh to paint a colour of its own into:
  all over one of no image, and where its image's alpha is clear over one painted from an
  image, which is cut out no longer (`Mesh.Marks`, `Mesh.MeanIn`: its colour far off so
  painted; `modelMark` in the WGSL). A building of a model takes its kind's `Spec.Washes`
  there, each building one of them by where it stands, as a solid's walls do, near and far
  off: one model, houses of many colours.
- **A model resting on the ground** (`model`, `world`, `topography`): `Mesh.Rests` are the
  points a file says it rests by, its nodes drawn in nothing and named from "rest" (Blender's
  empties): one hung on the file's root or on nothing is a point the model stands on, one
  hung on a part of it the tip that part comes down on about its own origin (a cart's shaft;
  one part a file, `BendReach` either way). A kind given `world.RestOn(mesh.Rests())`
  (`world.Rest`, `entity.MaxRests` points at the most) is stood by the topography, a unit and
  what stands alike, on the ground under its points, none of them under it, and not on the
  highest ground under its box: `Rest.Lean` is how the ground it rests on rises, `Rest.Bend`
  how far its part is let down. A view in relief draws the model whole leant so and its part
  posed (`Buffers.Bent`, `Meshed.Bent`, `world.Pose.Lean` and `Bend`; `modelLeant` and
  `modelRow` in the WGSL); its cards and its shadow stand as it was made.
- **A walk round what stands by its outline** (`navigation`, `collision`): with the collision
  given (`WithCollision`), a unit sent through a thing standing for good with a
  `collision.Outline` is led round its ring by the corners, the shorter way and clear of what
  stands beside, the cells of its route as they were; a goal on such a thing ends where the
  unit meets it. No game closes the ground under a model for it: `collision.Plugin.Standing`
  gives the rings near a box.
- A model resting leant, or with its hung part let down, stands whole in its coarser mesh
  where it would be a card, which shows it level and as made.
- **A bridge of models** (`world`, `topography`, `mosaic`, `model`): a mesh told `Slot.Lying`
  lies whole over the rectangle its entity lies over (`Lie`), drawn out as long and as broad,
  its foot its entity's Height under its Altitude, and stands as no card (`Bodied.Lain`,
  `Long`, `Broad`, `Pose.Drawn`); from above and in the sheets it is its photograph from
  above over that rectangle. A board's bridge so has a deck of a model, a stretch a cell.
  `mosaic.Baking.Pier` and `Rail` are the models a bridge of roads laid as bands stands on
  and is edged by, baked into the ground's meshes nearer than the strategic scale: a pier as
  wide as the deck, drawn out from the ground to its slab, a stretch of railing repeated
  along either edge on the deck's slope (`model.Mesh.Ways`: the ways out at a mesh's
  corners). A level's bands are baked anew (`mosaic.BandsRules` 10).
- **A model at L3 in smaller images** (`world`): its colours, its surface and its glow are
  read there from images a quarter a side, means of the model's own.
- **A model building lit at dusk** (`buildings`): what a building of a model glows with (its
  windows' panes) comes on as the sky's light goes, as a solid's windows are lit.
- **Eaves** (`buildings`): a solid's roof hangs out over its walls.
- **The way across a cell** (`board`): `Level.Way` tells the way a level lays across a cell by
  its kind's name, where `Level.Kind` says only that it is crossed: a road told from a river
  in the Spawn section.
- **`examples/look/models`**: the well's stones stand out of their joints by a normal map, the
  fountain carries a ball of bronze, the lanterns are read from a .gltf in parts and shine with
  their flame's picture. Its things are painted from pictures: the oaks' and pines' leaves and
  bark, the walkers' cloth and faces, the mill's boards and tiles, staves, planks and stone.
  Its oaks, pines and bushes stand in leaves: sprays cut out of pictures at their boughs'
  ends, their crowns painted as domes. Its carts are units resting on their four wheels as
  the meadow slopes under them, their shafts let down on the grass; one clicked rolls where
  it is sent or driven.
- **`examples/board/buildings`** stands a mill, its sails going round, a well and a fountain as
  buildings of models made in Blender, and a row of cabins of one model, each washed a colour
  of its own; **`examples/board/roads`**' bridge stands on piers of a model of dressed stone,
  its picture its own, under a deck of a model: planks on beams between railings.
  **`examples/board/streets`**' bridges stand on piers of a model, between parapets of one.
- **`examples/look/models`** moves: the hero and the villagers walk on a skeleton, look about
  standing and the hero waves (G); a mill's sails go round; a gate swings open and shut (E).
  A fountain of 6 704 triangles stands in 778 at L3. What stands heavy stops the hero by its
  outline.

**Fixed**
- A camera riding in a unit (`cameras`) whose eye met a roof over it, a leap in a tunnel,
  was lifted through the roof to the ground over the hill: the eye stays a margin under what
  is solid over the unit's feet.
- A body walking into a side of an outline (`collision.Outline`) beside a corner of it was
  pushed into the ring, and one meeting a corner by its flat side was thrown aside: a body
  standing is pushed out of the ring whole, the shortest way.

**Changed**
- Breaking: a vertex of `model.Buffers` is ten words (`VertexWords`), the joints it hangs on
  and their weights after its paint, then its gloss and its metal; `world.BodyLook.Body`
  takes the `world.Pose` a body stands in and the `world.BodyForm` it stands in, in place of
  whether it stands whole, and `Bodied.Card` the pace of its card.
- What stands for good stands on no outline but its own (`world`): a part an aggregate spawns
  (`world.SpawnPart`) carrying `world.Fixed`, a tree by its crown, is left out where its box
  lies over an outline lying in the world, spawned and in the sheets alike;
  `SpawnPart.Outlined` says the outline is the part's own, as a building's is.
- A model's paint is as glossy as its file says: Blender's own roughness of 0.5 gives a
  faint gleam where the surface throws the sun at the eye; a roughness of 1 is matt, as
  every model was drawn.
- Go 1.27.5 at the least (`go.mod`, CI), goke v3.9.1, ceremony v0.4.0, aabbworld v1.21.4,
  hpastar v1.6.3, mosaic v0.2.1, uid v1.3.1.

## v0.32.0 — 2026-12-15

**Added**
- **`model`, a shape in three dimensions described once** (a package of the root beside `lod`,
  data alone, importing no plugin and no GPU): a `model.Body` of parts, or a `model.Mesh`
  read from a file, with the WGSL that reads them (`model.WGSL`) for whatever draws them.
- **A mesh from a file** (`model`): `model.Read` (and `Must`) reads a glTF 2.0 file kept
  whole in one `.glb`, as Blender exports it, into a `model.Mesh`: its triangles through its
  nodes' places, its materials' colours and its vertices' own, its images (PNG or JPEG,
  several laid on one sheet), an image's alpha cutting it out, what a material emits shining;
  its front is the way the model heads, its origin the middle of its foot, a metre a world
  unit (`Mesh.Scaled`, `Footed`, `Size`, `Triangles`, `Buffers`). A file's skins, animations,
  lights and cameras are left unread.
- **A mesh as a kind's body** (`world`, `topography`): `Atlas.AddMesh` takes a mesh on as
  `AddBody` takes a body: whole in relief as far as the bodies reach, turned as its entity
  heads, leant by the wind, shaded, giving way, a card of itself from eight sides and from
  above beyond, in the world's sheets far off, photographed from above before a camera looking
  straight down.
- **A tree of a mesh** (`forest`): `forest.Spec.Mesh` in place of `Parts`, its `Height` and
  `Crown` the model's own where they are zero.
- **`examples/look/models`** (`make demo-look-models`): a meadow of models made in Blender by
  the script beside them: a hero and villagers, lanterns, a well, a cart, crates, bushes cut
  out of a picture, a wood of oaks and pines.

**Changed**
- Breaking: a body's description is `model`'s: `world.Body`, `Part`, `Paint`, `Shape`,
  `Spheroid`, `Cone`, `Box`, `MaxParts` and `MaxPaints` are `model.Body` and so on, and
  `forest.Spec.Parts` are `model.Part`s. `world.Atlas.AddBody`, `world.Bodied`, `BodyViews` and
  `BodiesFeature` stay the world's.

## v0.31.0 — 2026-12-15

**Added**
- **A feature on the ladder** (`lod`, `world`): what a plugin would hide or fade with distance
  it declares as a `lod.Feature` (`Goes` the pace of its systems, `Shows` the form drawn at
  each level, laid with `lod.Shown` and `lod.UpTo`, `Yields` the levels it gives the frame
  budget) and the world carries out through the `world.Feature` that `world.Plugin.Feature`
  hands back: `Pace`, `Seen` (every sector a camera sees it in, with its form: a
  `world.Showing`), `Form`. The buildings, the far trees, a map's tunnels, the lamps and the
  live shadows are declared so; the telemetry panel counts the sectors of each, a form.
- **One lever of the frame budget over the features that yield** (`world.Plugin.Detail`, a
  `cameras.Lever`): each shown a level coarser in the order declared, finer again the other
  way; `world.Coarsen` and `world.FollowBudget` set one by the player's word, two entries a
  feature on the settings screen, `world.Yielding` saved in `Settings.Features`.
- **Changes counted by sector** (`sector.Counts`, `sector.Seen`): the outlines' and what fits
  them (`outline.Read.Changes`), and the ground's heights (`world.Write.GroundChanged`, told
  by the topography; `world.Read.GroundChanges`). A socket with a `Step` is asked anew as the
  ground on its threshold changes.
- `lod_test.go`: every system of the plugins walks its entities at a pace of the ladder or
  stands, with its reason, in the test's list.
- **Sockets: where a thing standing for good joins another** (`world`, `world/outline`): an
  `outline.Socket` (a place on a thing's edge, the way out, its width and reach, a kind its
  plugin named with `Register.SocketKind`) is joined to the outlines lying on the ground before
  it whose kinds fit its own (`Register.Fits`, said by a game or a plugin knowing both;
  `Read.Joined` asks). An entity carrying a `world.Socket` is told `world.Joined` once as such
  an outline comes to lie there (`world.JoinedTo(kind)` its word) and `world.Parted` as it
  goes, neither again after a load.
- **A socket is barred where nothing can pass it**: by an outline of a kind barring its own
  (`Register.Bars`, `Read.Barred`) lying on its threshold, as far before it as it is wide, or
  by the ground there lying further over or under it than its `world.Socket.Step`. Its entity
  is told `world.Barred` and `world.Cleared`; how it stands is its `world.Joint`.
- `world`: the setting "Sockets" (`world.ShowSockets`, `Write.ShowSockets`) outlines the ground
  before every entity's socket, green where it is joined, red where barred.
- **A house's door is an entity that hangs open or shut** (`buildings`): a piece of its house
  in its doorway carrying `buildings.Leaf`, a knob an effect turns, and what the kind's
  `Spec.Doorway` says besides (roles, a collider); `Spec.Shut` starts it shut. Its leaf swings
  out on its jamb in `Spec.Swing`, half a second unless set: under half open nobody passes it
  and no light gets in by it. It is a socket of the kind `buildings.Door` reaching
  `Spec.Reach` before it: another building on its threshold bars it, or ground further off its
  floor than `Spec.Step`, and a door barred swings shut whatever its leaf says.
- `collision.Plugin.WithWalls`: walls besides the field's, standing or moving, asked anew each
  step (`collision.Walled`); `buildings.Plugin.WithCollision` gives the leaves of the doors
  swung off their walls, so a leaf pushes whoever stands in its swing out of its way and stops
  whoever walks into it.
- **Any number of lamps light a picture** (`light`, `render`): every lamp reaching what a
  camera sees, `light.MaxLamps` (1024) at most and `MaxLampsAt` (6) one place, where the eight
  nearest the camera did.
- **A lamp shines within a cone** (`light.Source.Way`, `Spread`): a street lamp's light falls
  from under its shade, none of it going up; `Source.Raised` hangs it over its entity's
  middle, `Source.AtDusk` has it burn as the sky's light goes, as a lit window does.
- **A shelter's lamp hangs somewhere** (`light.Shelter.LampAt`, `LampOver`): what stands under
  the shelter is lit from there, brightest under it. A room of `buildings` has a plafond in
  the middle of its ceiling, its floor and walls lit from it.
- **A shelter's lamp shines out by its openings** (`light`): from dusk a lamp of the open air
  in each opening that lets anything through, shining out and down, so a room's light lies on
  the ground under its windows and before its open door, and a tunnel's before its mouths (a
  tunnel laid by `underground`'s own rules; a map's tubes not yet). `light.Opening.Facing`
  says which way is out of the shelter.
- `render.Instances.Patch`: a few of the instances kept changed in place, between frames.
- `buildings.Stateful`: a game's buildings with effects of their own.
- `examples/board/buildings`: the doors hang shut; the hero come up to one swings it open
  with Space and shut again, a label saying so; a cottage whose door a shed stands before
  stays shut.
- `examples/board/buildings`: street lamps on the verges light the road from dusk.
- **What is walked lies as bands too** (`mosaic`, `mosaic/site`): over a level whose roads lie
  as bands of their own, a footway, a flight of steps (`site.Bed.Footway`, `Bed.Treads`), a
  square and a car park with its bays lined (`site.Plaza`) and a pedestrian crossing
  (`site.Zebra`, the kerbs either side of it dropped) are laid into the ground as the roads
  are, an end standing on the edge it meets at its height, and are cells of their kinds lying
  over the ground's, walked from a pavement over a crossing onto a footway, up steps and
  across a square.
- **The same over a board of squares or hexes** (`roads`): the footways, squares, car parks
  and crossings of `Config.Roads` are drawn as bands over the tiles and walked through the
  cells under them at their kind's pace.
- **The road tool lays what is walked** (`roads`, `roads/site`): a footway and a flight of
  steps as a road is laid, a square (`site.AsSquare`) and a car park corner by corner, a
  crossing by one click on a road; the raze tool razes each. `site.Edit.Outlined` and
  `Walked` say which an edit is; an `Estimate` of an outline tells its `Area`.
- `examples/board/streets`: a footway across the green, steps up a slope, a street to walk
  with a square, a car park and crossings; `board/streets-square` and `-hex`: a footway, a
  street to walk, a square, a car park and a zebra. The tool lays and razes each in all three.
- **Bridges and tunnels built in play over a level of bands** (`roads`): Shift+B takes the
  road in hand as a bridge (`roads.BridgeTool`) and Shift+T as a tunnel (`roads.TunnelTool`),
  `Held.Level` the level it is laid on; each runs from the ground to the ground, straight in
  height between its ends, and is refused with its reason where it is a road's or the other's
  way, ends on or crosses a road off the ground or leaves a road it passes no room. Built, it
  is baked as the level's own are and walked as soon as it stands, after a load from the first
  step; it is razed once nobody stands on it. `site.Standing` is the bridge tag of one that
  stands whatever it crosses.
- **A map's storeys laid anew in play** (`mosaic`, `board`, `bridges`, `underground`):
  `mosaic.Regrounding.Storeys` lays the storeys of the roads off the ground over cells laid
  anew, `board.Write.Retell` takes them with the cells, and the bridges' and the tunnels'
  wholes follow (`board.Complexes`, `board.Relaid`, `StoreyKey`): one whose pieces stayed
  stands as it stood. `mapfile.StoreysAsKept` are storeys as a level's tiles keep them.
- **A map's buildings stand on a board of its own cells** (`mosaic`, `mosaic/site`,
  `board/mapfile`): an area tagged `building` with a point tagged `entrance` on its outline
  (`mapfile.Footprints`) is baked over a level of bands as a walled cell (`site.Building`,
  `grid.Mapped.Walled`) on ground laid level, as high as the ground before its door, meeting
  one cell alone across its sill: the road's or the footway's lying there, else the ground's.
- **A house on such a cell is walked into by its door** (`buildings`, `board`,
  `navigation`): a level's line `{kind: house, footprints: house}` stands every building
  tagged so as the kind (`buildings.Row.Footprints`), turned as it lies, its room on its one
  cell, its floor level on a slope too; the board walls the cell along its outline but for
  its door, a route steps in by a door its body fits, crossed squarely by the sill's middle,
  and a walk across the ground goes round a building's corners a metre off its walls
  (`grid.Mapped.Barred` asks whether one stands in a straight way).
- `examples/board/streets`: a row of houses by a street, each with a path to its door, a barn
  on the meadow, a house on a slope and a shed without a door.
- `grid.Mapped.StoreyHead`: the head a leg between a cell's ground and a storey meets the
  ground at, and how far it runs on the ground.
- `examples/board/streets`: Shift+B lays a bridge and Shift+T a tunnel, priced by the metre.
- **A door swinging into its room** (`buildings.Spec.Inward`): the leaf hung off the inner face
  of its wall, nothing of it before the front, so a house stands on a pavement and whoever
  walks past its door is not struck; out before the wall where not, as before.
- `examples/board/streets`: the row of houses on the street's pavement, their doors opening
  inward and fitting a road (the ground before each shown by the setting "Sockets"); a wood
  of oaks and pines behind them, felled where a road is built through it; a road through a
  building refused by the game's rule, with its reason in the tool's window.
- **A road built in play is seen from afar** (`mosaic`, `topography`, `roads`): the lines a
  level's overview keeps of its roads are told anew, a tile of the overview at a time, over
  the roads as they stand (`mosaic.Regrounding.Lines`), and the picture takes a tile's lines
  in place of the level's own from the next frame (`topography.Write.PatchLines`, a
  `ground.Patcher`'s). The roads' plugin tells them with the ground it bakes, as a road is
  built or razed and once a game is loaded; a road in hand changes none. The ground told from
  afar stays the level's.
- `examples/look/ground` lays its roads as bands, of three ranks, and takes the road tool
  (Shift+R, 1 to 3 the kind) and the raze tool (Shift+X): a road built near is a ribbon on the
  map far off.
- `mapfile.GroundVertex.Line`: a vertex on the edge of a line painted on a surface, its `Up`
  the way out across the line.

**Fixed**
- `mosaic`: a flight of steps took each tread's height from a ramp following the ground, so its
  risers stood 8 cm high where the slope was gentle and 19 cm where it was steep; a flight is
  laid straight between a level landing at each end that meets something, bent only where the
  ground parts from it by more than a metre, and every riser of it is as high as every other,
  16 cm where its slope lets with treads no shallower than 32 cm. Levels baked before are
  baked anew (`site.Rules` 18).
- `driving`: a unit under gravity walked by hand was stopped on any slope or flight of steps
  climbing more than its step in the two metres past its edge, and went up only by jumping; a
  floor over its step stops it where its edge comes next.
- `bridges`: a house on a level's map lost its room as soon as a road was built or razed
  beside it, the room's standing floor taken for a deck no bridge owns as the board was told
  anew; no room's floor is a deck.
- `forest`: a tree felled as something came to lie on it stayed in the world's count of
  entities; it is despawned through the world.
- `world`: the ground before a socket was outlined at the socket's own height, so over ground
  lying higher than the sill none of it showed; each corner is drawn on the ground there.
- `examples/board/streets`: a load in a game begun in the same run put the camera back over
  the start.
- `mosaic`, `topography`: a road's painted lines, narrower than a pixel at L3, were drawn in
  patches from above wherever the road bent; a line's edge is drawn a third of a pixel out
  across it, so a line of any width is whole. A level baked before keeps its lines as they
  were till it is baked anew.
- `mosaic`: over a level of bands baked in windows, the ground of one window lay over the
  carriageway of the next along their border at L3 and L4, where a triangle a square keeps
  reached past the roads laid for it; the roads are laid as far as those triangles reach.
- `mosaic`: a square's mesh was told from the lowest of its triangles' own corners, which a
  weld may leave a step over the corner as welded, and a level of eight kilometres of bands
  was refused; it is told from the corners as welded.
- `mosaic`: over a level with buildings a road built in play left its cells unlaid ("the
  level numbers a cell of the ground's past its roads'") wherever a junction's cells were
  numbered before a building's; a building's cell counts among those laid with the roads'.
- `mosaic`: a road off the ground ending on the ground where no road meets it (a bridge from
  grass to grass) led nowhere; its end leads onto the ground now, and a way between two
  neighbouring cells meets the ground at both its heads.
- `navigation`: over a level whose roads' cells lie over the ground's, a route from a place
  was priced onto a storey and off it by the middle of the head's cell, so a walker beside a
  bridge in a big cell went round it; it is priced by the head.
- `mosaic`: over a level whose roads lie as bands the sky showed in pinholes where two of a
  road's surfaces met a hair apart; a floor lies under them now, a quarter of a metre down.
- `buildings`: seen from outside by a window, a room showed no wall beside it where the eye
  stood within the house's length: the neighbour's outer wall, or the open, in its place.

**Changed**
- Breaking, `board/ground`: a `Patcher` takes a tile's lines from afar too (`PatchLines`).
- Breaking, `mosaic/site`: `Rules` is 17 and a building's cells take the number 17, the
  ground's 18 and the sea's 19 in a level's `geography` tables; a level baked before is
  refused and baked anew.
- Breaking, `board`: `Write.Retell` and `grid.Mapped.Retell` take the storeys beside the
  cells; `bridges.Resources` and `underground.Resources` keep the kind a level lays its
  storeys as (`Storeys`). Over a board of a map's own cells the bridges' and the
  underground's own tools are not bound: the roads' lay them.
- `mosaic/site.Rules` is 16: footway lines sharing a point where one of them bends meet
  there, the bend kept sharp, and a footway's end is told the footway it meets. A level whose
  tiles keep a board laid by the rules before is refused and baked anew.
- `buildings`: at L3 a building is the same solid with the door and the windows of its room
  painted on it, no room drawn behind them and no leaf, where it was drawn as at L2; a house
  an uncovered entity stands in stays whole. Painted, there and at the strategic scale, the
  windows of a room are lit from dusk as its lamp burns, where a share of them were by chance.
- Breaking, `light`: a lamp shines where its light falls at L3 or finer through a camera and
  casts shadows to L2, picked for each of the world's cameras (`render.Lights.Seen`), where a
  lamp reaching under a quarter of the lamp grid's cell was left out and the
  `Config.LampShadows` lamps nearest the camera cast: `Config.LampShadows` and
  `Settings.LampShadows` are switches, the command `LampShadows{On}`. A thing casts its own
  shape to L2 and a patch beyond (`world.Lighting.Casting`).
- Breaking, `world`: the bodies' reach is the feature `world.BodiesFeature`, set by `Coarsen`
  and `FollowBudget` and turned by `Plugin.Detail`, its settings in `Settings.Features`.
- Breaking: `outline.Outline.Kind` is an `outline.Kind`, a number the register gives the name
  (`Register.Named`, `Read.Name` the name again), where it was the name itself; `Register.Lay`
  panics for one it did not give. `Read.ChangedOver` counts the changes under a box.
- `light`: a lamp burning in the open lights nothing under a shelter and no room of
  `buildings`, where the lamps burning under a shelter alone do: a street lamp shines through
  no wall. `render.Frame.LitUnder` replaces `Illumination.Sheltered`.
- `render`: the frame's image `Shelters` is `Lights`, the picture's lamps over the shelters'
  rows; the uniforms `LampCount` and `Lamp0At`..`Lamp7Color` are gone, `LampGrid` in their
  place (`lampLightAt` reads as before).
- `buildings`: a wall another building stands against takes no windows, outside, from inside
  its room and for the sun getting in; far off, at the strategic scale, a building keeps its
  windows and its door, painted flat, a pixel spanning a window taking the wall's share of
  glass.

**Removed**
- `light.Plugin.WithShadowPolicy`, `light.ShadowPolicy`, `render.ShadowPolicy`,
  `render.Lights.LampShadows` and `Policy`.
- `world.BodiesLever`, `Plugin.Bodies`, the commands `Bodies` and `AdaptBodies`,
  `Write.SetBodies` and `AdaptBodies`, `Settings.BodiesShort`, `BodiesPulled`, `StillBodies`.

**Improved**
- `forest`: an outline laid or lifted asks only the trees of the sectors it lies in whether
  they still stand, and has the far trees planted anew in those sectors alone, where every
  tree and every sector was.
- `world`: a socket is asked what lies before it only as the outlines of the sectors round it
  change, where every socket was as any outline did, and a kind fitting or barring it is a bit
  read, not a name looked up: with 4096 doors, a step in which one outline is laid and one
  lifted took 4.8 ms and takes 0.25 ms (`Benchmark_Outlines_Sockets`).
- `buildings`: the walls' plaster and stone read their grain from an image where a noise was
  worked out for every pixel; before a house, from a walker's eye, a frame at 1440p took 32 ms
  on an integrated GPU and takes 25 ms.

## v0.30.0 — 2026-12-08

What stands in the world for good lies in it by its outline, asked of the world.

**Added**
- **What stands in the world for good, by its outline** (`world`, the new `world/outline`): a
  plugin lays an `outline.Outline` (a ring, a layer, a kind it named with `Register.Kind`, an
  owner) in the world's register (`world.Write.Outlines`: `Lay`, `Lift`); anyone asks what lies
  at a place (`world.Read.Outlines`: `At`) or what a ring would lie over (`Meeting`), whether
  its entity stands there or is folded away, and reads `Changed(sector)` to know when a
  sector's changed. The outlines are kept by the world's sectors and worked out of what each
  plugin keeps, laid again after a load. `outline.Band` is the ring round a line;
  `world.Read.LevelOver` the level of what stands for good over a box, an outline's among them.
- `roads`: a network's roads lie in the world by their outlines (`roads.Outline`); a plan tells
  the kinds of what its road would lie over (`site.Estimate.Over`), the word `roads.Over(kind)`
  letting a rule refuse it or price it.
- `buildings`: a building standing lies in the world by its walls' outline
  (`buildings.Outline`).

**Changed**
- `forest`: a tree grows where nothing lies by its outline within half its crown, near and far
  off, and a tree standing goes as something comes to lie there: the forest has a pass of its
  own now (`Plugin.RunPlan`), which a game runs after the board's.

## v0.29.0 — 2026-12-08

Roads as a network of lines over boards of squares and hexes too.

**Added**
- **Roads as a network over a board of squares or hexes** (`roads`): with `Config.Table` (what
  lies across each kind of road), `Config.Roads` (the level's own, lines in metres; `roads.Lines`
  reads both from a YAML file) and `Config.Cells` (the kind of cell each is walked as), roads lie
  as lines of their own, drawn as bands over the tiles with their junctions and roundabouts
  (`roads.Look`, `Plugin.WithLook`), and are built and razed as over a mosaic. The cells a
  road's line runs through carry its way, wholly faded: walked at the road's pace, drawn by the
  roads alone. Roads laid cell by cell stay as they were, on a board given no table.
- `examples/board/streets-square`, `examples/board/streets-hex`: the two boards with a street, a
  road, a track, a crossing and a roundabout, built on and razed.

## v0.28.0 — 2026-12-08

A map's ground laid as a mosaic of cells, baked ahead, drawn and played on, and its roads a
network of their own over it, built and razed as a game runs.

**Added**
- **Roads built and razed as a game runs** (`roads`), over a level that lays its roads as bands.
  Shift+R takes a road of one of the level's kinds in hand (`Config.Kinds`, `Kind`): its start
  and its end are clicked, then the points it bends through, and OK or Enter (`Done`) asks about
  it, with its length, the earth it moves and its price. Shift+X takes the raze tool (`RazeTool`,
  `Raze`, the moment `Razed`) to the road between two meetings. The road in hand is drawn as a
  band, green where it may lie and yellow where it may not; its ground is baked beside the game
  (`Config.Baking`) and drawn once it is built (`Plugin.WithPatcher`), and units find their ways
  along it from then on. What was built and razed is saved with the game (`Resources.Edits`). The
  windows are `Plugin.Kinds`, `Bending`, `Window` and `RazeWindow`.
- **Roads laid as bands** (`mosaic`): a level whose manifest says `mosaic: {roads: bands}` lays
  its roads over the ground, whose cells stay whole under them: level across and evened along,
  on a bank or in a cutting, the lanes lined, a bridge on piers, a tunnel where the ground covers
  it. They have cells of their own: a unit walks a road at its pace, leaves it where no bank or
  kerb higher than a step stands in the way, and goes over its bridges and through its tunnels.
- **A map's ground laid as a mosaic** (`mosaic`, `mosaic/site`): a map maker lays a level's roads,
  junctions, roundabouts, pavements, crossings, steps, squares and car parks as cells whose edges
  lie on the map's lines (`Map.Lay`), counts them (`CensusOf`) and bakes the ground once into the
  level's tiles (`Bake`): the cells a game plays on and the meshes it draws at each level of
  detail, with the covers a map maker tells (`Baking.Cover`), streams and channels
  (`Baking.Water`), the coast, cliffs, bridges and tunnels, and the lines of roads and water for
  the map seen from afar. `BakeArea` bakes an area anew where the rules moved its heights alone.
- `roads/site`: a level's roads as a network in metres (`NewNetwork`): each road's cross-section
  by the level's table and its own tags, the junctions and roundabouts they meet in, and the
  pavements, crossings, steps, squares and car parks the map draws.
- **A board of a map's own cells** (`board/grid`'s `DefaultGrids.Mosaic` and `Mapped`): cells of
  any shape, each with neighbours of its own, 32 at the most, and the storeys over and under it.
  A level's `geography:` names the kind of cell each of the map's is (`board`, `surfaces`), and
  its rows name a cell by a place in it, in metres.
- `navigation`: over such a board a unit walks along the lines of its roads and pavements, into
  each cell from where it stands, and stops at the place it was told; the long routes are climbed
  through a hierarchy as over a lattice, what they need worked out off the tick and kept in the
  `Cache`.
- `topography`: over such a board the ground is the level's own meshes, read as a camera first
  sees them, in the looks a lattice has: the grain (`painter.Detail.Metres`), the shading, the
  sea's shallows, running water, the grid. From afar the roads and the water are a map's lines
  (`Plugin.WithLines`); what lies under the ground is lit by a roof the game says
  (`Config.Under`).
- `bridges`, `underground`: over such a board a level's row `{kind, storeys: true}` makes the
  map's bridges or tunnels of that kind, a tunnel drawn from inside as a lattice's is, in the
  light of `underground.Roof`.
- `board/mapfile`: what a level's tiles keep of all this (its README.md), a feature's `Kind` by
  its tags, the land within the coastlines (`Land`) and how deep the sea lies (`Sea`).
- `forest`: far off a forest is its trees, drawn on the GPU as cards of their bodies, where no
  sheet of the world stands in for them (`NewPluginWith`, `Config`, `Far`, `Plugin.WithAir`); a
  stand plants by the hectare (`Stand.PerHectare`).
- `telemetry`: the panel's basics tell the level of detail the first camera draws what it looks
  at in, and the pixels a world unit spans there.
- `board`: `Level.Join` takes the entities and units of a file a map maker writes beside a game's
  own level.
- For a plugin: `control.ToolHeld` (a binding firing every tick its tool is held),
  `topography.Write.Patch` and `board.Write.Retell` (a level's ground and cells told anew as a
  game runs), `world.Read.FieldParts` and `Unfolded`, `board.BoardRead.DecksAt`,
  `atmosphere.Plugin.OverRelief`, `camera.Reaching`, `render.Vertices`.
- `examples/board/streets`: rolling ground and six kinds of road lying on it as bands, a bridge
  over a valley, a tunnel through a hill, roundabouts, a fork, hairpins and a street under a
  bridge; walkers sent over them, roads built and razed (`make demo-board-streets`).

**Fixed**
- `navigation`: a route climbed through a hierarchy told some of its steps on upper storeys.
- `world`: over high ground a camera with an eye held its picture a level of detail or more too
  coarse, and no forest unfolded before it.

**Changed**
- Breaking: a game saved before is refused, in words naming the component and the field that
  differ: goke's saves carry each component's layout.
- Breaking: `board/grid.Grid` is what every grid answers: a cell's neighbours one by one
  (`Degree`, `Toward`, `Back`, `StepOf`, `Portal`) and the walk between two (`PassageWidth`,
  `Through`, `Into`). What squares and hexes alone answer (`Opposite`, `Offset`, `Step`, `Corner`,
  `Flanks`, `DiagonalNeighbors`, `At`, `Coords`) is `grid.Lattice`'s, found by `grid.LatticeOf` or
  `BoardRead.Lattice`. `grid.Nearest` takes the cell it starts from; `Direction`, `Exit`, `Rim`,
  `Straight` and `ground.RoadFits` take a lattice.
- Breaking: `cell.Links` is 32 bits, bit i the way out to a cell's i-th neighbour.
- Breaking: `mosaic.Map.Roads` is a network of `roads/site`; `Section`, `Road` and `Junction` are
  gone.
- `board/mapfile`: a level's roads are its roadways and pedestrian streets: a pavement, a crossing
  and steps cut, join and meet none, and two lines are joined only of the same tags. `Cut` gives
  every road and square to the overview, whatever `Cutting.Overview` says.
- `navigation`: a party's routes are read off its field on a board of up to `1<<19` cells,
  `1<<18` before.
- `examples/look/ground` is eight kilometres a side, its level baked ahead into the user's cache
  (`make level-look-ground`).
- goke v3.7.0, mosaic v0.2.0.

**Removed**
- `mosaic`'s plugin (`Plugin`, `NewPlugin`, `Config`, `Look`, `Read`): a game plays and draws a
  mosaic's level through the board and the topography, from what `mosaic.Bake` keeps in its tiles.

**Improved**
- `world`: a camera from above asks of the sectors within its reach alone: a refresh over 40 200
  sectors took 3.1 ms and takes 0.05. The aggregates' step passes by the fields nothing can come
  of.
- `board`: a level's areas are laid onto the cells a row at a time: over millions of cells a
  second, minutes before.

## v0.27.0 — 2026-11-22

**Added**
- A river of a level's `geography:` is as wide as its line's `width` tag says, metres: one
  number for the line, or one a point between semicolons, even from point to point. The
  table's width is what a line without the tag takes, and no longer required.

## v0.26.0 — 2026-11-22

**Added**
- A level's `geography:` lays a highway's line tagged `bridge`, `tunnel` or `ford` as the
  entity its tables `bridges`, `tunnels` and `fords` name, the roads led onto it, and a point
  tagged `ford` as a ford of its river: a map in files crosses its rivers and hills as a
  level's own rows and `{onto}` do.

**Fixed**
- A height asked of a map's image on a pixel is the pixel's own, and a square board takes the
  map's heights at its cells' corners: ground level in the image is level on the board.

## v0.25.0 — 2026-11-22

**Added**
- `mosaic`: a ground laid as a mosaic of cells round points (github.com/kjkrol/mosaic): hills
  as fine as their shape asks and roads whose lines the cells' edges lie on, drawn sector by
  sector at the tolerance its level has (`Config.Tolerances`); `examples/look/ground`.
- `board/mapfile`: a map kept in files, in metres: a manifest, the ground's heights as a 16-bit
  image and what lies on it as GeoJSON with OpenStreetMap's tag names (`README.md` there is the
  format). `mapfile.Cut` writes one as tiles of two tiers, the map as it is and an overview,
  which `mapfile.Load` reads alike.
- A level's `geography:` lays a square or hex board by such a map: its heights as the relief,
  its lines tagged highway and waterway as roads and rivers, its areas as kinds of cells.

**Changed**
- **A hex board keeps to a rectangle.** Every other row lies half a cell east of the one over
  it, where each row lay half a cell east of the last and the board was a parallelogram.
  `Coords` and `At` are a cell's column and row; a level's `[x, y]` and its drawing's rows mean
  them, so a hex level is drawn with every other row indented, and a line down a column no
  longer leans. The cells beside the board fill the rectangle where a row begins or ends half
  a cell in and between the first and last rows' points (its hem): drawn as the board's cell
  beside them, their ground from the corners they share with it, no cells of the board's. A
  cell's id stays axial, and `Offset(i)` a direction's axial step: on a hex
  board it is no difference of `Coords`. A game sizes its world √3·size·(columns + ½) by
  size·(1.5·(rows − 1) + 2).
- A hex grid wraps along y only with an even number of rows.

**Removed**
- A save of a game on a hex board made before this does not load: its cells and its relief are
  laid out otherwise. A hex relief saved a level a cell, as before the corners were kept, is no
  longer read.
- The navigation's cache of hierarchies from before this is built anew.

## v0.24.1 — 2026-11-20

**Added**
- `cell.Floor.Walls`: how thick a standing room's walls are, standing inside its cells' edges;
  the buildings give a house's room their `Spec.Wall`.

**Fixed**
- A body walking into a house's wall is stopped at its face: from outside it walked into the
  wall and was thrown back half a metre again and again, from inside it stood in the wall as
  deep as the wall was thick.
- A house's door lets a body through as wide as it is drawn, where it let one half a metre
  wider; a body brushing a jamb slides past it.

## v0.24.0 — 2026-11-20

**Added**
- `cameras.Config.Walls`: what stands on the ground holding a camera's eye and stopping its
  cursor while the stick's foot passes it (the buildings); `cameras.Cages`, one cage of several;
  `cameras.Opens`, a cage letting a camera into what it opens before it as it is fastened.
- `buildings.Read`, the buildings as the cameras' walls: their parts hold the eye and stop the
  cursor, a house's room lets them in within its walls, under its ceiling and by its door.
- `buildings.OpenRooms` and `OpenRoomsBehind` (`Settings.Shut`, `ShutBehind`, switches under
  Game): whether a house a unit stands in opens round its room before the tactical view and behind
  a unit, letting the cursor and the eye in; never before a camera inside a unit.
- `buildings.Spec.Wall`: how thick the walls of a house with a room are, a twelfth of a storey
  unless the kind says; its door and windows open through them, their reveals and its threshold
  drawn.
- `buildings.Spec.Washes` (`buildings.Wash`): the colours a kind's buildings are washed in, each
  for its share of them, picked by where a building stands.
- `buildings.Spec.Stone`: the stone a kind's plinths under their storeys, their corners and the
  frames of their doors and windows are dressed in, courses on a plinth however tall the slope
  makes it.
- The buildings' walls are rendered in lime: blotches, a grain faded far off, damp over the foot.
- An eye in a house's room sees it from inside: its four walls and its ceiling, the world by its
  windows and its door.
- The buildings demo has the perspective and V: behind the hero and in him, into a house.

**Fixed**
- The arm behind a unit finds the first solid thing exactly and stands short of it, where it
  stepped a quarter of a cell and stood a step out at least: under the low roof of Madeira's
  tunnels the eye stood in the rock.
- `plugins/buildings`: a window nearer a house's door than half the pier between windows is left
  out, where one could stand a hair's breadth from the door.

**Changed**
- Behind a unit the arm leans flatter under a low roof over it (a tunnel, a room), eased back as
  the way clears; a wall under the open sky only shortens it.
- A house a unit stands in opens by the buildings' own switches, no longer by the world's
  `GiveWay` and `GiveWayRiding`: before the tactical view and behind a unit from the start (behind
  a unit it stood whole), never before a camera inside one. Open, it is cut away: the walls it
  shows the camera stand low where they stood, open at its door, the others as high as the
  room, no roof, the sections in the walls' colour, where its walls and roof gave way over the
  room whole; shut, it stands whole, giving way to none.
- Where a game hands the cameras its buildings, a click on a house aims at the house, where it
  aimed at the ground behind it.

## v0.23.0 — 2026-11-19

**Added**
- `world.Box`, a part of a body: a block along its line, `Wide` across it level and `Tip` the
  other way; a pier, a crate, a wagon's bed.
- `world.Paint.Shines`: a paint drawn no darker than its colours whatever the light, a body whole,
  its cards and its picture from above alike (its glow photographed apart and laid over it,
  `Bodied.Glow`): a lantern's glass.
- `world.Body.Stretched`: a body standing as tall as its entity, its heights shares of it: a pier
  from its footing to its deck.
- The light demo's lantern (its glass shining) and tower, the roads demo's piers and the
  navigation demos' wagons are bodies.

**Fixed**
- `plugins/underground`: a chamber is drawn walled as it stops a body: its side stands round the
  doorway of a tunnel coming in, where it stood open whole and the world outside showed round
  the tunnel's end, and a tunnel running past it opens none.
- `plugins/underground`: the courses of the tunnels seen from above and the units in them lie as
  deep as they do, where they lay on the ground over them and a tunnel going down under a hill
  looked as though it climbed it.
- `plugins/underground`: a chamber's row of lamps hangs over its middle whatever its height, where
  a tall one could have none.

**Changed**
- `world.Body.Check` measures a part across and deep by how far it reaches, so a cylinder lying
  along the level may run to the body's edge.
- A cone darkens towards its end only as far as it rises: one lying along the level darkens no
  end.
- `bridges`: a pier is headed along its bridge (`world.Velocity`), so its body stands square to the
  deck.
- The mine demo's cave is 7 m high.

## v0.22.1 — 2026-11-19

**Fixed**
- `plugins/navigation`: a hierarchy kept in the cache (`navigation.Cache`) and cut while it was
  being built anew no longer loads as one that never stood, panicking the next run in the
  labelling; a file so cut by an older run is built anew (hpastar v1.6.1).

## v0.22.0 — 2026-11-19

**Added**
- `plugins/underground`: tunnels and chambers dug under the ground by one set of rules
  (`underground/site`: `Plan` a tunnel from head to head through the cells it turns at, its
  floor from one head's ground to the other's, its roof `Rules.Cover` under the ground, no
  steeper than `Rules.Grade`; `Room` a chamber under a rectangle of cells), whoever digs them: a
  level's file (`{kind: tunnel, from, to, via}`, `{kind: cave, from, to, depth}`,
  `Write.Spawn`), a player with the tunnel in hand (Shift+T: `Tool`, `Aim`, `Mark`, `Dig`,
  `Cancel`, `Window`, `Reason`, the heads levelled by `WithShaper`). A structure is entities a
  cell under a `world.Whole`, its kinds a game's (`Types.Define`, `Types.Chamber`, `Figure`), a
  mouth square to its tunnel (one out across its head's corner, or turning in its first cell,
  is refused; `site.Square` leads the tool's slanting line out across the edges and two cells
  on) and framed by a jamb either side and a lintel
  running in as far as the tube shows through the ground cut over it, the way in open, a turn
  drawn in pieces along a curve, each meeting the next on the plane between them (a kink of
  45° or 90° in the cell's middle before), its course from above following the curve, the
  ground beside a corner a tunnel crosses closing
  over it too (`site.Rules.Width`), drawn in its kind's look (`Spec.Look`, `underground.Look`:
  its walls', floor's, roof's and frame's colours, rough rock, timber sets round it, a road's
  lines; the zero a road's tunnel, concrete and asphalt with its lines);
  a unit walks in at a mouth and through, no taller than the room, and a body in the room
  meets its walls (the board's field: either side of a tunnel, a turn closed outside, round a
  chamber but for the door of a tunnel coming in); a camera riding it (V) stays
  under the roof; inside it is drawn as a tube with its own lamps, lit by none of the sun, and
  is a room of the interiors plugin, whoever walks in it lit as it is drawn; from above its
  course and the units in it are marks over the world (`Courses`, a switch under Game). The
  roads demo has an old tunnel under its hill, the roads and the topography demos the tool.
- **A cell has levels**: its ground and up to three storeys (`cell.Levels`), each a `cell.Floor`
  raised over the cell or sunk under it (a negative `Height`, the room `Clear` over it), naming
  its `Storey`; `cell.Built` holds the storeys past the first in `More` (`Built.On`,
  `Built.Storey`, `Built.Levelled`, `Floor.Level`, `Floor.Sunk`), so a tunnel runs under a road
  and a bridge over a tunnel on one cell. `BoardRead.ReachesOn`; `navigation.On` names a goal's
  level past `OnDeck`.
- **A room on the board**: a floor with its room `Clear` over it, dug under the ground or
  `Standing` on it at any height (`cell.Floor.Room`, `Floor.Dug`), walled round its whole cells
  but where its `Links` lead, on into its storey or out by its `Door` (`cell.Gap`, a width and a
  height): a unit and a route go in by the door alone, no taller than the door and no wider. The
  ground under a standing room is shut and its foundation solid, the topography cuts the ground
  rising into it and frees the cameras' cage inside it (`BoardRead.Rooms`, `Dug`, `Housed`).
- `plugins/interiors`: the rooms of the board's cells, a room's handle marked `Room`; whoever
  stands in a room carries `Inside`, the rules told once as one comes in and goes out
  (`Entered`, `Left`), and is `light.Sheltered` under its handle's shelter.
- **Light under a roof, worked out on the GPU**: a `light.Shelter` (a knob of a room's handle:
  its openings, its shares of the sky's light and of the sun's thrown round, its lamp, burning
  from dusk or by day too) is laid in the frame's `Shelters` image (`render.Shelter`,
  `Lights.Shelters`), and a thing drawn under one (`Shadowing.Shelter`, `Illumination.Shelter`,
  `render.Sprites.Shelter`) is lit pixel by pixel: the sun where the way to it leaves by an
  opening, the sky's share, the lamp, no shade of the open air and no shadow cast (the WGSL
  library's `shelteredLight`; the topography's billboards and lying things a pixel at a time,
  the bodies a part at a time). A frame hands its programs nine images.
- **A house a unit walks into**: a building whose line gives a door (`buildings.Row.Door`,
  `door: [x, y]`), of a kind with one (`Spec.Door`), stands square to the board on whole cells,
  its room over them (`buildings.RoomStorey`), the floor level at the ground in the middle of the
  door, dug into the slope uphill and on its plinth downhill, its storeys counted from it. Near,
  the buildings are drawn among the figures and give way to the uncovered as the world's
  switches say (`world.Write.GivesWay`, `Read.GivesWayDrawn`, `Read.Uncovered`); a room an
  uncovered unit stands in is bared whole, its floor, its far walls and what stands in it seen,
  the door and the windows of its storey open, the sun falling in by them as it moves round and
  its lamp lit at dusk (`Plugin.WithRooms`).
- `cameras.Plugin.Bindings`: the views' keys beside keys of a game's own, for a game walking
  its unit on the keys that scroll the camera.
- `world.Unseen`: a kind none of the world's looks draw, its plugin drawing it by a source of
  its own.
- **The wind blows in gusts**: bands lying across the wind and carried along by it, 16 m of life
  wide and four to six times as long, some three widths apart, at the size a world's figures are
  drawn at (`air.GustWide`, `air.GustBand(scale)`, `air.Weather.Gusts`; 64 world units wide in a
  world without a scale). `air.Weather.Gust` is how hard they blow over a point, `gustAt` the
  same in WGSL, thrown by whole numbers so Go and every GPU agree; `windLean` and
  `windLeanUnder` lean what sways there. The bands are anchored to the world and each turns
  about its own middle as the wind veers, so a wander of the wind swings nothing.
- `forest.Spec.Sway` and `world.Slot.Swaying`: a kind's look says how much its entity bends in
  the wind where no effect has turned its `render.Appearance.Sway`. A tree's top leans with
  the gusts, a little in the steady wind and its whole lean as a band goes over it, rocking,
  each tree to its own beat.
- **A kind may be a body** in place of a drawn sprite (`world.Body`: its `Part`s, the shapes
  `Spheroid` and `Cone`, in its `Paint`s; `world.Atlas.AddBody`, `Slot.Above`). A view in relief
  stands it whole out to the level the bodies reach, each part met in the pixel, lying as deep
  as it is met, and as a card of itself beyond, down to L3: the body photographed on the GPU
  from eight sides and from above with the ways out of it, so a card shows the side the camera
  sees, leaning back with a camera that looks down steeper than it was photographed from, as
  tall on the screen as the body, or the top held to a camera looking down more steeply still
  (`world.Bodied.Card`), and is lit by the frame's light as the body whole is. A view from
  above draws it photographed from above, turned as it stands, and its sprite from the side is
  a photograph of it too. A look stands the bodies through `world.BodyLook`, calling the WGSL
  of their shapes the world registers with `render`, as the topography's does.
- The bodies' reach is a setting, the close scale, L2 or L3 (`world.Bodies`,
  `world.Read.BodiesReach`, under Graphics on the settings screen), and a lever of the cameras'
  frame budget (`world.Plugin.Bodies` in `cameras.Config.Levers`, `world.AdaptBodies`): drawn in
  a level as the rate falls under the budget, let out again as it stays over, a try that cost
  the budget waited out a minute and twice as long after each (`world.BodiesLever`).
- `forest.Spec.Parts`, in the paints `forest.Leaves` and `forest.Wood`, gives a kind of tree its
  body, and `forest.Colours.Bears` what dots its leaves, blossom or fruit.
- **What gives way shows what it covers**, worked out on the GPU: what is uncovered is drawn
  before the cutouts, a disc round each thing, into a depth of its own (`render.Uncovered`,
  `Frame.DrawUncovered`, `Target.Uncovered` and `UncoveredIn`), and what gives way is left out
  in part where it lies nearer, a soft patch of pixels round the thing, so that shows through
  whatever number of pieces cover it (the WGSL library's `uncoveredOpen`, `uncoveredAt` and
  `givesWayAt`, for any `Direct`). `render.Sprites` does both from above (`Uncover`,
  `GiveWay`); the topography's billboards, the bodies' cards, the bodies whole and what lies
  do in relief, through an eye too, and open nothing for what the ground hides. A kind's look
  says either on the world's atlas (`world.Slot.Uncovered`, `Slot.GivesWay`), laid by a look
  that draws them so (`world.UncoveringLook`, `Uncovers` and `GivesWay`). Before which
  cameras is the world's to set, two switches under Game saved with the game: in the tactical
  view, a camera loose over the world or centred on a unit, unless `world.GiveWay{On: false}`
  says not; riding a unit, behind it or inside it, only where `world.GiveWayRiding{On: true}`
  says (`Settings.Covers`, `Settings.GivesWayRiding`, `Read.GivesWay`).
- `render.Atlas.AddShot`: a sprite drawn on the GPU into its place on the sheet, before the
  sheet is first read.
- A fragment writing a depth no nearer than its triangle's may say so
  (`@early_depth_test(less_equal)`): on Vulkan the depth is tested before the fragment runs,
  and the other backends are handed the shader without the word.
- `cmd/gramap` takes a map's roads, tunnels, bridges and buildings from OpenStreetMap (`roads:
  {source: osm, classes: [...]}`, asked of the Overpass API once and kept beside the tiles; ©
  OpenStreetMap contributors, ODbL): the roads thinned to lines and cut into legs at their
  junctions, each planned along its trace by `roads/site`'s planner, bridged where
  OpenStreetMap has a bridge or water lies, levelled a batch at a time, a leg the ground refuses
  tried in halves; the tunnels dug by `underground/site`'s rules (`tunnels: {clear, cover,
  width, grade, longest, reshape}`), led out of each head across an edge and two cells on
  before it slants (a mouth's first cell runs straight), a head cut into the ground and a headwall raised over its mouth;
  the settlements' cells where OpenStreetMap has `least` buildings or more (`settlements:
  {source: osm, least}`). Madeira in relief is its real network: 4709 cells of road (1089
  before), 50 bridges, 25 tunnels a road runs into at either head, some 4300 built cells; 308
  short stretches too steep for a road of 10° are left out, 82 tunnels the ground does not
  let lie stay roads and 7 dug ones no road could be laid to are left out. A flat map plans
  its roads along the recipe's routes as before, cell for cell.
- `cmd/gramap` draws the land as the land cover says (`cover: {source: corine, kinds, sites}`:
  CORINE Land Cover 2018 and the Natura 2000 sites, © European Union, Copernicus Land
  Monitoring Service, EEA; asked of the agency's services once and kept beside the tiles): a
  kind of cell for the classes the recipe names, another within a site, by the middle of the
  cell; rock is what the cover leaves steep. A field lies over the cells of several kinds
  (`fields: [{cells: [a, b], ...}]`). Madeira in relief: laurisilva within its Natura 2000 site
  (11 191 cells of a hectare), woodland (18 122), pinewood (3 082), heath (12 745) and farmland
  (9 832) where the forest laid by noise was (19 329); a flat map keeps the noise.
- Madeira's demo plants fifteen kinds of trees and plants by the land cover and the height of
  the ground: the til, the laurel, the vinhático, the barbusano and the faia of the laurisilva,
  the tree heather and the Madeira cedar of the heights, the maritime pine, the eucalyptus, the
  acacia and the chestnut, bananas and vines on the terraces, and palms and dragon trees beside
  the houses of the coast.
- `forest.Types.Entry` is a tree for a game's own rule to stand where no forest plants it; a
  tree taller than wide is drawn on a finer sprite, up to four times.
- The topography cuts the ground over the mouth of a floor sunk under it and frees the cameras'
  cage in the room over such a floor (`Read.Free`).
- `plugins/buildings`: buildings as solids, each as long, as wide and as high as its line of a
  level's file says (`{kind, mid, size, turn, floors}`, `Write.Spawn`) or a game's own code
  (`Write.Stand`): walls on a rectangle turned any way and a roof over them (`Flat`, `Gable`,
  `Hip`, `Pyramid`), a kind's `Spec` its storey, its colours, its windows' bay and its `Part`s
  (a tower, a room on the roof). The plugin draws them itself at every level, in the frame's
  light, the relief's shade and the air's haze where the ground is hazed (`WithAir`): whole at the
  close and standard scales, bodies without windows at the strategic one, windows lit at dusk, each
  layer of a camera's picture drawing the sectors it shows; no sheet holds them, and they are saved
  with the game (`Resources`). A building is an entity where its settlement's sector unfolds
  (`Raise`, a command a settlement gives itself under `world.Unfold`), standing for good, turned,
  its shadow baked, gone as the sector folds (`BuildingRole`).
- `world.Stand`: the rectangle a thing standing turned covers on the ground; the light bakes
  its shadow over it. `world.SpawnPartIn` and `Read.Unfolding`: a plugin gives, in an
  aggregate's name, the parts of the stretch an `Unfold` told of.
- `camera.Inner` and `Transform.Shows`: the window a later layer of a picture covers, and
  whether a box may show through a camera's layer, for a source drawing by sectors.
- `render.Instances`: an instanced mesh's instances kept on the GPU (`NewInstances`,
  `PackInstances` by groups, `DrawMeshOptions.Kept` and `Spans`, `JoinSpan`), drawn in ranges
  with nothing sent a frame.
- `board.Level.Kind`: the kind a level lays a cell as and whether a way crosses it, for what a
  game stands by its board in the Spawn section, where the board has no cells yet.
- The sea over ground lower than its level is a surface of its own at that level
  (`painter.Sea`, `topography.Plugin.WithSea`): its water hides its bed the more the deeper it
  lies (`Clear`) and turns to the colour of its shallows where it is shallow (`Shallows`,
  `Shoal`); the cameras' cage keeps an eye over the water (`Read.Free`).
- `cmd/gramap` sinks the sea's bed (`bed: {zoom, deepest}`): as deep as the Terrain Tiles tell
  at a zoom that has the sea's depths (the fine ones have none), whole metres and `deepest` at
  most, running even from the shore to there where the coarser tiles tell land under the sea.
  Madeira in relief has its bed down to 100 m: narrow off its south coast, a shelf off its
  north.
- Madeira's demo stands its settlements as buildings, a cottage, a town's house or a chapel a
  built cell with no road or river across it, solids at every distance with their windows lit
  at dusk (4300 of them; houses were sprites in the sheet), and its sea lies over its bed, its
  shallows turquoise.
- `plugin/parallel`: the pool of goroutines a game shares, public (it was `internal/parallel`):
  `plugin.Installer.Pool()` handed out a type no module outside gram could name, so none could
  keep the pool in a plugin of its own or write an installer (a tool laying a map on a board, a
  plugin's tests).
- `examples/board/buildings` (`make demo-board-buildings`): a village street on a slope under a
  circling sun, buildings of a map's lines and one of the game's own code, every roof and a
  tower, whole and lit at dusk near, bodies alone and no longer entities with the camera drawn
  out; the hero walks in by a house's door onto its level floor, the house giving way over its
  room, the sun falling in by the windows.
- `examples/board/mine` (`make demo-board-mine`): a mine in a hillock, a timbered shaft from its
  mouth at the hill's foot down under the plain into a cave beneath the hilltop; a miner walks
  in on WSAD, V rides him through it.

**Fixed**
- A cloud's edge showed the squares of the coarse image the clouds are worked out in, four to
  eight pixels a side and more in a picture's outer layers, most where a low cloud met a slope
  or passed something standing: a pixel of the screen lay as deep as its own coarse pixel
  alone, so one with no cloud of its own lay nowhere and cut its neighbour's blurred edge off
  along its side. It lies as deep as the nearest of the coarse pixels its blur draws on, and
  the edge fades.
- A board wider than 512 cells had no water at all, neither waves nor a river running, at any
  distance: its water's layers, twice the board across, did not fit the painter's sheet at
  the albedo's four pixels a cell. They are painted at fewer where the board is wide, two at
  the least; Madeira's 640 cells get theirs at three.
- A key let go in another window (the Alt of Alt+Tab, the Shift of a screenshot's shortcut)
  is let go in the game as its window loses the keyboard: gogpu's keyboard state kept it
  down, every key after it read as a chord, and no plain shortcut answered.
- A floor climbing from piece to piece is a ramp to whoever walks it: its surface runs evenly
  from a piece's middle to the next one's and to the ground at its ends
  (`Footing().Surface`), a unit at a piece's low edge stands on it (`LevelFor`,
  `BoardRead.FloorDip`), and a route takes a floor running on, and steps onto it and off it
  at its ends, whatever it climbs a cell. A tunnel climbing more a cell than a walker's step
  was no way to a route: Madeira's walkers went round over the hill.
- A step on a floor of a kind that is not `Graded` is paced by the floors' own slope, not by
  the ground's under it (`board.Read.Pace`, and the pace a unit walks at); a slantwise step on
  a deck is priced as the deck's, not as one across the bare ground beside a way
  (`routes.golden` changes in that one step).
- Ground nobody enters, of no height of its own, stops nobody on a bridge over it: it stands
  no higher than the underside of the lowest deck over its cell.
- A way led onto a bridge, a ford or a tunnel (`{onto: [x, y]}`) leaves a way running across
  that cell as it was: it ran into the way led onto it.
- A way narrower than a pixel and a half of the ground's sheet is painted that wide: a road
  slanting across a big board's cells was a row of dots from close by.
- On Linux the backend is gogpu's to pick again (gram #48): since v0.34.8 wgpu frees the EGL
  context it builds on a game's Wayland connection in time (gogpu/wgpu#379), so a game quits
  clean without the engine asking for Vulkan alone.
- On Metal a program whose fragment writes a depth is drawn where it has no depth buffer:
  Metal made no pipeline of it, and a minimap over a board (`board/forest-army`) panicked as
  the game started. The device draws it against a depth buffer of its own, tested always and
  never written; so are vision's cones in a world without a ground, and the sectors' view and
  the routes where a frame has no depth, which asked Metal for the same.

**Changed**
- Breaking: the world has no canopies. `world.Slot.Canopy`, `world.CanopyLook`,
  `world.ShowCanopies`, `world.Config.Canopies`, `Settings.Canopies`, `Read.Canopies` and
  `Write.ShowCanopies` are gone: a tree gives way (the forest declares it,
  `world.Slot.GivesWay`) to the kinds a game's looks declare `Uncovered`, its units, and is
  left out round one it stands before or over, in relief as from above, where the whole crown
  over any moving figure's middle was drawn at three quarters from above alone. It does so in
  the tactical view from the start, where a game set `Config.Canopies`; a game saved with
  the old setting loads with the new ones as they start.
- The wind over the ground goes in the gusts' bands: what sways on a cell leans its grain and
  lightens as a band goes over it. It was a wave with a front without end across the wind, 377
  world units from crest to crest, running 92 to 152 units a second whatever the wind blew.
  `air.Weather.Sway` leans by the gusts too, and with it a flat board's swaying tiles and a
  figure seen from above; a wind without `Gusts` leans what sways a quarter of its lean and
  rocks it.
- The sea's waves run the way the wind has blown (`U.Blown`), a quarter as fast along x in
  still air, and stand steeper under a gust, its darker patch going over the water: they ran
  along x whatever the wind. `SeaGlintAt` takes the gust.
- A billboard's instance carries how much it sways and its shader leans it: the lean was
  worked out on the CPU a billboard a frame.
- The ground's water is alive at every level short of the sheet (L5): the sea's waves, its
  swell breaking into surf by the shore and the rivers running were dropped level by level
  from L3 (`lod`'s words for the ground: L3 drops the grid alone, L4 the baked shade, the
  lamps and the mouths' glint, L5 the water). What is finer than a pixel or two is left out
  as before; as the fine waves go out of sight the long swells of the open sea come in, a
  river's ripples are drawn as wide as shows, and the surf far off is an even pale line, its
  foam torn into patches less regular than before.
- A `painter.Detail` finer than three cells across shows as its own span on the screen lets
  it: a texture laid as big as in life gives its grain near and the ground's colour far off,
  without flicker.
- A gramap recipe says how many times bigger than life its game draws the figures
  (`area: {figures}`) and gives a deck's `thickness`, a man's `figure` and a tunnel's `clear`
  in metres of life; Madeira's bridges span six cells at most (four before), the demo's rules
  with them, its deck's and its tunnel's widths and its piers by `scale.Figure`.
- A level of a cell is a `cell.Level` wherever it was "on the deck or not": `cell.Occupancy`
  (`CanEnter`, `Enter`, `Holder`, `Holders`), `BoardRead.KindAt`, `LevelFor`, `Lane`, `Fenced`,
  `Railed` and `Limits`, `driving.Keeping.MayStep`. A game's own `cell.Occupancy` or
  `driving.Keeping` takes the level in place of the bool.
- Navigation keeps four nodes a cell (two before): its dictionaries by node are twice as big,
  the routes the same (`routes.golden` unchanged). A hierarchy kept between runs
  (`navigation.Cache`) is built anew once, its file's nodes keyed anew. A game saved with a unit
  in the middle of a step loads it holding its step's cells on the ground.
- gogpu v0.54.1, wgpu v0.34.15, naga v0.22.4, gputypes v0.9.1 and gpucontext v0.32.0 (were
  v0.54.0, v0.34.6, v0.20.5, v0.8.0 and v0.31.3). naga refuses a name declared twice at module
  scope: a game's own shader (a material, a part of the sky) shares one module with the
  library, the frame's images, the samplers (`nearest`, `linear`, `wrapped`) and every other
  material registered, so its functions, structs and constants need names of their own.
- A program's SPIR-V is compiled with its indices held in range and its loops bounded, as naga
  does by default now; its image loads and buffers are left to the device, which wgpu has check
  them wherever it can. naga's MSL scopes a bounds-checked access, so the shaders index a
  parameter at run time directly again.
- On Metal the frame's commands go to the GPU every 20 render passes, a stand-in till wgpu
  mends it (gogpu/wgpu#428): its core records two command buffers a pass and its Metal queue
  gives out 64 before one is committed, so a frame of more passes froze the game.

**Removed**
- The demos of Madeira (`examples/board/topography`, `examples/board/flat`) and `cmd/gramap`,
  with all this version says of them above, live in
  [gram-madeira-square](https://github.com/kjkrol/gram-madeira-square) as `relief`, `flat` and
  its own `cmd/gramap`: the same maps, byte for byte. gram keeps the engine and
  `plugins/board/water`, which gramap drains its rivers by.

**Improved**
- Measured against v0.21.0 (`BENCHMARKS.md`, "Four levels a cell"): the navigation's ticks within
  ±3 %, a search +1.6 %, a group's field +2–7 %, the board and the world's frame unchanged.
- Madeira's demo with its buildings as solids and the water it lacked, against `main` on an
  integrated GPU (Intel UHD 620, `GRAM_VSYNC=off`, the adapter still): the start view 128 FPS
  for 161 in a window of 1024 by 768 and 75 for 90 in full screen at 1920 by 1080, Funchal
  near 139 for 148, the CPU readying its frame 2.7 ms for 5.0. The island's frame
  (`Benchmark_Frame_Topography`) is as it was at the full level and without water, the far
  levels dearer by the water they now show (`BENCHMARKS.md`).
- Measured against `main` on the libraries above (Intel UHD 620): the island's frame
  (`Benchmark_Frame_Topography`) within 1 % at every level, 43 to 67 allocations more a frame
  inside wgpu; Madeira's start view 113.5 FPS for 116.1, the CPU readying its frame 2.6 ms for
  2.2. naga's own check of every image load would take 2.4–3.3 % of the frame.
- The board's standing pass reads a cell's floors in place where a step reads them, the floor's
  fields laid widest first: 2 to 4 % faster than v0.21.0's on a board without rooms
  (`Benchmark_Board_Altitude`), where the room's fields alone made it 5 to 11 % slower.
- Madeira's trees as bodies against `main` with its drawn trees, over the island's densest
  forest on an integrated GPU (Intel UHD 620, `GRAM_VSYNC=off`, the adapter still): as cards
  131 FPS for 136 in a window of 1024 by 768 and 51 for 52–53 at 1920 by 1080; whole, where they
  fill the picture, 94–95 and 37 there, 53 for 77 zoomed in to the close scale, 43 for 60 from an
  eye among the trees. Following a frame budget between the two, the reach is drawn in within
  six seconds and stays (`BENCHMARKS.md`, "The bodies in view").

## v0.21.0 — 2026-11-10

**Added**
- `world.Slot.Canopy`: a look showing the unit standing under its entity through it, at three
  quarters, in a view from above alone; the world's setting `Canopies` (`ShowCanopies`,
  `Read.Canopies`, `Config.Canopies`), a switch under the settings' new section **Game**
  (`control.Game`). Publish asks the space what stands over every moving figure's middle, Compose
  veils the canopies among them through the `CanopyLook` seam (`Veil`), the flat look laying such
  a sprite in the frame glazed (`render.Frame.Glazed`); a camera in relief never does. The
  forest's trees are canopies; the topography and forest-army start with the setting on.
- `render.Cutout`, a pass between the opaque ground and what is seen through: a Direct asking
  `Frame.DrawCutout` draws there, tested against the depth and writing it, what it draws cut at
  half its alpha, in no order. `world.Slot.Cutout` has a kind's look drawn so where it is whole
  (`CutoutLook`, `render.Sprites.Cutout`; the topography's billboards partitioned alike), so a
  unit under a crown is hidden in a view in relief and the crowns need no order; the forest's
  trees are cutouts.
- A camera with an eye, riding or free in the perspective, sees no sheet of what stands: the
  sheet is a photograph from above, and from the side its trees hung as discs in the air (a
  terrace at the uphill trees' tops over a forest on a slope; walls tried down its sides and
  dropped: rectangles, then columns, nothing like the trees that grow at a zoom). What a sheet
  stands in for is drawn for such a camera as the loose units are far off, a point of its look at
  that level or of its kind's blob (`Atlas` keeps a blob for every kind drawn of a look, declared
  nothing at L4 or not): a forest far off is a mass of dots standing on the ground, each the tree
  that grows there at a zoom. From above and in the pitched orthographic the sheet is drawn as
  before.
- The topography's `lookout`: a walker standing for good at Paul da Serra's eastern edge, facing
  the peaks, to select and ride (V, twice for its eyes) for the panorama of the far forests.
- `navigation.Cache` (`WithCache`): the hierarchies the long routes are climbed through kept
  between runs, a file a domain in a folder the game names, read as a domain's hierarchy is
  first asked for and, where `Keep`, written once built and appended to every few seconds with
  the regions built again since; a `Version` names how the game prices its steps. The file
  carries a fingerprint of every region's cells (`board.BoardRead.CellFingerprint`, what a step
  reads of a cell and the height under it), so a run over a board changed since builds the
  regions over the changed cells again alone and loads the rest; a file of another version or
  shape, or cut short, is built anew. `Counts.Loaded` counts the hierarchies loaded. The
  topography keeps Madeira's in `~/.cache/gram/topography/hierarchy` (`RoutesVersion`): the
  caravans set off at the first tick (the two domains' files, 16 and 6 MB, loaded in ~0.2 s
  each), where the first run had them stand ~20 s of game. Built on hpastar's `Solver.Save`,
  `Load` and `Dump` (v1.6.0).
- `render.ShadowReach`: a shadow reaches at most six times its caster's height, whatever casts it
  and under whatever light, the one rule for the live shadows, the baked blocks and the clouds
  (the cap stood three times over under three names before, and not at all for the blocks).
- `world.Read.Restills`, counting `Write.Restill`: the still layer, the sheets' signatures and
  the baked shadows take what stands for good anew once it changed in place.

**Fixed**
- A tree's baked shadow ran from its top to the lowest ground of the map (`bake_blocks.wgsl`):
  1.5 km at noon on Paul da Serra, 28 km at 18:30, every tile of the shade drawn over by every
  tree of the island till the GPU gave the device up. The block's quad ends where its shadow's
  line meets the ground, walked as the relief's shadows are, and at `ShadowReach` heights at the
  most; the sweep of the island at 18:30 runs at 190 FPS where it crashed, `Bake_Tile/sunset`
  9.7 ms in place of 22.8.
- A forest's stand plants no tree on a road's band or under a deck: it tests the spot the tree
  stands on, shaken, not the plot, and keeps off the ways running across that cell and its
  neighbours by half the widest crown of its Mix and a quarter of the way's width (Madeira's roads
  run through 272 forest cells; its `SheetsVersion` is `madeira-3`).
- The tree sprites are whole: the three quarters' opacity baked into every one (the forest's looks
  and the topography's) made the trees translucent in every view, in the relief too, and the
  sheets photograph a translucent forest.
- A corner of a sheet's lattice stands at the top of what stands nearest it within its reach, the
  highest of those equally near, not at the highest within the reach: over a forest on a slope
  the sheet was a terrace at the uphill trees' tops, floating over the downhill ones.
- A sector a camera's picture does not show is ticked at Strategic or coarser, but for the sector
  the camera's viewpoint lies in and the eight round it, simulated whole whichever way the camera
  looks: the levels were held from the scale shown and the distance alone, so a camera from above
  zoomed to L2 held every sector within its Sight at L2 (562–723 on Madeira, 30 000 trees
  unfolded, where it showed 30) and one in the perspective a disc round its eye, a point behind
  the eye counted as one as far before it (146–201 fine sectors where it showed 0–24, 25 000
  trees); a sweep of the island with zooms held 5 000–15 000 trees in place of 25 000–31 000 and
  the tick 3.4/4.3 ms in place of 4.7/7.3 (the perspective/from above, medians; `cameratest.Showing`
  is a camera whose picture shows every box, for a test of the scale and the distance alone).

**Changed**
- uid v1.3.0: uid's v1.2.0 was tagged by mistake from code older than v0.2.1 and stays in the
  module proxy, so `go get -u` raised uid to a version goke does not compile against
  (kjkrol/uid#2); v1.3.0 is v0.3.0's code and retracts v1.2.0. hpastar at the commit of its PR #9
  (`Save`, `Load`, `Dump`) till v1.6.0 is tagged.

**Improved**
- What stands for good is kept between frames: the publish signed every tree under a sheet into
  its sector and the light hashed every baked block each frame (~2.8 ms for 20 000 trees) though
  what stands changes only as a stretch unfolds or folds. The standers keep a sector's signature
  and its photograph's instances by chunk, walked anew as a chunk comes, goes or has its table
  moved or as `Write.Restill` says, and the light gathers its blocks on the same terms; a sweep
  of Madeira in the perspective ticks in 3.1–3.4 ms in place of 3.9–4.2, from above 2.9 in place
  of 4.6, `Light_Publish` 2.8 µs in place of 0.6 ms with nothing changed. A thing standing for
  good moved in place (its altitude by a relief reshaped, its caps) is told by `Restill`, as the
  still layer asked already; the topography tells it as a relief change regrounds what stands.

## v0.20.0 — 2026-11-09

**Forests as a plugin, the still layer of the space, one banner for a crowd and a badge for a
banner, a point whole at its parts' middle** (2026-11-08, branch `feat/madeira-aggregates`, parts
`f/space`, `f/counts`, `f/band`, `w/forest`, `f/badge`)
- Added: `plugins/forest`: forests planted over the board by the world's moments of an aggregate: a
  game defines its kinds of trees (`forest.Spec`: height, crown, trunk, colours or its own drawers,
  shadow, `Solid`, roles) and its stands (`forest.Stand`: the kinds of cells, the density, the
  jitter, a `Mix` of `Share`s by weight within bands of the ground's height, a `When`); each sector
  of a forest come down to L3 plants the same trees each time by `lod.Seed`, the world previewing
  them into its sheets; a tree is a billboard of its side at L2, a body (`Upright`) where its
  `Spec.Body` says (five quads a tree: 26 000 of them over Madeira at zoom 1 cost 6–7 ms of drawing,
  so Madeira's trees are billboards and the forest-army's bodies), a billboard of its crown at L3,
  in the sheet from L4; `Stands.Felled` tells a forest folding short of its trees. Madeira's forests
  are laurel up to 800 m, pine from 600 m and tree heather from 1300 m; the forest-army's forest is
  on the plugin, its trees model.
- Changed: what stands for good (`Fixed`) lives in the still layer of aabbworld's space
  (v1.21.0, `Space.RebuildStill`, sparse cells): the world indexes it once and keeps it across
  the moving runs' rebuilds, motion steps and moves none of it, the collision rebuilds the moving
  runs alone and keeps a `Fixed` collider's caps constant (`Write.Restill` has the layer taken
  anew once a `Fixed` collider comes or a `Collider` goes); 30 000 standing parts cost a step
  26 µs instead of 157.
- Fixed: the counts of far units were drawn on the glass over the whole picture and showed through a
  hillside hiding their banners; they are drawn in the picture at the banner's depth
  (`render.Labels`: text from the font's sheet at a world point, standing upright on it, so what
  stands before the point hides it and what stands behind it does not), nothing of the world on the
  glass.
- Added: a banner is a badge: a disc or a diamond of a fixed size in shown pixels at the top of the
  banner, in the kind's far colour within a darker rim, the count centred inside it from two units
  on, white or black by the fill, growing to hold its digits (`render.BadgeWidth`); a kind styles it
  with `world.BannerStyle{Shape, Size, Fill, Rim}` on its slot, and a style alone has the kind
  bannered far off without an L4 look; `Banner.Reach` and `Banner.BadgeAt` give the selection the
  badge to hit. The topography's rival flies a blue diamond, its band, caravan and traveller red
  discs; the forest-army's armies a disc each in their colour, the blue one a diamond, its world
  drawing banners with their counts (`Far: Banners`, `Counts`).
- Fixed: a crowd of one kind standing across the seams of sectors was several banners with
  several counts; banners of a kind in neighbouring sectors whose units stand within
  `Config.Sectors.Small` of each other are one banner, across the torus's seam too.
- Fixed: a point aggregate unfolded stood where it unfolded while its parts walked, so a
  selected caravan's `Chosen` and the camera's C/V followed an empty spot; while `Unfolded` it
  stands each step at the middle of its parts, its own size kept. An unfolded whole without an
  order kept its own cell and pushed the part spawned there aside; the keeping treats an
  `Unfolded` whole as gone and the placing releases the gone on a first conflict in a step.
- Changed: the topography's thirty highlanders of Paul da Serra are one `band`, a point
  aggregate unfolding into them a cell apart and selectable as a whole; its `SheetsVersion` is
  `madeira-2`.
- Added: `lod.Ladder.Rings`: how far from an observer the levels reach, a sector past `Rings[k]`
  coarser than level k whatever scale it shows, widened with the Sight and held past by the same
  margin; a camera seeing far at one scale, the orthographic one, no longer holds every sector
  within its Sight at that scale's level.
- Improved: a profile of Madeira (2026-11-08) at the start view, zoom 0.5 and zoom 1: the pathfinder
  cleared its board's worth of ground steps kept across searches every time a router read the board,
  a tick, though each step is stamped by the board's passage and the search's domain (0.9 ms a tick
  of zeroing while the hierarchy built or any unit asked); it clears them only when another terrain,
  pacing or levels are read. The world renderer looked a sprite up in four maps a layer an entity a
  frame (a fifth of its Compose over 26 000 trees); it reads one table by sprite. A view's fog took
  a square root for every entity; it takes one only within the fog's band.

**What stands costs less a step, the shade at the sun's pace, the sheet from a tree under eight
pixels** (2026-11-08, branch `feat/madeira-aggregates`, parts `f/still`, `f/shine`, `f/ladder`)
- Fixed: the topography full screen ran at 24 FPS (`main` 55): the camera raises the start zoom
  to where the world fills the window (0.18 at 1024 px wide, 0.28 at 1920, 0.38 at 2560) and the
  demo's ladder put L3 from 0.25, so the island's 31 397 trees and houses stood unfolded and
  ticked (12–15 ms a step against 2.4). The demo's ladder is `{0.6, 0.4, 0.12}`: L4, the sheet,
  under a tree of 8 pixels, the start at L4 up to a window ~2700 px wide; 60 FPS at 1920×1080.
- Changed: a part standing for good (`Fixed`, `PartOf`) is set on the ground as it comes and when
  the relief's version changes, never each step (the topography); the minimap walks the marked
  kinds instead of querying every entity round it and seeking each; the ground's shade bakes a
  band once the sun has turned 1/16° since the last, at most one a frame (a 16-minute day: ~6 a
  second instead of one a frame over every block; no band more than 1° behind), and a leap of the
  hour bakes the bands one a frame over 16 frames instead of all at once; the distant light on
  what stands and the frame's sky are read once a frame, not once a sprite.

**The sheets' tops cached and their quads by texels, a part standing for its whole** (2026-11-07,
branch `feat/madeira-aggregates`, parts `f/photos`, `f/caravan`)
- Fixed: the topography's start view over Madeira ran at 38 FPS (`main` 110): the photo mesh over
  every photographed sector searched the tops round each of its 1089 corners in the vertex shader
  every frame. The tops are worked out once a photograph changes (`terrain/shaders/tops.wgsl`, a
  texel a corner, the sector and its eight neighbours redone) and the lattice lays quads of at
  most 8 texels a side (Madeira: 8 a side at L4, 4 at L5): 123–135 FPS, the canopies' silhouettes
  within 1–2 px of before.
- Added: `world.Aggregate.Strength`: how many units a folded aggregate stands for, counted so in
  its banner and in the counts on the glass (the band 30, an army its soldiers), the world setting
  a Strength declared to the parts folded in at each Fold; `Banner.Count` is the units the
  banner's `IDs` stand for. Breaking: saves holding aggregates from before do not load.
- Added: a part stands for its whole in the selection: a click, a marquee, a hover or
  `Select{IDs}` on an entity carrying `world.PartOf` without `Allow` selects its whole where the
  whole allows it and obeys the issuer, once however many parts are hit; the outline of a selected
  whole whose parts stand is drawn round each part; an unfolded whole is hit nowhere itself. The
  topography's caravans are selectable as a whole (`selection.Allow` and a `Highlight` on the
  caravan, none on its wagon and porters).
- Changed: Breaking: `world.Read.Painted(i)` returns the version of the photograph the sector
  holds (`uint32`, 0 for none) in place of a bool.

**Tiers of sectors, the handle of a whole, the unfolding budgeted** (2026-11-07, branch
`feat/madeira-aggregates`, parts `t/tiers`, `t/whole`, `t/budget`)
- Added: the grid's tiers over its sectors (`sector.Grid.Tiers`, `TierLen`, `TierBox`, `TierOf`,
  `Under`, `Fit`): a cell of tier k is 2ᵏ×2ᵏ sectors, the highest one cell over the world; a
  standing thing no longer than `Config.Sectors.Small` (`Read.Small`; a quarter of a sector's side
  unless set) lives in its centre's sector, a longer one in the lowest cell holding it whole, and
  is drawn at the finest level of the sectors under that cell, in no sheet below L4, photographed
  into every sector it covers from L4; a small thing beside a finer sector keeps the ring rule.
  `Benchmark_World_Seams`.
- Added: the handle of a thing standing in pieces: `world.Whole` on the handle, `world.PieceOf`
  on each piece, `Write.SpawnWhole(whole, pieces...)` and `SeedWhole` spawning them in one step
  (the command `SpawnWhole`, all or nothing), the handle's despawn taking its pieces with it; a
  handle's box is not bounded by `Entities.MaxSize`; a handle is drawn at no level and
  photographed into no sheet, its pieces take its cell's level and are never thinned by `Keep`.
- Added: `lod.Ladder.Unfolds`: the world unfolds at most that many stretches a step (16 unless
  set), the nearest an observer first, the rest waiting folded as they are, their snapshot kept.
- Changed: a bridge stands on a handle: `bridges.Types.Define` registers `<name>.whole`
  (`Whole`, `Fixed`, the box of the span, `Lie` and `Dir` along it, `Shadow{Baked}`,
  `vision.Transparency{1}`, no look) and a built or seeded bridge spawns it with its decks and
  piers as a whole; the decks cast `NoShadow`, the handle casting the deck's shadow whole, the
  piers `Baked`. A save from before keeps its decks' `Baked` and has no handle: they cast piece by
  piece, within a colour step.
- Removed: the bake's joining of the deck's pieces into one block (`joined`): a lying thing is
  one block of the light's.

**Madeira with aggregates: fields from gramap, the dry unfolding, the sheets kept in tiles,
caravans on the roads** (2026-11-06, branch `feat/madeira-aggregates`, parts `d/gramap`,
`d/preview`, `d/files`, `d/madeira`, `d/shade`)
- Added: a field never unfolded is previewed before its sector is photographed: its `Unfold` is
  told as though its sector came down, a `SpawnPart` under it records where the part would stand
  (on the ground the world is given) instead of spawning, and the shots are photographed into the
  sheet as a folded field's are; nothing is spawned, no stretch made, nothing saved. Its rules
  cannot tell a preview from an unfolding. `Benchmark_World_Preview`.
- Added: `world.Write.SetGround` and `Read.GroundAt`, the ground's height under a point as the
  plugin laying the ground gives it (the topography's), 0 in a world without one; the world
  reads a kind's `Z` template, so a part previewed has its Height.
- Added: `world.Config.Sheets` (`SheetsCfg{Dir, Keep, Version}`): the sheets kept between runs
  in tiles of 512 texels (`albedo-<x>-<y>.png`, `relief-<x>-<y>.png`, `sheets.yaml`), read as the
  sheets are made so a sector photographed in an earlier run is photographed again only once what
  stands in it changes, written back a tile a second as they settle where `Keep`; tiles of another
  `Version`, texel or world are not read. `Benchmark_World_SheetFiles` (in `plugins/world`).
- Added: gramap's recipe `fields:` (a field entity over the cells of a kind in each block of
  `grain` cells where at least `least` lie, written as rows `{kind, from, to, cells}`) and
  `settlements:` (cells of a kind laid round the roads' places by their size, `sizes` in cells,
  `default`, `none` for a pass; a place `[x, y]` or `{at, size}`), the legend's `@`; Madeira's
  recipe plants forests of 4 cells a block of 16 and settlements of 3, 8 and 16 cells.
- Added: the topography demo on the renewed map: `built` cells, forests and settlements as
  fields (trees and houses as parts, a lamp in a settlement of 16 built cells), caravans (a wagon
  and three porters) and travellers shuttling between places, banners with counts far off, the
  sheets kept in the user's cache (`Keep`, Version `madeira-1`), 40 000 entities.
- Changed: the topography sets a standing part's altitude (`Fixed` and `PartOf`, on no cell)
  from the relief, as a unit's.
- Changed: the light publishes the blocks whose shadows the ground bakes a set a sector
  (`render.Lights.Casts []BlockSet{Box, Top, Version, Blocks}` in place of `Blocks []Block`), a
  set's `Version` raised when its blocks stand other than at the last publish; the ground's shade
  is baked anew in tiles of 256 pixels, at most 8 a frame, only where the shadows of a changed
  set may fall, with no fade, the sun's turn still baked by bands. `world.Read.SectorOf`,
  `Read.SectorsLen`. `Benchmark_Bake_Tile`, `Benchmark_Light_Publish`.
- Fixed: Madeira stood for ~50 s at every zoom and pan: the bake joined every pair of the
  ~30 000 blocks the forests unfolded and baked the whole shade anew; a bridge's pieces are
  joined among the blocks near one tile alone.
- Fixed: a part standing on the board had no height (`SpawnPart` laid `Position` alone); a folded
  field's snapshots lost on a load are previewed anew.

**The sheets: what stands photographed into the ground from L4, the L5 lattice coarser, banners
of far units** (2026-11-05, branch `feat/sheets`, parts `p/sheet`, `p/terrain`, `p/seams`,
`p/far`)
- Added: `world.Fixed`, the mark of a kind standing for good (the board's `StandingTemplate`
  gives it, bridge decks and piers carry it, units never). In a world whose ground a renderer
  draws (`world.Plugin.Sheets`), what stands in a sector some camera draws at L4 or L5 is
  photographed on the GPU from its L3 looks, with the parts of the fields folded there, into two
  images over the whole world (`Read.Sheet`: the albedo and the relief, the top's height as f16
  and the normal; `SheetImage`, `SheetReliefImage`; at L5 in half), a few sectors a frame as their
  content changes (`Read.Painted`); the topography draws the sheet over the ground as relief lit
  by the frame's light, the flat board and the hex tops lay its albedo flat; a standing entity
  of a painted sector is no record. `Ladder.Texel` is the sheet's texel (zero: one over the L4
  threshold, at most 4096 texels a side).
- Added: `world.Config.Far` (`Points`, `Banners`) and `Config.Counts`, saved as `Settings.Far`
  and `Settings.Counts` (zero: as the Config), set by `ShowFar{Look}` and `ShowCounts{On}` and on
  the settings screen ("Far units", "Counts"); `Read.Banners(cam, dst)`; `Read.FarLook`,
  `Read.Counts`. In the `Banners` look the loose units of a kind in a sector drawn at L4 or L5 are
  one banner where the kind declares a look at that level, drawn as that look at their centroid,
  never thinned; the counts are drawn on the glass in the kind's far colour; a click on a banner
  selects its units (`selection`).
- Added: a standing entity cut by a sector's edge or beside a sector drawn finer than L4 is drawn
  alive at the finer level and kept out of the sheet, so a bridge stays whole across a seam.
- Changed: a figure some camera sees at L5 is its blob, as at L4, thinned by `Keep[L5]`; a kind's
  L5 version is its L4 one unless declared. The L5 colour sum is gone: `Plugin.Aggregates`,
  `Read.Aggregate`, `AggregateImage`, the board's `WithAggregate` and the terrain's
  `Config.Aggregate` with it (`WithSheet`, `Config.Sheet`, `Config.Painted` in their place); the
  benchmarks' rung `level=5, unread` too.
- Changed: the topography's ground at L5 is a lattice of every fourth corner (a Madeira sector
  94 triangles against 190 at L4), its albedo at a quarter; at L4 the albedo at half; the
  painter keeps both (`Painted.AlbedoHalf`, `AlbedoQuarter`, `Painter.Shrunk`).
- Added: `Benchmark_World_Sheet` (`sector,64`, `frame,8`), `Frame_Topography/iso,level=4,sheet`.

**Three scales of the ladder: the levels renumbered** (2026-11-05, branch `refactor/levels`,
part `e/levels`)
- Changed: the ladder has seven levels in three scales of two rungs each, exact and coarse, and
  the omission: L0–L1 the close scale (`lod.Close`, new), L2–L3 the standard scale
  (`lod.Standard`, the old L0–L1), L4–L5 the strategic scale (`lod.Strategic`, the old L2–L3),
  L6 omitted (`lod.Omitted`, the old L4). Every number in a game's ladder, `Slot.At`, `Nothing`,
  `sector.Keen` and the benchmarks' rungs moves up by two; the zero ladder is `Standard`
  everywhere without end, as it was L0.
- Added: the close scale, entered by a ladder whose first two thresholds are set (a zero there
  means the scale is not used) and drawn by a kind's `At(L0, …)` and `At(L1, …)`, its own sprite
  without them; no demo uses it yet.
- Added: `world.Plugin.Within(first)`, a query option for the entities of one scale, so a system
  of the close scale ticks only where someone looks that closely.
- Changed: `lod.Paces` has seven rungs (`Slowing` takes up to five steps), the pace marks run
  `sector.Far1`..`Far5`, and every level has its mark, `sector.L0`..`L6`; `Unobserved` is L4
  unless set.

**Aggregates: navigation by level, the fold and unfold contract, forests and armies**
(2026-11-04, branch `feat/aggregates`, parts `b/navigation`, `b/contract`, `b/field`,
`b/seams`, `b/fieldlook`, `b/demo`; hpastar v1.5.0)
- Added: navigation by level. A unit whose sector is ticked at L2 or coarser travels the abstract
  graph of its class's HPA* hierarchy: the refined route of cells the climb gives, walked outside
  the occupancy, the queue, the formation and the collision at the pace the planner's prices give
  each step; coming down to L1 it enters the route's cell under it, or the nearest free admitted
  one (`Counts.Snaps`); going up is lazy, the route's current piece walked out first. Groups at
  L2 march as units. `Counts.Abstracts`, `Snaps` and the panel's line;
  `Navigation_Tick/abstract,1000`.
- Added: `sector.Abstract{}`, the mark of a body in abstract travel: the collision gives it no
  contacts and no push from the solid ground (it stays in the space and in sight), the occupancy
  holds no cell of it, the board's pace share is 1 for it.
- Added: `world.Read.LevelAt(x, y)`, the level a sector is ticked at; `bodies.Member.Level`.
- Added: aggregates. `world.Aggregate{}` on a kind-aggregate (an army), `world.Field{Size}` on
  one spanning sectors (a forest), `world.PartOf{Whole}` on a part. The world tells `Unfold{ID,
  At, Sector, Box}` once as a sector of it comes down to L1, `Fold{ID, Parts, Sector, Box}` once
  it has lain at L2 or coarser for `lod.Ladder.Fold` seconds (zero 3), `Folding{ID, Whole,
  Sector, Box}` to each part of that sector, and `Met{A, B}` once as two aggregates travelling
  the abstract graph come to overlap; a field goes by sector, found asleep too; a point aggregate
  folds at its parts' centroid. `world.SpawnPart{Entry, At}` spawns a part carrying `PartOf` at
  an offset from the unfolding sector's middle; `lod.Seed(whole, cell)` is the number a place
  draws from, the same at every unfold. The waits are the world's entities, saved. The game's
  rules say what unfolds and folds into what.
- Added: a field is drawn over its `Size` from L2 (its look stretched over it, at L3 its colour
  summed over the texels it covers, a wide box's sum weighing its rim alone), wherever a camera
  sees that box; short of L2 over its own box, its parts drawn. A field's piece lies on the
  ground under every figure (`PieceLift` under `FigureLift`), so an army's banner shows over a
  forest's canopy.
- Added: `navigation.Inherit{From}`: an entity takes over another's order whole, the abstract
  route and its place on it included; a zero `From` is its whole (`PartOf`), or for an
  aggregate the part leading. A `MoveTo`/`March` naming an aggregate by `To` keeps it ticked at
  L1 (`sector.Keen`) while an order aimed at it lasts, the target's own Keen restored after;
  a shot aimed at an aggregate keeps its sectors at L1 too.
- Added: `sector.Grid.Cover`, the sectors a rectangle covers with its part in each.
- Added: `world.Unfolded{}`, on an aggregate from its first Unfold to the step after its last
  Fold: an unfolded point aggregate publishes no record at any level (its parts stand for it), a
  field publishes one record per sector it covers, each at its sector's level and none for a
  sector unfolded or still shedding its parts; the minimap draws no mark of it. An aggregate
  whose sector comes under L2 lands on its leg's route of cells as a unit does, drops the mark
  and stands, holding no cell, till it folds, whatever its level meanwhile; the board tells no
  fall of a body on the abstract graph or unfolded, and a part or aggregate laid where it cannot
  stand is moved to the nearest cell taking it (`occupancy.PlaceSystem`, within three rings).
- Added: `world.Keen{Level}` and `world.Calm{}`, commands an entity gives itself to keep its
  sector keen and to let it go; navigation keeps a target's own Keen through an aimed order.
- Added: the demo `examples/board/forest-army`: a forest folded by sector and two armies marching
  the abstract graph, meeting far off in a battle of attrition and, charged (H) or watched from
  near, fighting as soldiers; a save in either state.
- Changed: a system's `lod.Paces` count from the finest level any observer sees, not from L0:
  the sectors the viewer sees most finely tick at full pace whatever their level, those one level
  coarser at the paces' second rung, and so on (`sector.Far1..Far3` beside the level marks;
  `Never[L4]` as before); a world no camera observes ticks at full pace everywhere, its saving the
  aggregates'. A camera seeing the whole world at L2 runs time normally.
- Changed: a unit at L2 walks its refined route of cells (the hierarchy's, as any long route),
  out of the occupancy, the queue, the formation and the collision, at the pace the planner's
  prices give each step; the descent enters the route's cell or snaps off a taken one; the
  straight legs from entrance to entrance, `navigation.Abstract` and `Counts.Dropped` went;
  hpastar's `Search.Abstract` stays a tool gram does not call.
- Changed: a unit's route and its goal are marks drawn on top (`render.OnTop`), as the
  selection's outline is, never hidden by a canopy, a wall or a bridge; a field's piece lies at
  `PieceLift` 0.5, over the grid and under everything that stands.
- Added: a selected unit's route is drawn whole, along the roads it will take: the renderer
  works the rest of the route out once past the order's window of 64 steps (the same
  hierarchy, so the walk follows what is drawn), keeps it while the window and the board's
  passage stand, one unit a frame (a rest on Madeira ~4 ms), sixteen units at most; drawing
  only, nothing of the walk.
- Fixed: a minimap of a bounded world holds its circle within the world (the centre held `Reach`
  from an edge, the world's middle on an axis narrower than the circle), a torus as before.
- Changed: saves with a `MoveOrder` from before v0.20.0 do not load (the order gained its
  abstract route and aim).

## v0.19.1 — 2026-11-04

**A camera inside an entity sees none of it; the topography's units solid** (2026-11-04, branch
`fix/ridden-figure`)
- Fixed: a camera riding inside an entity (`camera.Inside`) skips that entity's figure by its
  identity in the world's `Compose`, for every look (billboard, solid, flat, the L2 point), its
  shadow still cast; the billboards' guard by the eye's place in the entity's box went, since
  while the unit ran the eye and the published box came a step apart and the unit's own card
  filled the view.
- Fixed: the frame budget's level shift leaves a sector the camera sees at L0 at L0: it coarsens
  only what is seen coarsely already (L1 → L2 or L3, L2 → L3), the resolution taking the rest
  of the saving; before, a frame under the budget turned every nearby figure, the driven one
  too, into a point.
- Changed: board/topography's units are solids (`Slot.Upright()`: the sprite on the four sides
  and the top of the box in a view in relief), the hawk a billboard still; a solid or a flat
  sprite is each kind's choice in its `Look`.

## v0.19.0 — 2026-11-04

**Figures generalised: a point at L2, colour in the ground at L3, thinning, the unobserved
world** (2026-11-04, branch `feat/lod-figures`, parts `g/points`, `g/aggregate`)
- Added: `lod.Ladder.Unobserved` (`lod.Fallback`, zero L2): the level a world no camera observes
  ticks at, L2 by default (a server's middle; a bench says `UnobservedL0`), where it was L0; a
  keen entity keeps its sectors finer there too.
- Added: `lod.Ladder.Keep`: the share of a level's figures a camera's publisher keeps, by a
  stable hash of the entity's id (the same set every frame, a superset for a larger share); a
  kind `Slot.Always()`, a keen entity or a kind with a look declared at that level is never
  thinned; a thinned entity costs no record.
- Added: a figure at L2 is a point without a look: one instance of its blob (or declared L2
  look) at the box's middle, projected on the GPU, at least a pixel wide, its alpha the pixel
  coverage of a box under a pixel so that sub-pixel figures add up to a density; no cast, no
  per-entity lighting; about half the cost of the look's sprite.
- Added: a figure at L3 is colour in the ground. Where a ground's renderer asks the world to sum
  (`world.Plugin.Aggregates`; the topography's and the board's do), the publisher sums a figure
  some camera sees at L3 as its blob's mean colour (`render.MeanColour`), by how much of each
  texel of `Ladder.Texel` its box covers, into `Read.Aggregate`, an image over the whole world
  (`world.AggregateImage`) uploaded once a frame by its changed tiles; the terrain's L3 sheet, a
  hex board's sheets and the flat board's tiles at L3 lay it over their colour, sampling it only
  while it holds any (`Read.Aggregate` gives a scale of 0 while empty). A kind with a
  material, a look declared at L3 or `Nothing(L3)` is drawn as it says; a world no ground reads
  (motion/expanse) spends nothing on it and draws nothing of its figures at L3, as before.
- Added: `World_Draw`/`World_Publish` rungs `level=2`, `keep=0.25`, `level=3` and
  `level=3, unread`.
- Changed: `sector.Grid.Of` truncates without float64.

## v0.18.0 — 2026-11-03

**One ladder of levels of detail** (2026-11-03, branch `feat/lod`, parts `l/levels`, `l/paces`,
`l/looks`, `l/ground`, `l/budget`)
- Added: the root package `lod`: `Level` L0..L4 (full, no detail, shape, colour, nothing), the
  world's `Ladder` of scales in shown pixels a world unit with its `Sight` and `Fog`, a system's
  `Paces` at each level (`Exact`, `Steady`, `Contact`, `Slowing`), and the table of what each
  level means for a figure, a tile and the ground.
- Added: the world gives every sector one level from each observer camera (`sector.Observers`):
  the scale shown at its nearest point (`camera.ScaleShown`, the resolution the budget sets
  moving no level; behind the eye the scale of a point as far before it) and its distance within
  the sight, held with hysteresis (`Ladder.Hold`) and graded so neighbours drawn differ by one at
  most; the level ticked is the finest any observer sees, L0 with none; `sector.Keen{Level}` on
  an entity keeps its sector and the eight round awake at that level (a shot in flight, at L2).
  Marks `sector.L1`…`L4`; L4 asleep, out of the space, as `Off` was.
- Added: every system says how often it goes at each level through `world.Plugin.Pace(paces)`;
  the systems that paced nothing (the light's sources, standing, occupancy, altitude, driving,
  selection, dialog, give, routing, shooting) now skip the sleepers; collision, vision and the
  side view's gravity run through L2 (`lod.Contact`), a shot flies at full step at every level
  but L4.
- Added: a version of every kind's look a level: `Slot.At(level, look)` and `Slot.Nothing(level)`
  on the world's atlas, a blob of the kind's mean colour (`render.Blob`) derived at L2 when none
  is declared, nothing at L3; the world's renderer draws the version of the level the camera's
  view gives, flat from L1.
- Added: the ground by level: the terrain's shader a level (L1 without shore and running water,
  L2 the coarse lattice with still water and no lamps, L3 the painter's albedo as a sheet on the
  coarse lattice, the grid at L0 alone), a hex board's tops at L1–L2 and one quad a sector at L3,
  the flat board's covers, ways and grid at L0, tile and ways at L1, the tile's colour from L2.
- Added: the frame budget shifts the picture's level coarser for every camera alike, by one and
  two, after the levers and before the resolution, never hiding a sector drawn; "Detail follows
  the frame budget" on F10 (`cameras.Detail{Follows}`, `Settings.StillDetail`); the picture probe
  stills it.
- Changed: `world.Config.Sectors` is `SectorsCfg{Buckets}` and `world.Config.LOD` the ladder;
  `Band`, `MaxBands`, `Policy`, `Anchors`, `Grid.Place` and `cameras.Config.Detail` are gone; a
  camera's `Sight()` is a multiple of the world's sight (`world.Read.Sight(cam)` the distance),
  saved as the multiple; `view.Level` is `lod.Level` (`Exact`/`Coarse`/`Fogged`/`Hidden` gone),
  `View.Sectors` yields the sectors under L4; `camera.InFront` says which side of the eye a
  point lies, where a zero scale used to.
- Changed: the expanse demo lives within a sight of 1000 units round the camera (6 km at 6 m a
  unit), one level in the sight from above; the topography demo's ladder `{0.5, 0.25, 0.12, 0}`
  and its levers the light's and the atmosphere's alone.
- Removed: the topography's care rings and everything that set them (`Config.Care`, `SetCare`,
  `Care`, `AdaptCare`, `ShowCare`, the care overlay, the F10 section Picture/Care,
  `control.PictureCare`, the topography as a `cameras.Lever`): one level a sector for everything,
  nothing shifts it for itself.
- Saves: the marks, a camera's sight and the care settings change meaning or go; a save of
  v0.17 loads wrong (no migration).

## v0.17.2 — 2026-11-03

**Wayland quits clean on wgpu v0.34.6** (2026-11-03, branch `fix/wayland-quit`)
- Changed: wgpu v0.34.6 (was v0.34.5) hands back Metal's message for an MSL it cannot compile
  and its queue writes keep what a texture held; naga v0.20.5 (was v0.20.3) starts a `var`
  without an initialiser at zero; goffi v0.6.8 comes with them.
- Fixed: under Wayland a game on wgpu v0.34.6 segfaulted in `eglTerminate` as it quit: in Auto
  mode wgpu's OpenGL ES instance builds an EGL context on the game's Wayland connection, even
  with the Vulkan adapter in use, and frees it after gogpu has closed the connection. On Linux gram
  asks gogpu for Vulkan alone unless `GOGPU_GRAPHICS_API` picks a backend by hand, a stand-in
  till wgpu mends it (gram #48, gogpu/wgpu#379); a Linux machine without Vulkan no longer falls
  back on OpenGL ES by itself, `GOGPU_GRAPHICS_API=gles` takes it.
- Fixed: at every quit, and after a `GRAM_SHOT`, the engine's last frame took a swapchain image
  and never drew into it, so gogpu logged `PRESENT ERROR … no successful swapchain submission is
  ready for presentation`; the frame asks for the surface only as it presents, and a frame
  without a surface (the window minimised) ticks and draws without presenting.
- Removed: a big part of a texture written at an origin no longer goes into a texture of its
  own to be drawn into place from there: wgpu's queue write keeps the rest of the texture now,
  as `render/internal/gpu/write_test.go` checks over pixels written and drawn.

## v0.17.1 — 2026-11-02

**Shaders on Metal: a parameter indexed at run time** (2026-11-02, branch
`fix/metal-indexed-params`)
- Fixed: on a Mac every demo with a board panicked at its first tiles or painter pipeline
  ("metal: failed to compile MSL: unknown error"): naga's MSL writer leaves a function parameter
  indexed at run time as a bounds-checked ternary without parentheses, which Metal reads as
  `DefaultConstructible() == …` and refuses. The board's and the painter's `byteIn` load the
  pixel from a var first, and the painter's `earlier` and `weighed` take the cells round a cell
  by pointer (`ptr<function, array<Top, 9>>`, no copy of nine either). A load from a var or
  through a pointer is baked before its operator. `render/internal/gpu/msl_test.go` keeps naga's
  MSL in view: one test says the trap is still there (when it fails, the vars go), one that a
  var and a pointer are loaded first.

## v0.17.0 — 2026-11-02

**Roads laid with a tool, as bridges are** (2026-11-02, branch `feat/roads`)
- Added: `plugins/roads`, a road in a player's hand on Shift+R (`roads.Tool`): a route marked
  point by point (`Mark`), each leg found by the cheapest way the rules allow, or one piece laid
  in a cell toward a neighbour (`Piece`), joining the roads ending there; the road in hand drawn
  over the ground as its levelling will leave it, green where it may lie and yellow where not,
  the cells levelled outlined, those a unit stands on marked; a window asking "Build the road?"
  with what the road takes and what it costs (`Config.Tariff`, the game's own price of a
  `site.Estimate`); `Build` planning the road anew (a plan the ground changed under shown again
  and waiting for a second Build, one levelling under a unit waiting for the unit to go) and
  building it at the next step: every cell graded on the `ground.Shaper` given (`WithShaper`),
  then the ways laid, none on a bridge's span or a ford, which the road leads onto, a head's
  leading onto the span, a road along a road standing laying and costing nothing anew; the setting
  "Level the ground under roads" (`Levelling`, F10, saved); `Config.MaxStep` the topography's
  `Shaping.MaxStep`; `Config.InPause` holding the game in the tactical pause while the road is
  in hand. The game's rules decide: the moment `Estimated` of the plugin's own entity every tick
  a plan stands, in the pause too (words `Levels`, `Blocks`, `Crosses`, `Decked`, `Longer`,
  `Moves`), a rule of a role the plugin `Plays` answering `Refuse{Why}`; the moment `Built`
  (`Levelled`, `Crossed`) as a road is laid; `Read.Built` the receipts for the game's own pass,
  `Read.Estimate` the plan in a hand.
- Added: `plugins/roads/site`, the rules of a road without a game: `Rules` are what the game
  allows, zero allowing nothing (`Cut`, `Fill`, `Earth`, `Spread`, `Slope`, `Crossings`, `Decks`,
  `Fords`, `Ends`; `Longest` a cap, 0 no limit; `Metre`, `Climb`, `Cubic` the planner's
  weights); `Route` and the `Planner`, the cheapest way for a road on a square or a hex board by
  hpastar's A*, a step priced by its length, its ground's `Price` and the slope left after the
  permitted levelling, a graded cell that cannot be levelled passed straight only, a bend or a
  diagonal step where both cells level to one height, no corner of water or of a road standing
  cut, a deck entered along its links alone, a map maker's bridges as `Leaps`; `Plan`, a road's
  links, its crossings and joins, the decks and fords it runs over and its levelling on either
  grid (cmd/gramap's grading ported: the corners the neighbouring cells share classed together,
  the ramps relaxed to the slope allowed within `Cut` and `Fill`, the ground round the road
  following within the shaping's step no further than `Spread` cells, the corners that may not
  move holding), its `Estimate` (cells, links, ways, the corners moved, the earth cut and
  filled, the cells graded and blocked) or a `Refusal` with its cell and why.
- Added: `stage.Keeps`, the Stage keeping the game's own resources (structs of exported fields,
  saved whole and loaded with the game; `plugin.KeepOf` underneath), the second of the two ways a
  game holds its state beside the world's entities.
- Added: `cameras.Config.Zones` (`ZonesCfg`), how the scroll zones start: the edges still, the
  corners still, the zones shown, their opacity and their speed at the very edge; the setting
  `StillCorners`, its command `CornerTurn{On}` and the switch "Turn in the corners" on the
  settings screen where the camera turns.
- Added: `topography.Write.Grade`, `ground.Shaper.Grade`: a cell's corners put at the heights
  asked, in `CellOutline`'s order, on square and hex boards (`relief.SetHex`), the ground round
  following within `Shaping.MaxStep` and the cell's own corners never moved by it; nothing moves
  where a road would break.
- Added: `examples/board/roads`, a valley with two villages either side of a river, a bridge and
  a ford: roads laid with Shift+R, priced and paid from a treasury kept with the game
  (`stage.Keeps`), refused by the game's rules
  while the treasury is empty or the ground is frozen (I brings the winter), the roadworks set
  going for half a minute by a road levelled.
- Changed: `cmd/gramap` plans and levels Madeira's roads by `roads/site`: its routes by the
  `Planner`, up a ladder of allowances from none to the recipe's `route: {cut, fill}`, its
  bridges over water and valleys as `Leaps` of its own (`bridges/site` still planning each), the
  whole network levelled by `site.Plan` after every leg, a leg kept only where the network still
  levels and every bridge stands, else planned anew with the refused ground dearer and at last
  left out and named; the recipe's `roads:` carry `site.Rules` in metres (`cut`, `fill`, `earth`,
  `step`, `spread`, `slope`, `fords`, `metre`, `cubic`, `climb`, `route`); a leg is searched in
  a corridor round it (a way from its start through a cell to its end half as long again as the
  leg and 16 cells, its bridges landing there too), 24 tries a rung, a bridge weighed once an
  attempt; the roads line is printed as the map is made.
- Changed: Madeira in cells of 100 m. The recipe lays the whole island in 640×320 cells
  (192×96 of 333 m before), its figures 15 times bigger than life (50 before), a world unit
  3.125 m; the sand's and the forest's patches are as wide in metres whatever a cell's size; a
  map's header says its cells, their size and a world unit's metres. Both demos' maps are made
  anew by it, the units where they stood and the lantern on a bridge's head: board/topography
  with `Scale{Metres: 100 / 32, Figures: 15}`, its walkers at 75 m/s (three quarters of a cell a
  second, as before), its shaping, bridges and textures keeping their look on the screen, bridges
  of up to 4 spans; board/flat alike. In relief: 1089 road cells, 21 bridges and 6 legs left out
  (Porto Moniz–Seixal, Seixal–São Vicente, São Vicente–Ponta Delgada, Faial–Machico, Ribeira
  Brava–Encumeada, Poiso–Faial), in 189 s; flat: 1317, 21 and none, in 2 s.
- Fixed: a unit cutting a corner of a slantwise step stood for good where the straight step out
  of that corner was refused by its mobility (pace 0 counts no stall): navigation leads it
  through the corner as within that cell, on the level, under either spacing.
- Fixed: a save holds the ground graded in a step of the simulation (a road built, a bridge's
  heads) or shaped in the tactical pause: the topography writes its heights onto their entities
  as each tick ends, not at the next tick's start.
- Fixed: the clouds' shadows on the ground and on the figures, switched on the settings screen,
  are saved with the game (`atmosphere.Settings.NoGroundShade`, `NoFigureShade`).
- Fixed: a road or a bridge confirmed in the tactical pause, and a road's receipt the game has
  not read yet, are saved with the game (`roads.Resources.Orders` and `Receipts`,
  `bridges.Resources.Orders`): a save in the pause no longer loses them, nor a save right after
  a build its payment.
- Changed: the demos' arenas hold their plugins in the order made and, a blank line apart, the
  players' handles, the game's resources and the counters; game state is an entity or a resource,
  never a field of the arena (CLAUDE.md).
- Changed: the corners' turning stands apart from the edges' scrolling: `StillEdges` stills the
  scrolling alone, and the corners turn where `Config.Turn` unless `StillCorners`; the
  navigation demos' corners scroll and turn nothing.
- Breaking: `ground.Shaper` has `Grade(c, corners) bool` beside `Flatten`.
- Breaking: `atmosphere.Settings.HighShade` gives way to `NoHighShade`, as `NoGroundShade` and
  `NoFigureShade`: zero is the start, every shadow falling; a save with the high clouds' shadows
  switched off loads with them on.
- Breaking: cmd/gramap's recipe keys `turn`, `grade`, `reuse`, `deep` and `bank` are gone.

## v0.16.0 — 2026-10-31

**A hex road by its cell's corners, as a square one** (2026-10-31, branch `fix/hex-roads`)
- Breaking: `ground.RoadFits(g, c, corners, links)` loses its `run`: it works out the run
  between the middles of the two edges a road crosses (a square's side, √3 sizes on a hex) and
  allocates nothing.
- Breaking: `ground.RoadJoins` is gone.
- Breaking: `site.Ground.Heights` gives a cell's heights at its outline on every grid, in
  `CellOutline`'s order: six on a hex, not one.
- Changed: a hex road lies by its six corners as a square one by its four: level, or an even ramp
  straight up across opposite edges, its side corners on the plane, 10° at most over √3 sizes.
  The map, the shaping and the bridge tool check it alike: a hex road beside a slope is refused,
  one up an even ramp is held, and a road may ramp up to a bridge's head. A hex bridge's deck and
  a span's middle lie at the mean of the corners. Square roads are unchanged.

## v0.15.0 — 2026-10-31

**A hex relief at its cells' corners, as a square one** (2026-10-31, branch `feat/hex-corners`)
- Changed: a hex board's relief stands at its cells' corners, the neighbouring cells sharing
  them, as a square board's: a cell is six triangles from its middle, at the mean of its six
  corners, out to them, so a hill is a slope, not a terrace of prisms. Units, sight (`Along`
  exact across every triangle) and the drawing stand on one surface, lit smoothly from the
  corners, walls only at the board's edge. Raise and Lower move the nearest corner, Level and
  Flatten lay corners flat, `Shaping.MaxStep` holds along the cells' edges. A save holding a hex
  relief of a level a cell loads, every corner at the mean of the cells meeting there.
- Changed: a hex cell's level is the mean of its corners, so routes over a hex relief price
  their steps a little gentler: on the pinned hex board 4 of 100 routes take other cells, none
  found or lost, and 462 of 570 priced steps cost up to 6% less. Benchmark `Board_AltitudeHex`.

## v0.14.1 — 2026-10-31

**navigation/hex as navigation/square, the grid the one difference** (2026-10-31, branch
`fix/navigation-hex`)
- Fixed: navigation/hex differed from navigation/square beyond its grid: its scouts were drawn as
  hexagons, its hawk's cone in the default colour, and its units walked slower and saw less far
  in cells (the scouts 1.7, the wagon 1.15 and the giant 0.87 cells a second, sight 4.8 cells,
  against 2, 2, 1 and 6.25). Now the same, speeds and sight counted in steps between two cells'
  centres (`HexStep`, √3·`HexSize`), and one description.

## v0.14.0 — 2026-10-31

**Bodies bigger than a cell, planned where their footprint fits** (2026-10-31, branch
`feat/footprint`, plan „klasy ciał w HPA*", etap B)
- Added: a unit's box may reach past its cell: it takes a footprint of cells a side
  (`unit.Footprint`: one within a cell, past it the fewest, two at least, holding its longer side
  with room to spare for collision; an even side rounded up to an odd one on a hex grid), up to
  the board's (`board.Plugin.WithFootprint`, `DefaultFootprint` 3; `NewUnits` panics past it). An
  odd footprint is laid round its cell, an even one from it right and down, its unit standing on
  the corner its middle cells share (`unit.Place`, `unit.LaidFrom`, `unit.Offset`). Such a body
  stands only where every cell of its footprint takes it on that level, a slantwise step's flanks
  too; each finder keeps its clearance by the board's passage and the hierarchy widens its stale
  ring by the footprint's extent. `BoardRead.Railed`. Benchmarks `PathFinder_Footprint`: a wide
  body's route costs 7.7× a narrow one's, all of it the larger search; bodies within a cell pay
  nothing, the tick and the planner within ±0.5% of main.
- Fixed: a hex board in relief draws every cell to its ground, as a square one does: a kind's
  Height (a forest's, a wall's) is no longer raised over the units passing through it.
- Changed: a body bigger than a cell keeps to one level, off a deck's band and from under a deck
  too low for it, and holds the cell its footprint is laid from alone; the board's keep, standing
  and `At` read a unit's cell from where its footprint is laid. On a relief it stands on the
  highest ground under its box, its middle and corners, so a slope never shows through it.
- navigation/square: a giant just under two cells wide goes round the gap and the bridges by a
  hole in the wall and a ford above the gap, both two cells wide; the river a column further
  east, two cells from the wall.
- navigation/hex: a rope bridge bearing the scouts, too weak for the wagon, which goes round; a
  giant (a 60-px box, a footprint of three hexes: its hex and the ring round it) round the gap
  and the bridges by a hole in the wall and a ford, both three hexes wide; the river two columns
  further east, three hexes from the wall.

## v0.13.0 — 2026-10-31

Needs hpastar v1.4.0 (kjkrol/hpastar#7: classes, one `Solver` serving up to 8 of them).

**One hierarchy a domain, serving the classes of its units' bodies** (2026-10-30, branch
`feat/classes`, plan „klasy ciał w HPA*", etap C)
- Changed: a domain's long routes climb one hierarchy serving the classes of its units' bodies,
  instead of a hierarchy a body with four kept: a fifth body no longer falls back to A*, and a
  cluster's board is read once for all its classes. The classes come from the kinds of unit
  defined over the board as the Stage is set up, at most eight a domain, the nearest merged
  beyond that into a class no laxer than either; a unit is planned everywhere as its class: its
  body's, else the nearest no laxer, else exactly as itself by A*. A domain of one class builds
  over the steps it had before.
- Added: `board.UnitKind`, `UnitKind.Z`, `board.Plugin.UnitKinds`: the kinds of unit defined over
  the board, in the order defined.
- Improved: four bodies' hierarchy built in 0.46–0.62× the time of four, with 39% less memory and
  61% fewer allocations (`PathFinder_Hierarchy/build/classes=4` against `solvers=4`); one class,
  the tick, the climbs and the routing as before.

**Passage limits: a floor's load, a wall's gap, a unit's weight** (2026-10-30, branch
`feat/limits`, plan „klasy ciał w HPA*", etap A)
- Added: `unit.Mover.Weight` (kg; 0 any floor bears) reaches the planner's body.
  `cell.Floor.Load` (kg; 0 bears anyone) refuses a heavier body on a raised deck, and on a floor
  lying over ground that would not carry the body (a rope's span over a river, not its heads on
  the banks); `bridges.Spec.Load` gives a kind of bridge's decks their load.
- Added: `cell.Wall.Gap{Width, Height}` lets through whom the wall keeps off where the body fits,
  no wider across the step and no taller (a zero Height open at every height, a zero Width no
  opening); the cell admits the wall's domains. The planner refuses a body the gap does not fit
  and cuts a corner past a gap only for one it lets through; collision holds the gap's cell solid
  only for a box that does not fit, so no unit freezes at a wall it is sent through.
  `BoardRead.Limits`, `BoardRead.Limited`.
- Changed: a unit's weight is part of its body, so another weight is planned as another class
  (hierarchy, group field, kept answers) even on a board limiting nothing. `cell.Built` grows by
  8 B a cell.
- Improved: `Navigation_Tick` 3–19% faster, from `unit.Mover` growing to 20 B, a layout effect:
  against a base of the same layout the limits cost 1.6–2.5%.
- navigation/square: a rope bridge bearing the scouts; the wagon goes round by the ford.

## v0.12.0 — 2026-10-29

Needs hpastar v1.3.0, the module astar renamed (kjkrol/hpastar#5: one `Solver` over a
`graph.Implicit`, asked through a `Search` a goroutine, HPA* where the graph has a `Layout`).

**Long routes climbed over a hierarchy of the board's cells** (2026-10-29, branch `feat/hpa`,
`doc/plans-perf.md` „HPA*", etap B; hpastar v1.3.0's `Solver` with a `Layout` (HPA*) and its
`Search`)
- Added: navigation plans a route whose ends lie `Hierarchy.From` cells apart or more (64 by
  default) over a hierarchy of clusters of the board's cells kept for its units' class (the
  domain and the body, its feet left out; four classes at most, the least lately asked let go):
  levels of clusters, entrances on their borders, the cheapest ways and their trees between
  them, an abstract search on the level the route's length allows and the route walked down
  the trees only as far as a chunk of 64 steps. A party sent by one MoveTo still reads its
  field, a short route and a route round learned cells are searched as before, so the crowds'
  routes are unchanged. `navigation.Hierarchy{Side, From, Off}`, `Plugin.WithHierarchy`,
  `Read.Hierarchy`; the cluster's side is the world's sector in cells where the sectors span
  whole cells of a square grid, else 16; `Off` searches every route. board/topography climbs
  from 32 cells.
- Added: the hierarchy holds only the levels of cells the class stands on, and a cell's
  clusters, with its ring of one cell, are built again where its passage moves (the board's
  `CellPassage`); a tick builds the hierarchy not ready that was asked for latest, asked for or
  not, by 75,000 steps of hpastar's work (about 2.5 ms), the same on every machine, a route
  searched meanwhile, and a change rebuilds the clusters above it only as far as it reaches.
  `pathfind.Hierarchy`: one finder builds it, every router asks it through a `Search` of its
  own, so the pool shares it.
- Added: a target no route reaches is given up for the nearest free cell without a search for
  every cell round it (`NearestFreeThrough`, the hierarchy's reach), under cells and bodies
  alike. `Counts.Climbs` and `Counts.Builds`, on the panel's line.
- Changed: the routing runs every tick, so a hierarchy grows while nobody asks.
- Removed: an idle goroutine wiping the stamps of the routers idle that tick (`Finder.Wipe`):
  hpastar v1.3.0 clears a slice of them every search.
- Improved: `Routing_Path` 12.3 → about 1.9 ms, a long route asked chunk by chunk
  (`Routing_Long`) 27.5 → about 3.7 ms (3.4 climbs and 1 search where 4.4 searches were; one run
  a side against v0.11.0, then against the first cut of this branch), a build tick about 2.5 ms,
  a changed cell rebuilding its cluster alone where its neighbours come out the same, the field's
  fill and `Routing_Group` as on v0.11.0; the climbed routes cost 1.01–1.05 of the cheapest. New benchmarks: `Routing_Long`,
  `PathFinder_Hierarchy/{build,find,rebuild}`, `PathFinder_Terrain/levels`. Nothing is saved:
  a hierarchy is built again after a load.

## v0.11.0 — 2026-10-29

**The board's passage, counted apart from how it looks; navigation's counters** (2026-10-29,
branch `feat/passage`, `doc/plans-perf.md` „HPA*", etap A)
- Added: `board.BoardRead.Passage()` and `CellPassage(c)` count only the changes to what a step
  over a cell reads: whom its ground and the way across it admit and at what pace, whether they
  are solid or graded, how the way runs (its kind, width and links), what is built over it, and
  its heights (`BoardWrite.Touch`). `Version`, `CellVersion` and `Changes` still count
  everything. A cell's passage is kept as a hash by ordinal, worked out for the cell a write, an
  effect beginning or ending, or a change of what is built touches, and counted only where it
  differs; a touch always counts; the cells made (afresh or by a load) or a `SetAll` count every
  cell at once. `cell.TerrainMap.Passage` is its Version. A `cell.Mobility` may rest only on
  what a Step carries, since the board counts only that in a cell's passage.
- Improved: navigation keeps its answers, the groups' fields, the ground steps it read
  (`flatStep`) and its check of the routes under way while the passage stands. The forest
  swaying in the wind, a cell painted anew and snow keeping the paces let none of them go; ice,
  a wall, a bridge or a shaped relief do, as before. The routers' flat steps are still cleared
  every Update by `Finder.Reads`.
- Added: `navigation.Counts{Searches, Walks, Fills, Climbs, Builds, Expansions}`,
  `Read.Counts()` (the routers' and the traffic's together, read between ticks; `Climbs` and
  `Builds` stay at none while navigation keeps no hierarchy; `Expansions` counts the nodes the
  searches expand) and `Read.Reporter()`, the telemetry panel's line "Routes: searches N, walks
  N, fills N, expansions N"; board/topography shows it.
- Benchmarks: within noise (`Routing_Path` +2.1% of the median over 30 samples a side; the
  hashing never in a timed path); on the Madeira probe the same arrivals to the tick, a long
  route three searches (its chunks), and the wind's crossing moving `Version` but not
  `Passage`. Two measuring traps noted in the gram-perf skill: the base's boosted first round
  and transparent huge pages.

## v0.10.0 — 2026-10-29

**Marching in formation: a column over the field** (2026-10-29, branch `feat/column`,
`doc/plans-perf.md` „Kolejka i pole grupy", etap 4)
- Added: `navigation.March{Cell, To, At, Level, In}` sends the selected units the player owns,
  or the entity giving it, as a `MoveTo` does, in a `Formation` their orders keep (`Shape`,
  `Spacing` in bodies, `Closed`, `Slack`; `ColumnOf(spacing, closed, slack)`; the shapes
  `NoFormation` and `Column`; a shape the plugin does not know goes as a MoveTo, said once in
  the log). The plugin binds no key to it.
- Added: the column. Every update the coordinator lays a formation out off its party's field
  (a formation reads the field from a party of two): its members in the order of the cost of
  the way to the goal, read unbroken from cell to cell (`MoveOrder.Place`, 1 the head,
  `AheadOf`, `Lag` in world units and never more than the straight way between the two).
  Within two rooms of the one ahead (`spacing.Room`: a body and its gap, times the spacing)
  and with it within a quarter turn of its way, a member keeps that one's pace, braking to stop
  a room short; its wait on it is no stall. A member the formation keeps (paced, or the head
  waiting) counts as trailing to the touch, so the crowd behind it trails it as a queue
  instead of going round, and a member trails nobody behind it in its formation. The head of a
  `Closed` column waits while the widest gap between two consecutive members, wider than
  `Slack`+1 rooms, is closing (`Gap`, `Narrowest`, `Closing`), a second more once it stops
  (`Patience`), never for good and never while someone is refused its cell; meanwhile its
  members count no stall (`HeadWaits`). An open column breaks up where the ground parts it,
  each member still at the pace of the one ahead. On board/topography's plateau the 30
  highlanders sent as one closed column all reach Pico do Arieiro, the last at 340 s of game
  (an open column 330 s, a MoveTo 291 s), where a column of the first cut lost every order at
  the rim's mouth.
- Changed: a step aside keeps the formation. A v0.9.0 save does not load (the order grows).
- Benchmarks: `Benchmark_Navigation_Tick/column,entities=1000` (the crowded scene sent as one
  closed column: 2.8 ms a tick against the grouped scene's 4.8, the crowd paced behind its
  head pressing the wall's gap less); the older rungs and `Routing_Group` within noise.

## v0.9.0 — 2026-10-28

**A group's routes come off one field** (2026-10-28, branch `feat/field`, `doc/plans-perf.md`
„Kolejka i pole grupy", etap 3)
- Improved: the units of a `MoveTo` that sent four or more (`MoveOrder.Party`, set as the
  MoveTo is carried out and kept through queued goals and a step aside; a party thinned by
  arrivals still counts as sent; `fieldParty`) read their routes off one field of the way to
  the group's goal — a Dijkstra from the goal's cell over
  the cells and their levels, every step into a cell checked and priced by the same `step` the
  planner takes out of one (`pathfind.Field`, `Finder.FillField`, `Finder.Walk`) — filled once
  an order and again when the board changes, instead of a search a unit and a search a bump; a
  bump reads the kept answer or the field. A unit's last leg to its own cell beside the goal is
  searched from
  the level it stands on. The fields are kept beside the kept answers (`spacing.Fields`: eight,
  the least lately asked for let go first, all let go with the board's `Version`, a field filled
  again after the board changes taking the place the last one held); the first router of the
  pool fills, the others wait. Walks are kept answers like searches: a question asked again
  over the same board is a lookup, walked or searched; only a miss walks the field, and a
  failed walk searches. A unit with cells learned to go round, in a smaller
  party, giving way with goals queued, off the field, on a board past `1<<18` cells or with a
  finder that sees the others searches as before. New benchmarks: `Benchmark_Routing_Group` (32
  units to one goal), `BenchmarkPathFinder_Field/{map,relief}` (one fill against one search),
  `Benchmark_Navigation_Tick/grouped,entities=1000` (the crowded tick as one group).
- Changed: under `CellSpacing` a `MoveTo`'s orders carry the point it was given for (its cell's
  middle without one), as under `BodySpacing`, so the field's key reads it from either.
- Changed: `MoveOrder.Party` is how many orders the MoveTo that gave one sent, 1 for one alone
  (a party counted every Update by a map over the living orders cost every `Navigation_Tick`
  rung +2%). A v0.8.0 save does not load.

## v0.8.0 — 2026-10-28

**A queue: a groupmate going my way is trailed, not gone round** (2026-10-28, branch
`feat/trail`, `doc/plans-perf.md` „Kolejka i pole grupy", etap 2)
- Added: a `Touch` tells whether the other lies `Ahead` of the unit on its way (within a
  quarter turn of the way its route leads it next, or of its facing without a route), moves
  `Along` that way, is routed the `SameWay` too, is `OtherTrailing` someone itself, and stands
  `NearMyGoal` (within two cells of the unit's goal); its new words are `WalksMyWay` (the one
  in the unit's way goes its way: under an order, not giving way, ahead of it on a route
  leading its way, and moving along or trailing someone) and `Groupmate`. Two units are never
  ahead of each other.
- Added: `Trail{Of}`, an entity's own command aimed at the touch's subject: the unit goes no
  faster than the one it trails goes its way (`bodyKeeping.Steer` asks at most their ground
  speed along its way over its own share). The trail holds while the unit strikes, rests
  against or has within a body's width ahead the one it trails, who is under way (moving, or
  trailing someone itself) and still lies ahead of it, for `TrailMemory` (0.5 s) after that;
  its wait on them is no stall while they are under way, 30 s at most as a safety, and a dead
  queue unwinds as the trails lapse, link by link. A queue goes at the lawful pace of its
  head, the pace passed down from one trailed to the next. Under `CellSpacing` a tail follows
  a crawling groupmate through the only way without a stall, and goes round one that stands or
  is halted.
- Changed: the default crowd rules trail a groupmate walking the unit's way before `Blocks →
  Detour`; a groupmate crawling down a rim or standing in a queue behind one is no longer
  detoured round into the group. `InTheWay` asks that one of the unit's group lies ahead, and
  `ClearsTheWay`, `Blocks` and `GoalTaken` with it: a unit struck from behind or beside by one
  of its group no longer goes round it (a stranger or an ally of another group there is gone
  round or passed as before). `ReachedTheGroup` asks `NearMyGoal`: the group is
  joined round the unit's goal alone, and a groupmate that gave up on the way is gone round,
  not joined. Thirty highlanders sent down the plateau of board/topography by one `MoveTo` lost
  27 orders in the queue at its rim, 13 of them stopped 35 cells short when one gave up; now
  all thirty get down and arrive.
- Changed: `MoveOrder` carries `Trailing`, `TrailFor`, `Trailed`, `TrailPace` and `Way` (the
  way its route led it as the traffic last drove it); `bodies.Body` its `Share`, `MaxSpeed`,
  `Trailing`, `TrailPace` and `Way`. A save from before does not load.

## v0.7.1 — 2026-10-28

**A unit crawling lawfully is no stall; the pace of the step it takes** (2026-10-28, branch
`fix/stall-pace`, `doc/plans-perf.md` „Kolejka i pole grupy")
- Fixed: a unit walking as slowly as the ground lawfully lets it (down a rim at a share of 0.05)
  was judged stalled by a quarter of its body a second, bumped its route five times over and
  gave its order up where it stood; the headway BodySpacing asks within `StallAfter` is now a
  quarter of what the ground lawfully allows, at most a quarter of the body, so open ground
  judges as before; a step the ground refuses counts no stall. Thirty highlanders sent down the
  plateau of board/topography lost every order at its rim; their leaders now get down.
- Fixed: the board priced a unit's pace by the slope toward the neighbour nearest its heading,
  so a unit turning on the spot at a rim swung between its route's gentle step (a share of
  0.28) and the steep neighbours beside it (0.03), and crawled the last cell to its spot on a
  summit at the share of the steepest side. `unit.At.Next` is the cell whoever leads a unit
  steps it into — navigation its route's next cell, the driving the cell ahead, its own cell for
  the walk to its spot within it, 0 while nobody leads it — and the pace reads the slope of
  that step while the heading lies within a quarter turn of it: a step within the cell is on the
  level, as the planner prices it.
- Breaking: `unit.At` grew a field, so a save from before does not load.

## v0.7.0 — 2026-10-28

Needs astar v1.2.0 (a search's states in arrays by an integer id, a hand-written heap, one
dictionary for the open and the closed, the same paths; the A* contract stated).

**A step's weight is a share of the top speed** (2026-10-28, branch `feat/pace`,
`doc/plans-perf.md` „Udziały tempa")
- Breaking: a kind of cell says the share of its top speed a unit keeps on it, `cell.Kind.Pace`
  in [0, 1] (`Paces` by domain, `Paced`, `PaceFor`), in place of `Cost` (1 and above, times as
  long) and `Costs`, `Costing`, `CostFor`; `cell.Floor.Pace` and `bridges.Spec.Pace` likewise. A
  kind admitting someone at no pace, or at a share over 1, is refused as it is defined.
- Breaking: how fast a unit goes is the game's `cell.Mobility`, given beside motion
  (`board.Plugin.WithMotion(m, mobility)`; `NewUnits` panics without one): `Pace(cell.Step)` is
  the share on a step onto a kind, on its level, for a domain, over the slope between the two
  cells' middles, 0 refusing the step; the factors multiply. `cell.DefaultHiking` is Tobler's
  hiking function cut at the flat: half the pace at a rise of 1 in 5, a descent never quicker
  than the flat, Air flying over. A game's own domain bits tell its classes of unit apart. The
  planner (a step's cost its length over the share, the heuristic the grid's distance), the
  board's pace (`steering.Pace.Share`, 0 where the step ahead is refused) and the driving (a
  refused step not driven, under gravity too) read one strategy, so what the planner refuses a
  unit never walks; a descent is never quicker than the flat, so `MaxSpeed` is a maximum.
- Breaking: `board.Map` keeps the geometry alone, `Rise(from, to)` in place of `Climb`, `Least`
  and `Slope`; `topography.Config.Climbing` and the package `plugins/topography/relief` are
  gone; `pathfind.Slopes` is `Pacing`; `spacing.YieldClimb` is `YieldShare`: a step aside is
  given way where its slope leaves the unit a third of its pace on the level, so a flat forest
  is stepped into and a cliff is not.
- Breaking: a save from before holds costs where shares are read: it loads, and the first step
  panics naming the kind. Start the game afresh.
- The demos: navigation/hex and square give `cell.DefaultHiking`; board/topography walks by its
  own `madeira` (the plateau's units highlanders climbing to 2 in 1 where the walkers stop at 1
  in 1, up or down, the hawk over all); board/custom-map keeps its hills' heights in its map and
  their climb in a mobility of its own; rules/effect's snow slows a walker to a third and carries
  the witch at full speed, ice to a half.
- The planner keeps a cell's share on the level across searches by the board's version, as it
  keeps its answers (`Finder.Searches` counts the searches); a step aside's slope gate costs
  nothing on a flat board.
- `plugins/navigation/testdata/routes.golden` pinned anew: a descent is no longer cheaper than
  the flat.
- Measured (`main` v0.6.0 with astar v1.1.3 against the tree with astar v1.2.0, alternately on
  an idle machine, the lower of three rounds; `BENCHMARKS.md`): `Navigation_Tick` crowded 1,000
  walkers 8.83 → 7.93 ms (−10%, at `BENCHTIME=200x`), crowded 100 −11%, open 100 −8%, open 1,000
  within noise; `Navigation_Path` −2.5%; `Routing_Path` 15.8 → 15.2 ms, `Routing_Routes` 255 →
  211 ms on one goroutine (−17%) and 87.8 → 75.8 ms on the pool (−14%); `PathFinder_Terrain`
  −20…−22% (cells 6.78 → 5.27 ms), its new `relief` rung, the hiking function asked for every
  step, about 9 ms. The standing pass pays the strategy a walker a step, the hiking function
  over the rise to the cell ahead: `Board_Altitude` and `Gravity_Standing` +9…+10% at 1,000
  walkers on a relief (367 → 404 µs), within noise at 100.

## v0.6.0 — 2026-10-27

Needs aabbworld v1.19.0 (kjkrol/aabbworld#24: `Cone.Heights` and `Cone.Bend`, the scan's cone
query, its slabs and the relief walked with SIMD) and ceremony v0.3.2 (kjkrol/ceremony#4:
`host.PairRules.For`).

**Sight in SIMD and only where it is read** (2026-10-26, branch `perf/sight-simd`,
`doc/plans-perf.md` „SIMD w widzeniu")
- Breaking: vision scans only the observers something reads — those a hosted rule of a
  `Sighting` is for (they play the rule's role), those carrying `SightOutline`, and those carrying
  the new marker `vision.Watched{}`, which a game puts on a kind whose `Sighted` it reads itself;
  `Plugin.WithScanAll()` scans every observer; a log (`WithLog`) reads nobody and shows what is
  scanned, so navigation/square and hex log nothing (no one reads their scouts). An observer no
  longer read has its `Sighted` cleared once and no `Sighting` dispatched. Whether a rule is for
  an observer is ceremony's `PairRules.For` of its tags. The views drawn on the GPU read no scan.
  board/topography's 37 relief scans a tick are gone: nothing there reads them. Breaking too:
  `vision.NewScanSystem`, exported and unused, is gone.
- Sight over the topography reads the relief's corners inside aabbworld's scan (`Cone.Heights`
  over the relief's own heights, re-read every scan, wrapping as the world does, the world's
  curvature as `Cone.Bend`) in place of calling the relief's `Along` ray by ray: the same
  sightings to the last bit (`Vision_Relief`: `along` keeps the old path to compare). Grounds
  without a lattice (hex boards, a game's own) go through `ground.Profile` or a sample every
  `WithGroundStep` as before.
- With aabbworld's cone query, its slabs and the relief walked four rays at a time (the start-up
  log, `gram: SIMD on`, names the sight beside the collision sweep):
  `Vision_Scan` 100 observers 79 → 73 µs (serial 129 → 106), 500 observers 295 → 249 µs (serial
  596 → 484); `Vision_Relief/profile` 1.76 → 1.21 ms, at 15 Hz 774 → 495 µs; with outlines 2–11%
  less. The ground sampled through callbacks (`step=cell`, `step=50m`) is 2–6% slower in the SIMD
  build with the scan in parallel alone — on one CPU 2–4% faster, in the plain build within 2% —
  the AVX2 kernels on every hyperthread lowering the clock for the scalar callbacks; grounds with
  a lattice no longer take that path.
- Benchmarks scan all (`WithScanAll()`): `Vision_*`, `Board_Terrain`.

- Fixed: a picture in layers drew vision's views in its outer layer alone (the whole frame at
  60%), the layers drawn after covering them: a cone's edge was seen only round the frame's
  edges, thick and blurred, and gone where the middle layer begins. The views are drawn in
  every layer, the sight baked once a frame; a Direct's Draw runs once a layer, so what its
  Compose gathered serves every one (`render.Direct`).

**The controls screen** (branch `fix/hot-corners`)
- Breaking: the shortcuts scene is the controls screen, `players.ControlsScene`, `ControlsName`
  (`gram.controls`) and `ShowControls` (K, labelled "Controls"), laid as the settings screen is:
  the title in a framed panel at the top, a framed section a group ("Game", a plugin each,
  "General") with a heading and a line a binding, the trigger in a column and what it does
  beside, wrapped past 300 px, in as many columns as the width takes, scrolled where they do not
  fit. One layout serves both screens (`menu.go`). The game's `Props.Description` is shown
  nowhere any more.
- `render.DefaultLargeFont`, a title's, is Go Bold at 28 (was 20): the settings screen's own
  theme is the default theme now, and both screens are drawn in it.

**Hot corners, the minimap's click, macOS** (branch `fix/hot-corners`)
- `ui.Element.Passing`: the pointer passes through the element and all in it to whatever lies
  under, a button or a control inside aside. A HUD laid over the picture covered it: a label, a
  picture and a Blank are hit over their whole box, so the player's picture under was covered —
  no edge scroll, no wheel, no click there — though the cameras' zones are drawn over the HUD.
- The atmosphere's `TimeOfDay`, `Date`, `Weather` and `Bar` pass the pointer: the top scroll strip
  works under the bar. The bridges' `Reason` passes too; the demos' PAUSED word likewise.
- The minimap's compass passes the pointer and hides with the minimap (`Write.Show`): laid over
  the minimap in its box reaching the screen's corner, it took every press (a click on the
  minimap never reached `cameras.CenterAt`, promised since 2026-10-19), the wheel, and the corner
  zone under it even where the circle left it uncovered. The scene test lays the compass as the
  demos do.
- The engine switches full screen at the window's next pass, on the thread that owns the window
  (AppKit takes it on no other); `GRAM_FULLSCREEN` works on a Mac, where the window's config
  carries no full screen. The controls screen names the platform's key: `control.FullscreenKey`,
  the engine setting Ctrl+Cmd+F (the window's own menu) on a Mac, where the system keeps F11.
- The mouse look while riding works where the window gives no deltas for a caught cursor (macOS:
  gogpu's pointer lock is a stub there): the look follows the cursor's place, which stays visible
  and stops at the screen's edge; a window that does give deltas is noted at the first and never
  falls back. Where the window fills the screen, a cursor reported on the far edge (Cocoa's flipped
  origin puts the bottom row at the height) counts as the last row.
- `GRAM_INPUT_LOG=1` logs the cursor's place, the window's sizes and flags once a second and every
  click, to read what the engine sees on a platform at hand.
- The cursor out of the window scrolls nothing: the engine reads the window's leave and enter
  (gogpu's `PointerLeave` and `PointerEnter`, on every platform) into
  `control.InputEvents.CursorInWindow`, and the players' handler takes nothing of the cursor's
  place while the window has it not. The scroll ran on when a flick of the mouse left the window
  through a strip, and in full screen on one of two monitors.
- The scroll zones reach the window's edge in every mode: the dead strip at the edge
  (`control.EdgeDeadZone`, 10 px, the hack for the above) is gone, so a cursor pinned by the
  monitor's edge on a window touching it scrolls at full speed. Breaking: `EdgeDeadZone`,
  `Context.FillsScreen` and `InputEvents.WindowFillsScreen` are gone; a handler fed by hand (a
  test, a probe) says `CursorInWindow: true` for the cursor's place to count — a zero
  `InputEvents` has no cursor, so a probe never turns the world from (0, 0).
- A game may let the right button grab the world and drag it (`cameras.Config.Grab` for the
  defaults, `Keys.Grab` for keys of its own; off by default, on in board/topography and
  board/flat): past a click's slop, yielding to whatever else takes the right drag. For that a
  binding may yield (`control.Binding.Yielding`: it fires only when no other on its trigger
  built a command; `Player.Bind` takes one beside a plain one), the click's slop is
  `control.DragSlop` and `Context.Dragged`, and navigation's right drag turns the selected units
  only while the player has any (`selection.Read.Any`): with nothing selected the drag grabs the
  world, with a selection it turns the units, a right click sending them as before.
- The corners turn the world in pairs across the diagonals (`cameras.Keys.CornersTurn`): the
  bottom-left and the top-right anticlockwise as Q, the bottom-right and the top-left clockwise as
  E, so the world under the cursor slides along the top or the bottom edge towards the middle; the
  bottom corners turn as before, the top ones the other way round (they turned as the corner under
  them).

**The camera behind a unit on an arm, V without C, the zones' opacity** (branch `feat/camera-arm`)
- The camera behind a unit is held on an arm the game sets (`cameras.Config.Arm`, saved as
  `Settings.Arm`, the command `Hold{Arm}` from the settings screen): `Pitch` degrees over the
  ground in perspective (5 to 89, `DefaultArm` 30), `Distance` cells (0.5 to 8, 2), `Aim` of
  the unit's height over its feet the camera looks at (0 the feet, 1 its top, up to 3: the
  higher, the lower the unit on the screen), and whether the player may tilt it with the mouse
  (`Tilts`) and draw it in and out with the zoom keys and the wheel (`Zooms`): a Zelda, a racing
  game or a Warcraft camera by three numbers, the player's hands on or off. The settings screen
  lists them under Cameras: "Tilt behind the unit" with the pitch beside, "Zoom behind the unit"
  with the distance beside (each slider live while its switch is on), "Aim behind the unit". V
  goes round Centred → Behind → Inside → Centred (`Ride`). The camera behind a unit is the
  perspective's alone: V takes a camera in the orthographic view into the perspective, and
  letting go (C) gives the view it came from back with its scale and its stick
  (`viewCamera.tactical`, saved with the camera, which is saved as "stick 4" now: a camera saved
  before begins afresh); a camera whose Config reaches no perspective is fastened behind nothing
  and binds no V (navigation/hex and navigation/square lose it); Tab, R and F hold where the
  hand is free alone (`In(camera.Free)`), Q and E turn the camera round the unit.
- Third person as two sticks, the keyboard the unit's and the mouse the camera's: behind a unit
  W, S, A and D walk it the way the screen lies (`driving.Compass` `In: camera.Behind`, its
  `Toward` turned by the camera's heading, `camera.Headed`, in the hand; `Toward.Sprint` with
  Shift), the unit turning to face its way, and the mouse turns the camera round it
  (`cameras.Look` `In(camera.Behind)`, the keeper's `orbit`): the view holds while the unit
  stands and a second after the mouse moved, and comes back behind the unit as it walks on. The
  arrows a tank's behind it. The mouse up and down tilts the arm where `Arm.Tilts` lets it, under
  the tactical pitch floor too (the floor taken back on letting go). Space jumps riding and
  behind. The cameras' scroll keys hold where the hand is free (`camera.Free`); the cursor is
  caught behind a unit as it is inside (a `CursorMove` reaches the player wherever the cursor
  is); the controls screen is titled "third person" there. look/material's own tank on W, S, A
  and D holds where the hand is free (`camera.Free`), the defaults driving behind.
- V works with the camera loose: `selection.Plugin.RideKey` (V among its DefaultBindings, held
  `In(camera.Loose)`) builds `cameras.Ride{Camera, Entity}` of the one unit chosen, and the keeper
  fastens the camera Behind it at once; a fastened camera goes round its own. C from behind or
  inside a unit goes Centred over the chosen unit; from Centred it lets go as before.
- The demos whose units start under orders (a target from the map, a patrol) start them
  selected no longer (`selection.Allow{}` on the player's side: board/atlas, flat, custom-map
  and topography, look/light, navigation/square and hex, rules/guard); a unit is chosen with a
  click before C or V. navigation/spawn, rules/dialog and start/split-screen keep theirs.
- The zones and the pointer's pans hold only where the hand scrolls: `camera.Free`
  (`Loose | Centred`) gates the edge, the corners, the middle drag and the grab, and the zones
  are drawn there alone; behind or inside a unit an edge neither scrolls nor lets go of the
  fastening. `Outside` stays every How but Inside (Q/E); R/F and Tab hold where the hand is
  free.
- The zones' opacity: "Zones opacity" on the settings screen beside "Show the zones", live while
  it is on (`cameras.ZonesOpacity{Opacity}`, `Settings.ZonesOpacity`, `DefaultZonesOpacity` 40 of
  255, `LeastZonesOpacity` 5%). For that a Range may lie beside a Switch (`control.Range.Beside`,
  the settings screen laying the slider in the switch's row) and an element may be live only
  while a function says so (`ui.Element.Live`: else drawn dimmed, the theme's text, borders and
  marks at half their alpha, and passed by the pointer).
- board/topography starts its telemetry panel with the basics as every demo does (it forced
  everything).

**Shaders on Metal, naga v0.20.3** (branch `fix/hot-corners`)
- Fixed: on a Mac every demo panicked at its first pipeline ("metal: shader module has no WGSL
  source"): wgpu's Metal backend translates a shader module's WGSL to MSL and takes no SPIR-V,
  and gram handed every backend the SPIR-V it keeps on disk since v0.5.0. The SPIR-V goes to
  Vulkan alone, which takes it as it is; Metal, DX12 and GL get the WGSL (`render.UseDevice` is
  told the backend gogpu names, a headless device asks its adapter). The shaders a stage made are
  compiled at once, as many as there are CPUs (`render.Prepare`, `gpu.CompileAll`), which a
  first start and every start on Metal feel: board/topography's shaders and uploads 810 ms one
  after another, 255 ms at once on 8 CPUs, 17 ms from the cache (45 ms read one after another).
- naga v0.20.3 (was v0.19.0): a module-scope vector `const` in a runtime expression, `+=` on an
  element of a local array and `all()`/`any()` work, `render/internal/gpu/compile_test.go` guards
  them; a `var` without an initialiser is undefined still (its OpVariable has no initialiser).
  wgpu's write at an origin still spoils the texture left of it, so a big part is still drawn
  into place from a texture of its own; a whole texture's write no longer submits a command
  buffer of nothing after it.

**The benchmarks measured anew** (2026-10-27, `main`)
- `BENCHMARKS.md` holds the numbers at v0.6.0 alone: every benchmark measured again (the median
  of 5 runs, `make bench-save`, the later benchmarks of a long run measured again apart, the
  machine warm by then), CPU profiles of the main ones, the demos' frames and collector at
  1920×1080. What each stage measured, with its method and date, moved whole to
  `doc/benchmarks-history.md`, which `doc/plans-perf.md` names where it cited those numbers.
- Removed: `Benchmark_Board_Island`, `Benchmark_Board_Shadows` and `Benchmark_Board_Shores`,
  planning only since the light plugin (~0.1 µs a frame); the island's frame is
  `Benchmark_Frame_Topography`.

## v0.5.0 — 2026-10-25

Needs aabbworld v1.18.0: its geometry in float32, a box 32 bytes; two boxes overlapping within
float32's rounding touching, not pushed; `collide.Handler.Touch` handing the share of a push;
`SIMD()`. Built with `GOEXPERIMENT=simd` and run on a CPU with AVX2, the
collision's pair sweep tests a crowded cell eight boxes at a time, finding the same pairs; a game
logs when it starts whether it does (`gram: SIMD on` or `off`).

**The world's numbers in float32** (2026-10-25, branch `feat/aabbworld-float32`)
- Breaking: every number of the world's geometry and of the screen is a float32, as aabbworld's
  and the GPU's: `world.Position`, `Velocity`'s `Value` and `Side`, `Z`, `Drift`, `Eye`, `Lie`;
  `camera.Camera`'s `MoveTo`, `CenterOn` and `Translate`, `camera.Detail`; `control.Context`'s
  `Wheel` and `Resolution`, `Edges.Depth`, `CornerSide`; ui's sizes (`Size`, `Fraction`,
  `Margin`, `Padding`, `Border`, `Share`, `Fixed`); `world.Scale`, `sector.Band`; the steering's
  `Steering`, `Course`, `Driven` and `Pace`; `collision.Field.Overhang`, `Band`, `Contact`,
  `Physics`; the board's `ground.Heights`, `Cover`, `Profile` and `Surfaces`,
  `grid.Grid.CellBounds`, `grid.Shape`, `board.Shape`, `board.Map.Top`, `cell.Floor`, `Wall`,
  `Rail`, `cell.Kind`'s `Height`, `Veil` and `Sway`, `unit.Mover`; `vision.Sight`,
  `Transparency`; the bullets' `Body`, `Flight`, `Shoot.Power`, `Burst`; gravity's `Pull`,
  `Body` and `Landing`; `minimap.Config.Reach`; the bridges' specs and rules;
  `air.Weather.Sight` and `Visibility`, `climate.Config.Horizon`, `weathering.Config.Swaying`;
  the heights a map is built from (`board.Level.Heights`, `ground.MeanOfCells`, the
  topography's `Seed` and `SetHeights`, `water.Drain` and `Carved`, the depths, widths and
  meander of `water.Config`, `network.Node`'s `Width` and `Fade`). Costs and time ratios stay
  float64 (`cell.Kind.Cost`, `grid.Grid.NeighborCost` and `Distance`, `board.Map.Climb`, `Least`
  and `Slope`, `relief.Climbing`), as do the water gathered (`water.Network.Gathered`), a
  setting's value (`control.Range`, `ui.Slider`) and how often sight scans
  (`vision.WithFrequency`).
- Breaking: a save made before does not load, goke refusing components of another size
  (`world.Base` 104 → 52 bytes); the plugins' resources would load as they were.
- What sums works in float64 and answers in float32: the board's cover and the relief's profile
  along a ray, the relief's ground at a point, the draining of a relief, the mean of the cells
  round a corner; the ortho camera keeps its stick in float64.
- What compared coordinates to 1e-9 goes by float32's rounding (`internal/f32.Eps`): a shot
  stopped at a closed edge, a heading's guards in navigation, a unit snapped onto its spot, the
  cells under a box on a hex board, a bridge's ends, the cells a relief's corner is the mean of.
- A map's relief is read as float32, as the topography keeps it; the hex routes among equally
  short ways may go by another cell, the cells' middles rounded.
- `Benchmark_World_Tick` 5,000 entities 43.6 → 37.3 µs (−14.5%), 1,000 10.2 → 9.4 µs;
  `Collision_Tick` 4–14% less (5×5 boxes over 20%: 2.95 → 2.55 ms); `Sectors_Expanse` 13% less,
  a third fewer allocations; `World_Publish` 7–12% less; `Navigation_Tick` 3–6% less; sight
  0–5% more, aabbworld's rays reading float32 heights.

**A unit struck, not pushed along** (2026-10-25, branch `feat/aabbworld-float32`)
- Breaking: a `collision.Physics` without a `Mass` weighs its box's area, not 1, and
  `collision.DefaultMass` is gone. A small unit striking a big one loses nearly all its speed
  along the normal, a big one striking a small one hardly any.
- A push apart is shared by weight: collision hands aabbworld each pair's share, the lighter
  side moved the further (it was half each). A side held over ground that does not take it gets
  none, in place of a push doubled and the held box put back.
- What an impulse takes from a steered entity's speed stays taken: collision lowers its
  `steering.Course` `Speed` in the same share, and its steering sets off again from what is
  left, by its `Accel`; it gave the speed back the next tick. The ground's walls too: a unit or a
  hero pressing into a wall holds no speed, one sliding along it goes on at what it kept.
- A contact at rest leaves by the face the two touch at (`Contact.Normal`, `Meeting.Normal`), as
  a struck one does, not along the line between their middles.
- Navigation: a unit never moves into one it touches, struck or at rest. Facing into them it
  turns on the spot, a way straight through them leaves it standing till navigation's last word,
  and a turn that would swing it through them goes round their far side.
- In a lane with no way round, a unit moves the one standing in it 0.09 instead of 6.52; with no
  rules of `Touch` it stops at the one in the way (1.07, the two of a weight) instead of pushing
  it to its goal. The Madeira demo's 36 units, all of a weight, sent to one cell push each other
  790 times instead of 1,800 in the first 100 s, the standing ones moved 9.0 instead of 14.2.
- `Collision_Tick` 2–5% more, each impulse reading the steering's course and each pair weighing
  its share; `Navigation_Tick` as it was.

**The renderer's boundary** (2026-10-23, branch `feat/render-boundary`)
- Breaking: the device is render's own, `render/internal/gpu`; the engine reaches it through
  `render.UseDevice`, `render.Windowed`, `render.Present` and `render.Submit`, a test that draws
  readies it with `gputest.Need(t)` from `render/gputest`. `Image.Texture` is gone.
- A stage is readied before its first frame (`render.Prepare`): every shader made is compiled,
  every deferred fill done, every texture written before the device put on it, and a frame drawn
  and thrown away, for what is baked, laid out or built as it is first drawn; the world's time
  starts after it, so the first frame no longer catches up five ticks. `GRAM_FPS_LOG=1` logs the
  readying and the first three frames. The window's device is promised before the first stage's
  Init, so a draw from an Init is an error rather than a device of its own.
- A shader's SPIR-V is kept on disk and read back the next time (`os.UserCacheDir()`'s
  `gram/shaders`, named by the WGSL and naga's version; `GRAM_SHADER_CACHE=off` keeps none, a
  folder keeps it there): naga no longer translates every shader at every start, nor wgpu
  parses its WGSL again. Readying board/topography 899 → 574 ms the first time, 323 ms after
  (the shaders 601 → 34 ms), look/sky 744 → 426 / 200 ms, on an Intel UHD 620.
- What is drawn can be published once a frame, after its ticks, and swapped before it is drawn
  (`plugin.Publisher`, `render.Buffered`; the engine finds publishers among what it tracks, what
  is drawn and the scenes' drawers, and its `Frame` updates and publishes, for tests).
- Breaking: the looks' rules are the world's: `world.Rule`, `world.Rules`, `world.Own`,
  `world.Over`, `world.As`, `world.Swap`, `world.With`, `world.Show` (were `render`'s).
- Breaking: render no longer depends on goke (a test keeps it so). `render.Drawer` is gone and
  no drawing type has `Init`: a `Renderer` draws, a `Reporter` reports, a Source composes, a
  Picture draws its world, and the Composer readies nothing. What reads the world is a
  `plugin.Bound`, readied once by the engine; `game.Scene.Drawers` returns `[]render.Renderer`,
  so a picture or a source listed in a scene no longer compiles (the engine's check is gone).
- The world's entities are published once a frame and drawn from what was published: the looks'
  rules run once for every camera's sight together, not once a camera (none where a scene has
  no rule), and each entity some camera sees is kept in 80 bytes (its box, heading, speed and Z
  in float32, its layers and how far their materials have run, a Lie apart, the light's mark);
  each camera draws through a copy of its view (`view.View.CopyInto`). `GRAM_FPS_LOG` shows the
  publishing apart. 5,000 boxes (`Benchmark_World_Draw`, new `Benchmark_World_Publish` and
  `Benchmark_World_Frame`), before → drawing + publishing: in full view 445 → 467 + 70 µs, a
  quarter 125 → 120 + 27, a twentieth 30 → 24 + 12, two cameras a quarter each 242 → 239 + 45;
  motion/collision 1.45 ms → 1.24 + 0.42. Done one after the other the copy is a price, meant to
  be paid on the ticks' side once the frame is drawn beside them.
- Breaking: `world.Lighting` marks an entity as it is published (`Mark(cur, i) uint16`) and lights
  it by the mark (`Of(mark, box, z, a)`); `light.Write.Of` takes the mark.
- What is drawn over the entities is published once a frame too: the selection's outlines and
  the box being dragged, the collision boxes, the cells held (their outlines with their heights),
  the bridges in hand, the views (their Show rules run once a frame, their outlines copied), the
  routes and goals (the route to a queued goal found as it is published, no longer as it is
  drawn) and the minimap's marks (at most 30 times a second, a deadline and a version; the
  minimap is drawn anew as they are). `world.Read.ViewFor` is a camera's view as the frame drawn
  was published, one copy a frame for everything that draws; `Read.Views` and `Read.InView` are
  the views as the last tick left them, for what publishes. New: `vision.Renderer.WithInView`.
- render lights the frame; the light plugin declares and publishes. The composer, given a scene's
  lights (`render.Composer.Light`, `render.Lights`), hands each part of a frame the sun and the
  lamps nearest its camera — the ground of a sharp-figures frame lit by the lamps too, which it
  was not —, lights what a source draws (`render.Frame.Lit`), lays the live shadows of what
  a source declares (`render.Frame.Cast`) once every source of the part has composed — the
  camera's own, of the frame drawn, where a sharp-figures frame drew those of the composition
  before or of another camera — and bakes the ground's shade first of the opaque pass. The
  light's math, its WGSL (`lightWay`, `lampLightAt` and their uniforms, render's library now),
  its baker and its caster are render's: `render.Distant`, `Lamp`, `Umbra`, `Beam`, `Casting`
  (`Patch`, `Silhouette`, `Baked`, `NoShadow`), `Shadowing`, `ShadowPolicy`, `Block`,
  `Lattice`, `MaxLamps`. The light plugin publishes `render.Lights` once a frame (the Baked
  blocks scanned once a frame, not at every composition of every camera; blocks beyond every
  band left out) through `world.Write.SetLights`; `world.Read.Lights` is what draws reads.
- Breaking: `world.Lighting` is `Join` and `Mark(cur, i) render.Shadowing`; gone:
  `light.Write.Begin`, `Of`, `light.Read.At`, `Casting`, the light plugin as a render source,
  `world.Read.Lighting`, `look.Renderer.WithLighting` (now `WithLights`). `light.Distant`,
  `Lamp`, `Umbra`, `Beam`, `Casting` and `ShadowPolicy` are render's; a shadow is of what stands
  from an altitude up a height.
- The ground is drawn as published too. The board publishes its cells once a frame, each of two
  buffers brought up to the board where a cell's version differs from the one it holds (a cell
  32 bytes, its kinds and way interned), and its renderer its grid's toggles; the topography its
  relief, a copy of the heights as their version moves, and its settings. What draws reads them:
  the board's tiles and covers, the painter, the kinds' shade, the terrain, the care's lines,
  the hexes, the billboards, the light's live shadows, the routes and the views
  (`board.Read.Drawn`, a `board.Drawn`; `board.Read.DrawnHeights`;
  `routes.Renderer.WithDrawnHeights`), and the sectors' view its bands, the cameras' zones and
  layers their settings. The terrain hands the frame the span of the heights it draws, a frame
  late after the relief changed before; the board's miniature is drawn anew as the sun's light on
  it changes visibly, never before; a sector's tints go to the GPU only as one changes.
- The sky is drawn as published too. The atmosphere copies once a frame the weather, its air
  masses where a patch changed since that buffer was drawn (`air.Dome.CopyInto`; the copies of a
  dome share its picture, `air.DomeImage`), the sun, the heavens, which workings go on and its
  Settings; the sky, the low clouds and what falls read only that, and so do the board's and the
  topography's ground, haze and swaying through `atmosphere.Read.DrawnAir`. The sky hands the
  frame the sun only where the composer has not lit it; the clouds' setters and the frame
  budget's lever write the Settings alone. New: `backdrop.Values.Heavens`, for a sky part's Feed.
- Breaking: `board.Atmosphere` and `topography.Atmosphere` ask for `DrawnAir()` (were `Air()`);
  `atmosphere.Read` gives both, `Air` the live weather.
- The screen is drawn as published too. A ui scene's drawer is a `plugin.Publisher`: once a frame,
  after the ticks, it reads where its pinned elements' entities stand and whether each picture
  shows them, every `ui.Text`'s words (a pinned label's for each of its entities), every
  checkbox's and slider's value and which elements are hidden, and the frame is laid, drawn and
  clicked as that says; an element put in since reads them as it is laid. A Text is read once
  a frame where it was read four to seven times; `GoToIt` moves the camera at the publish after
  the frame that laid it. A `ui.Drawer` that is a Publisher is published with its scene. A
  scene's drawers publish only while the scene is shown: a hidden one reads nothing.
- The telemetry's lines and reporters are read after the ticks while the panel is shown, four
  times a second and as the mode changes; the panel only wraps the last reading and draws it.
  The topography's cares are handed to its reporter as it swaps. The clock's HUD reads its line
  after the ticks; the moon icon shows the phase the atmosphere published; a minimap is aimed,
  and its compass turned, as published with its marks.
- Fixed: the HUD's weather said the weather of before one set while the clock stood.
- A frame is the engine's steps: the input, the simulation (the ticks and the publishing), the
  barrier, where nothing ticks or draws, and the drawing. On the barrier what was published is
  swapped in, the scenes shown are noted for the frame drawn, their drawers laid out
  (`game.Laying`: a ui scene's layout, its text measured and its pictures sized, there and no
  longer as it is drawn) and the last frame's times handed to what is paced (`plugin.Paced`,
  `plugin.FrameTimes`: the wait for the GPU, the simulation, the barrier, the drawing, the
  presenting). The cameras follow the frame budget there (`cameras.Plugin.Pace`), coarser only
  while the drawing's side holds the frames back, not the simulation. `GRAM_FPS_LOG` names the
  barrier and the waiting.
- A camera is drawn from a copy of itself (`camera.Snapped`: `Snap`, `Drawn`, `Origin`;
  `camera.DrawnOf`, `OriginOf`), taken as its feed is laid out on the barrier: the layers and the
  sharp figures crop the copy, never the camera the ticks move, and a relief camera's copy has
  its ground's extent frozen as it stood, the cage no longer read as it is drawn. What is kept
  for a camera (the world's views, the marquees) is looked up by the camera the copy was taken
  of. A minimap's outline of its camera's screen and its reach are published with its marks;
  what the marks are gathered round is a lens of the ticks' own.
- Nothing drawn reads the game as it ticks:
  - Vision's views are held back by the cover as it was published: the board's cover is walked
    as the observers are published, where it changed, and the drawing only sends it to the GPU.
  - A stage is readied before the barrier lays its scenes out, so its first frame is laid out
    there too; a ui picture drawn straight onto a screen it overhangs is laid at the screen's
    size, so drawing it resizes no camera.
  - What is shown after the frame's publish is published on the barrier: a ui scene's tree put
    in by `Replace` as the scene is laid out, the drawers of a scene shown since.
  - `world.Read.ViewFor` reads only the frame's Views once one was published: a camera the
    frame holds none of has no View, no longer the one the ticks keep.
- The next frame is ticked while a frame is drawn: its ticks and publishing run on a goroutine of
  their own, started as the barrier ends; the next barrier waits for them, swaps what they
  published in and takes the frame's input there, so what the input does is shown a frame later.
  A stage's first frame, the frame a stage switch shows its overlay in and every frame with
  `Props.Serial` (or `GRAM_SERIAL`, whatever the game says) set run as before. The game's pool is one short of the CPUs then, the drawing's
  thread left a core (`Props.Workers` says otherwise). `GRAM_FPS_LOG` notes how long a frame
  awaited its ticks. A minimap hidden still publishes where it looks, for its compass; a ui
  picture is drawn straight onto a target only at the size it was laid out at.
- A game's own board map shown: `examples/board/custom-map` (hills of the game's own, shaded by
  height, walked round and climbed slower) and `ExamplePlugin_WithMap`. The tests that draw skip
  where there is no GPU, so CI passes again; Codecov counts no coverage of `examples/`, `bench/`
  or `cmd/`.
- `Benchmark_World_Publish`, `_Draw` and `_Frame` name their cases by the boxes in view, a world
  of 50000 besides; publishing in parts on the pool, from the cameras' views or by the entities'
  indexes was measured and not kept (BENCHMARKS.md).

**The flat board drawn by the GPU** (2026-10-23, branch `perf/flat-gpu`)
- No tile is composed on the CPU any more. A flat board is laid on the GPU every frame out of an
  image of its cells (`look/tiles.go`): the sprites, the ways, the covers, what sways, the cells
  of a material, the light per pixel as each cell takes it, the sectors seen at their levels; a
  changed cell writes its block and its neighbours' alone. The minimap's board and a hex
  topography's tops are drawn by it whole from above (`look.Renderer.Whole`), the painter's ways
  over the hexes' tops as GPU instances (`Painter.DrawWays`, the curves, the glaze into the mix,
  the water running and glinting as before). `Benchmark_Frame_Flat` (new, 1440p, read back),
  before → after, measured apart: from above 11.5 → 13.4 ms, a cell changed every frame
  17.1 → 13.7 ms (4.8 MB → 55 KB a frame), isometric 17.6 → 13.8 ms. The cells of a material
  are no longer the plain pass's: it lays the others alone, the full pass the overlaid ones, which
  took back the ~0.7 ms the later stages had cost (measured back to back: from above
  15.3 → 14.0 ms, a cell changed 15.5 → 14.2, isometric 15.2 → 14.1).
- Where tiles overlap, on a hex board and round what sways, each tile and its covers lie over
  the cells before it, row by row, in every view; the ways over them all, the cells of a
  material after the clouds' shadows. The cells of a material, composed on the CPU every frame
  besides the GPU's pass, are drawn once.
- New: `look.Laid` (a Dressing's ways and covers), `look.Overlaid` (a material laid over some
  tiles), `look.Renderer.Whole`, `look.Renderer.Animated`, `Painter.Above`, `Painter.Overlay`,
  `Painter.DrawWays`.
- Breaking: `look.Look` is how the cells lie (`look.Flat`, `look.Swaying`, `look.Nothing`), no
  interface; a `look.Dressing` is `Begin` and `Base(c, own)`. Gone: `look.Tile`, `look.FlatLook`,
  `look.EvenLit`, the Dressing's `Light`, `FaceLight`, `Dress`, `Across` and `Sheet` (every
  Dressing handed back the atlas it was given), `render.Still`, `gpu.Kept`, `draw.Weigh`,
  `draw.Quarters`; a board of no world, or seen through a camera without lines of sight, draws
  nothing. The board's parallel compose is gone, no game used it: `look.Parallel`,
  `look.ParallelLook`, `Renderer.Workers`, `Renderer.UsePool`, `Renderer.Reads`,
  `board.Plugin.WithWorkers`.
- What looks different: what sways moves every frame from above (the still held it till a cell
  changed), the clouds' shadows lie on a flat board in isometry too, the light is worked out per
  cell on a hex board and across a wrapped world's seams, and nothing past the board's edge is
  darkened.

**The topography's ground painted on the GPU** (2026-10-23, branch `perf/flat-gpu`)
- A square topography's board is painted flat on the GPU: the painter lays what its shaders read
  of each cell into an image (its kind's sprite and Style, its way, the ground at its corners),
  anew as the cell changes, and the shaders work out the grounds running into each other, the
  ways' pieces (in the vertex stage: the curves, the stem and the joins, the fading, the mix, the
  water running down them), the water's layers and each pixel's kind; the cells within two of a
  changed one are painted anew, all of them past an eighth. The shores (the way to the nearest
  cell that does not shine from every corner of the lattice) are worked out there too and copied
  into the terrain's lattice on the GPU. The painter's bake on the CPU is gone: 740 lines of Go
  fewer, 950 of WGSL more.
- What looks the same: a board with seas, rivers, roads and details bakes to the pixel as the CPU
  painted it, whole and after a change; a hex board's ways within 11 pixels of 208,000. Where a
  cell may hold more than its kind's detail and where water may lie is worked out by rule, not out
  of the pieces: a few more cells read the kinds' sheet.
- What it costs on an Intel UHD 620 (a weak GPU; most are far faster): a frame the same; a cell
  changed 8.5 → 6 ms a frame; the board painted whole (the first frame, a Style changed, many
  cells changed at once) ~25 ms a frame on the CPU, ~110 ms on the GPU at first, ~23 ms
  (`Benchmark_Painter_Bake`, new) once the ground's cells are worked out once a cell, not a pixel,
  the mouths' layer and the kinds' (no kind with a Detail) are left to what they hold and the
  ways are drawn in as many pieces as the most of them lays. `Benchmark_Frame_Topography` waits
  for its first frame, so the board painted at it no longer lands in the frames measured.

**The render package taken apart** (2026-10-23, branch `perf/flat-gpu`)
- `render` is a facade: the machinery is `render/internal`'s, `wgsl` (the shaders' library, the
  materials and the frame's images), `gfx` (images, depths, meshes, shaders), `atlas`, `text`,
  `feed`, `compose` (the composer and its frame) and `instanced` (sprites as instances), each
  type named in `render` by alias; the composer's shader compiles from the same source, byte for
  byte, and the demos draw as before.
- Breaking, what nothing used: `render.CachedRenderer`, `render.Paint`, `render.DebugPrint`
  (`DebugPrintAt` stays), `render.TextWidth`, `render.ActualTPS`, `render.Looped`, `render.Slot`
  (`Atlas.Add` hands nothing back), `Frame.Fold`, `Frame.Fan`, `Frame.Last`, `Frame.OverlayOn`,
  `Frame.Mark`, `Frame.Camera`, `Frame.Branch`, `Frame.Append`, `Frame.GlazeBlend`,
  `Frame.SpriteBlendPart`, `Overlay.Under`, `GroundHeights.At`, `DrawMeshOptions.Multiply` (and
  `gpu.Multiply`), `Composer.Composed`, `GeoM.Reset`, `Sprites.Len`, `gpu.Ready`, `gpu.Device`,
  `Layout.Has`; `render.SetRates` takes the frames alone; `Clocked`, `FromImage`, `NewSheet`,
  `GlyphWidth` and `LineHeight` are render's own.
- Breaking: the 2D fills are the image's: `dst.FillRect(…)`, `StrokeRect`, `StrokeLine`,
  `FillCircle`, `FillQuad`, `FillPolygon`, `StrokePolygon` in place of `render.FillRect(dst, …)`;
  `Image.PlaceDepth` is render's own. Text is the font's to draw: `f.Draw(dst, s, x, y, c)` in
  place of `render.DrawText(dst, f, s, x, y, c)`.
- Breaking: `render/gpu` is `internal/gpu`, the engine's and render's alone; a test that draws
  readies the GPU with `gputest.Need(t)` (`internal/gpu/gputest`), skipped without one.

## v0.4.0 — 2026-10-23

Needs aabbworld v1.15.0, astar v1.1.3, ceremony v0.3.1 and goke v3.6.0.

**Wave 5** (2026-10-22/23, `doc/plans-perf.md` "Fala 5")
- One pool of goroutines for the whole game (`internal/parallel`: `New`, `Begin(task, idle)`,
  `Batch.Add`, `Batch.Wait`; tasks taken by an atomic counter, none allocating), sized by
  `game.Props.Workers` (0 every CPU, 1 none) and handed to the plugins by
  `plugin.Installer.Pool`. Vision scans and the board's renderer lays its tiles on it;
  `parallel.Workers` and `parallel.Run`, which made goroutines on every call, are gone.
  `Vision_Scan` 9 → 0 allocations a tick, with outlines 100 observers −7.7%.
- Breaking: a plugin hands its state out through `Read(w)`, safe on goroutine `w` of the pool (0
  the game's), and `Write()`, on the game's goroutine; configuration, registers and lifecycle
  stay on the plugin. The board: `Read(w).Board()` a `BoardRead` (the grid, the terrain),
  `Write().Board()` a `BoardWrite` (`Set`, `SetAll`, `SetWay`, `Touch`), `board.NewBoard` a
  board with no plugin; a `Map`'s `Top(c, height)`; the cover kept cell by cell as cells change
  (`ground.Readied` gone). The world: `Read(w)` with `Space` (aabbworld `SpaceRead`), `Clock`
  (`clock.Read`), `Effects` (ceremony `EffectsRead`), `Write()` with `Space`, `Clock`, `Effects`,
  `Carrier`, `Spawn`, `Despawn`, `NewView` and the setters. Light, topography, selection,
  navigation, atmosphere, cameras, telemetry, players, minimap, vision, collision, motion and
  bridges likewise, their switches, levers and setters on `Write`; `clock.Clock.Replayed`.
- Navigation in internal packages (`order`, `bodies`, `spacing`, `routing`, `traffic`,
  `pathfind`, `routes`), the public names by alias.
- A unit without a route asks for one in its order (`MoveOrder.Ask`) and the routing answers it
  the same step, the traffic moving the units that asked after the answers. The routing's
  searches are shared on the pool among `WithRouters(k)` routers (`DefaultRouters`, 4), each a
  finder of its own, sharing one memory of answers: a search one goroutine works out another
  waits for instead of running it again. An idle goroutine wipes the stamps of the routers idle
  that tick near their wrap (astar `Solver.Wipe`). A `MoveTo` no longer searches: a group's
  targets are the cells round its goal, nearest first, one to a unit under cell spacing however
  many they are. The crowd moves differently from the first group order on.
- A step onto a cell allocates nothing: the occupancies hand the slice of a cell `Release`
  emptied to the next cell entered (open 1,000 20 → 14 allocations a tick).

**Wave 3** (2026-10-21, `doc/plans-perf.md` "Fala 3")
- A route search asked again over the same board is answered as before, unrun: a search blind to
  the others reads only the board and its question (start, target and level, domain, body, the
  cells gone round), so its answer is kept till the board's `Version` changes (at most 4,096).
  The crowd's Detour comes back to sets of learned cells it asked a few ticks before:
  `Navigation_Tick` crowded 1,000 94.9 → 40.3 ms, crowded 100 −24%, open 1,000 −24%, open 100
  −7%, every box the same tick by tick.
- Navigation's A* on astar's slice dictionaries by the cell's ordinal, reset by a stamp
  (`astar.WithIndexedSliceDict`): crowded 1,000 40.5 → 37.6 ms, a route across 200×200 −5%.
- Motion moves a chunk's boxes in one call (aabbworld `Space.MoveRun`), exactly as box by box:
  `World_Tick` 1,000 / 5,000 15.5 / 67.1 → 11.9 / 49.6 µs.
- `clock.Clock.Settling(ctx)`: the engine hands the Stage's `Update` the clock's settling
  context, so a Sync in a plugin's `RunPlan` outside the clock (navigation's `MoveTo`, driving's
  hand, bullet's shoot) settles the space at once and a reader later in the tick (selection by
  box) no longer finds a phantom id 0, misses a migrated entity or reads another's box.
- Metal (Apple GPUs): every demo panicked at its first frame with the lamps' casts, the routes or
  the cones ("declaration with attribute 'position' already specified"): their fragment shaders
  took `@builtin(position)` both as a parameter and as a field of their input struct, which WGSL
  forbids and only Vulkan let by. They read the field now; `TestWGSL_EntryPointsTakeEachBuiltinOnce`
  walks every `.wgsl` file and every Go literal holding an entry point and fails on a builtin or
  a location taken or given twice.
- Fewer allocations, time not worse: ceremony's steps give their commands without allocating
  (`Navigation_Tick` open 1,000 2,599 → 90 allocations a tick, crowded 1,000 3,946 → 1,406), and a
  warm aabbworld `Scan` in a wrapping world allocates nothing (3 → 0 a scan across a torus's seam).
- Wave 4, fewer allocations at a time not worse: the route finder writes its routes into buffers
  it keeps (astar `SolveInto`; `Navigation_Tick` crowded 1,000 1,406 → 13 allocations a tick, a
  route across 200×200 16 → 4); ceremony's steps on the other of a pair, on places and a clause
  of the other run without allocating (2 → 0 a firing); every Direct boxes its own uniforms once
  (the sky 28 fewer a frame, aloft 22 a layer, the drops 15, a lit and gridded flat board 23, the
  clouds' shadows 8, the billboards 6, the casts 3) and the blits (`gpu.DrawImage`, `Sprites`,
  `DrawImageIn`) share their uniform blocks, `DrawImageIn` gathering its triangles in the
  device's buffers. The pictures unchanged.
- world: the `unindexed` flag is gone; the indexer's chunk check (lengths, addresses, `TableVer`)
  alone decides when the space gathers its runs.

Saves made before the back-off of a failed search do not load: `navigation.MoveOrder` has `Retry`
and `Fails`.

Saves made before wave 5 do not load: the navigation's components are saved as `order.MoveOrder`,
`order.LastOrder`, `order.Blocked`, `order.Arrived` and `order.Round` (were `navigation.…`), and
`MoveOrder` has `Ask`.

**The space reads every box where goke keeps it** (2026-10-21, etap 3 of `doc/plans-perf.md`)
- Motion, the world and collision hand the space runs over the `Base` columns (aabbworld v1.14.1
  `Space.RebuildRuns`, `world.RunOf`, one run a chunk) instead of copying every `Base` into an
  `Item` each step; the collision engine pushes the boxes in `Base` itself, so `moved` needs no
  Seek and a leaver's box is already where `Left` says. The world gathers the runs anew after
  every Sync the clock replays (`Clock.OnSync`, new: a settle after every Sync of the replay and
  as each Replay ends) once a chunk came, went, grew or shrank or a table's `TableVer` changed.
  `Benchmark_World_Tick` 1,000 / 5,000 boxes 23.3 / 110.9 → 13.9 / 58.0 µs (the copy was 52% of
  the tick), the collision ticks 1–10% shorter, the same contacts in every scene.

**A failed search waits before it runs again** (2026-10-21)
- A unit's search for a route that finds nothing (round the cells it learned, or any route when
  it learned none) is not run again from the same cell round the same cells for 0.5 s, then 1 s,
  then 2 s; meanwhile the plain route is taken, or with none the unit waits, its target still
  given up at the same moment as before. A way found, the next goal, a new order or another
  target start the waits over; another cell or another cell learnt lets it run at once. The
  searches round the cells learned that find nothing fall from 26 to 9 a tick in the open with
  1,000 walkers and from 128 to 95 in a crowd; the demos walk exactly as before.

**An instanced draw's instances copied at once** (2026-10-21)
- `gpu.Mesh` copies the instances of a draw with one copy, not a float at a time: a tick with a
  frame of 5,000 sprites over the whole view 9–11% shorter (`Benchmark_World_TickDraw`).

**Navigation's A* without maps and allocations** (2026-10-20, etap 2 of `doc/plans-perf.md`,
part 2a)
- The route planner reads what it asks of a cell, its kind on the ground priced for the
  search's domain, its raised deck, its bare ground, once a search, into a table by the cell's
  ordinal; walks the grid's directions with `Toward` instead of a `Neighbors` list a node; asks
  `DiagonalNeighbors` once a step and `Along` only where it can change the price; and makes its
  solvers with room for every step of a node. Every route, step and price is as it was
  (`TestRoutes_AsPinned`, `plugins/navigation/testdata/routes.golden`). `aside`, the spots round
  a goal and `NearestFree`'s breadth-first walk walk the directions too.
- A square grid's `Toward`, `DiagonalNeighbors` and coordinates divide in 32 bits and fold only
  a coordinate off the grid.
- `Benchmark_Navigation_Path`: a route across a 200×200 board of rocks and walls, 94 ms and
  14,740 allocations → 18 ms and 19. `Benchmark_Navigation_Tick` at fixed counts: open
  100/1,000 0.80/9.6 → 0.42/6.3 ms, crowded 100/1,000 2.9/306 → 1.2/104 ms.
- A tick allocates nothing per unit in the bodies' index, a step's ground check, a route round
  the cells a unit learned or a leg's cells, and a step aside asks the ground only of the cells
  it tries (etap 2b; `Navigation_Tick` open 1,000 5.67 → 4.55 ms, 5,004 → 2,880 allocations;
  the others as before, a crowd's cost its Detour's searches). No unit moves otherwise.

**The layers leave out what covers them** (2026-10-20, the layer levers after etap U, part R2)
- In layers each layer but the innermost leaves out the ground under the next one's window,
  inside its feather (`render.Laid.DrawLayer` takes the window a later layer covers,
  `gpu.FillDepth` fills it with the nearest depth before the ground): the preset's layers draw
  about 0.52 of the frame's pixels, not 0.71; the island's layered frame is 1.3–1.8 ms faster
  (iso in layers 15.6 → 13.9 ms, footed 17.1 → 15.4, sharp 18.2 → 16.6 and 19.3 → 17.9), the
  pictures the same.

**The clouds over a coarse ground** (2026-10-20, the layer levers after etap U, part R1)
- With the figures at every pixel over a ground drawn coarser (a resolution under 1, or in
  layers), aloft works its clouds out at a quarter of the ground's pixels each way, not the
  screen's, and lays them over the screen against its depth: their march costs as many pixels
  as the ground (1440p, the ground at 0.6: 6.1 → 3.7 ms in the worst case, full cover from
  above) and the pictures show no seam. `render.Target.Coarse` tells a Direct in
  `Laid.DrawOver` how many of the screen's pixels a pixel of the coarsest laid ground spans.

## v0.3.0 — 2026-10-20

Saves written by v0.2.0 do not load: `Base` and the marker components changed shape, the sky's
and the climate's entities are gone, the clock's is new. Nor do saves made on this branch before
the topography was split into packages: its heights are `relief.Heights` now. Nor before the core
left the world: goke names `tag.Tags[clock.Phase]` and `tag.Tags[effect.States]` by their
argument's full path, which moved. Nor those made before decks ran as bands: `cell.Floor`,
`cell.Rail` and `cell.Built` changed shape. Nor those made before a route knew its levels and
where it begins: `navigation.Path` changed shape. Nor those made before the behaviours went to
`ceremony`: the component types' paths changed (`ceremony/tag.Tags[…]`, `effect.Active`,
`plan.Mind`, `ceremony.Label`). Nor those made before ceremony's store went behind its contract:
`effect.Active` and `Wide` are the binding's `goke.Active` and `Wide`, `plan.Mind` is `store.Mind`.
Nor those made before a unit could strafe: `entity.Velocity` has a `Side`. Nor those of a board
in a flat world: a board stands only in a world with heights now. Nor those made before the
weather came from the horizon: `climate.Weather` changed shape, the air masses are `air.Patch`
entities. Nor those made before motion left the world: `world.Outside` is `motion.Outside`. Nor
those made before the light became a plugin: `entity.Shadow` is `light.Shadow`, and the
atmosphere's entity carries a `light.Source` and a `light.Shining`.

**The picture's resolution and the ground's care** (2026-10-19, etap R of `doc/plans-perf.md`)
- A camera draws its picture at a resolution of the pixels it is shown at (`camera.Resolved`,
  `cameras.Config.Resolution`, 0.4 to all): the world is drawn smaller and shown at the
  element's size, the UI stays as it is; Alt+= and Alt+- step it, Alt+A has it follow the frame
  budget (`cameras.Config.FrameBudget`, a sixtieth of a second), the telemetry's "Picture"
  line shows it. Positions reach the bindings in the camera's pixels (`control.Context.Resolution`).
- The ground is shaded with less care ring by ring from the sector under the screen's middle
  (`topography.Config.Care`, Alt+Shift+= and Alt+Shift+-): far water keeps its colour and a level
  mirror of the sky but no waves, glint or shore, farther still no ground shade or lamps.
- `Benchmark_Frame_Topography`: the island's frame on a headless GPU at 1440p.

**The picture in layers** (2026-10-19, etap R2 of `doc/plans-perf.md`)
- A camera's picture drawn in layers (`camera.Layered`, `Cropping`): the whole frame at 0.6 of its
  pixels, the central 60% at 0.8, the central 35% at every one, each a centred crop of the same
  camera (`render.Feed`) laid over the last with a feathered edge (`DrawImageOptions.Fade`).
  `cameras.Config.Layers` and the setting "Picture drawn in layers" (`Settings.Layers`, saved with
  the game); `Adapt{On, Layers}` carries both, Alt+A in turn: following the frame budget,
  following in layers, still and whole. The adapter and Alt+= / Alt+- step the outer layer first,
  then the middle, the centre last, and back in the reverse order; the telemetry's "Picture"
  line shows the three. `Benchmark_Frame_Topography` has `iso,layered` and `persp,layered`.
- The cameras' settings (the zones, the following) are saved with the game: they never were.
- The composer keeps depth buffers for eight target sizes, the clouds' images one a size, so a
  view in layers recreates no texture a frame.

**The settings screen in sections** (2026-10-19, etap S)
- The settings screen (F10) lists the sections the plugins share first, centred: `control.Picture`
  with its resolution, the strategies following the frame budget, the ground's care, the areas
  shown and the graphics (a setting's `Section`), then a section a plugin as before;
  `ui.Subheading`.
- The picture's resolution follows the frame budget by a strategy (`cameras.Settings.Strategy`:
  still, the whole picture, in layers; `Adapt{Strategy}`, Alt+A in turn), every knob of both set
  by hand while still: the resolution, the frame budget, the layers' shares and resolutions
  (`Picture`, `Layers`, `LayerShares`, `LayerResolutions`, `Budget`); `cameras.Config.Adaptive` is
  `Strategy`. The telemetry's "Picture" line says the strategy and its settings.
- The ground's full care reaches as far as a slider says, up to every sector; "Show the layers"
  and "Show the care" outline the layers and the care's bands over the picture.
- The cameras' settings changed shape: a save from this branch before it loses them.

**The ground at the camera's resolution, the figures at every pixel; five cares** (2026-10-20,
etap T of `doc/plans-perf.md`)
- A picture drawn below every pixel draws its ground alone at that resolution and the figures,
  what falls or floats over them and the marks at every shown pixel over it, tested against the
  ground's depth spread to the screen's size (`render.Grounded`, `Overlying`, `gpu.ScaleDepth`;
  the sources over the figures say so). The setting "Figures at every pixel" (`cameras.Settings
  .SoftFigures`, zero sharp; `SharpFigures{On}`, `Config.SoftFigures`) switches it; in layers
  the picture is drawn as before. The telemetry's "Picture" line says "the figures sharp".
- The ground is shaded with five cares, one less every R sectors from the sector under the
  screen's middle or the eye (`Full care out to` is R): the shores, the surf, the running water
  and the mouths' glint go first, then the waves and their glint, then the baked shade and the
  lamps, then the grid, the clouds' shadow and the water's mirror. The "Ground" line counts the
  sectors from full to least; "Show the care" colours the bands.

**The HUD: the atmosphere's widgets, the telemetry in two modes, north on the minimap**
(2026-10-20, etap V of the plan)
- The atmosphere gives a scene its HUD as elements to place (`TimeOfDay`, `Date` with the
  moon's phase beside it as an icon while the moon runs, `Weather`, absent without a running
  climate, and `Bar`, the three on one panel for the top of the screen); the old `HUD()`
  renderers are gone. `Reporter()` lists the daylight (the sky's line, "Light" before), the
  clouds and their shadows alone: the time, the season, the moon and the weather are the
  widgets' (`Calendar().Reporter()`, `Climate().Reporter()` for a game without them).
- The telemetry panel has two modes, the basics (FPS, TPS, Frame, Entities) and everything
  (`telemetry.Mode`, `Settings{Extended}` saved with the game, `Panel{Shown, Extended}`); ~
  cycles hidden, the basics, everything; the settings screen has a switch and a choice for it.
  Every many-valued line is a value of lines under its label, as Frame's: the light's, the
  cameras' Picture, the topography's Ground (a care a line), the world's sectors, the
  calendar's season.
- The minimap marks north: `Compass(cam)`, a red triangle hung on the circle's edge three
  quarters out and pointing north, turned round the circle and with it as the minimap turns,
  laid over the minimap by the scene in a box `minimap.Overhang` bigger on every side.
- The telemetry panel draws itself: the labels bold, a line too wide wrapped with its rest
  indented, the plate shrinking back as the mode goes to the basics. The settings screen's
  atmosphere section chooses the weather by name (`Climate.Now()`), under the pause too; its
  slider "Hour" shows the day's time as it goes and, moved, freezes the light at that hour
  (`Hour{At}` freezes; "Frozen light" beside it lets the day go on).
- The clouds follow the frame budget by their pixels first: "Clouds drawn at" a quarter, a
  sixth or an eighth of them (`CloudsDrawnAt{Coarse}`, `Settings.CloudCoarse`,
  `aloft.Renderer.Coarse`), the lever stepping down (4, 1), (6, 1), (8, 1), (8, 0.5) of
  (pixels, reach) and back, the bodies' reach cut last and never under half the sight, the look
  never; the demo starts the clouds still. "Show the care" sits under Picture/Care beside the
  care's following.
- P pauses too (Shift+P stays; the start demo's panel moved to I); the demos say PAUSED beside
  the atmosphere's bar or the date, on the right, while the clock stands (`ui.HeadingOf`,
  `ui.While`). The settings screen's title is larger, on a panel, and every top section is
  framed; a border is stroked inside its box, so a clip at the edge loses none of it. The
  scroll zones are twice as wide (`control.EdgeMargin` 60) and drawn as a gradient, clear
  inside and yellow at the edge, on the glass over the picture (`render.Glass`,
  `Feed.DrawGlass`, drawn by `ui` after everything laid over the picture, so the HUD never
  covers them; `render.FillQuad`); the edge scroll starts at a quarter of its speed at the inner
  bound and reaches it at the edge (`control.Edges.Depth`). The cameras' section has three
  settings for the zones: "Scroll zones" (scrolling at all, `EdgeScroll{On}`), "Show the
  zones" (`Zones{Shown}`) and "Edge scroll speed" (`EdgeSpeed{Speed}`, 2 to 24 px a tick).
- An option on the settings screen has no key any more: Shift+X the boxes, Shift+H the scroll
  zones, B the grid, Shift+O the cells held, Shift+R the routes, Shift+C the cones, Shift+W the
  weather and Shift+U the rain, Shift+V the clouds' look, Shift+S the high clouds' shadows, P the
  frozen light and Shift+] and Shift+[ its hour, Alt+= and Alt+- the picture's resolution, Alt+A
  its following the frame budget, Alt+Shift+= and Alt+Shift+- the ground's care, Ctrl+F the
  haze, H the coarse shadows, Shift+L the lamps' shadows, Shift+G the sectors, Ctrl+G their
  bands, Shift+M the minimap shown and Ctrl+M its turning are gone from the plugins' default
  bindings (`cameras.Keys` loses `Finer` and `Coarser`). The commands stay, for a game to bind a
  key of its own; the pause, the tempo, the telemetry panel, the menus, the tools, the views and
  the motion keep theirs.

**The picture by the camera's state: profiles, footed layers, one composition** (2026-10-20,
etap U of `doc/plans-perf.md`)
- The picture's rings are layers (`camera.Layer`, `Layered`, `LayersOf`; the cameras' `InLayers`,
  `Layers{On}`, `LayerShares`, `LayerResolutions`, `ShowLayers`, "Drawn in layers"; the feed's
  `LayerFeather`): a layer's `Share` of the frame lies as the picture's `camera.Layout` says,
  `Inset` in the middle or `Footed` standing on the frame's bottom edge, centred across, the
  coarser layer round it like a table, a top and two legs; `camera.Arrange` gives each its
  `Window`. A camera is cropped to any window of its frame (`Cropping.Crop(win, s)`, `Window()`;
  the perspective keeps its principal point); a footed layer fades on the sides inside the
  frame alone.
- The cameras' picture settings are a profile each, tactical and riding (`cameras.Settings
  {Zones, FrameBudget, ShowLayers, Tactical, Riding}`, `Knobs`, `Config{Tactical, Riding}`;
  `ProfileOf`): a camera inside an entity wears the riding profile, any other the tactical one,
  dressed anew as its state changes; in a tactical perspective its layers stand footed. The
  commands carry the profile (`Adapt{Profile, Strategy}` and kin; Alt+A the key's camera's);
  the settings screen has a section a profile under Picture, each with its layers and its
  "Show the layers" (`ShowLayers{Profile, Shown}`, `Knobs.ShowLayers`), the two laid side by
  side; the telemetry's Picture line names the lead's profile. A save from before loads the defaults.
  board/topography starts both profiles following the budget in layers, the figures sharp.
- The settings screen lays twin sections (the same settings under each, as the profiles) side
  by side, a line a setting with a control a twin, in as many columns as the screen's width
  takes, fewer and taller where it takes none, scrolled then by a bar or the wheel
  (`ui.Scroll`: an element taller than its box, its content clipped to it): every setting is
  reached whatever the screen's size, and the listing is built anew for the screen the scene
  is laid over (`ui.Scene.Laid`) as the window is resized or goes full screen, the shortcuts'
  (K) too. A menu up (F10, K) lets the cursor go while riding.
- The frame budget turns levers besides the pictures' resolution (`cameras.Config.Levers`,
  `cameras.Lever{Following, Coarser, Finer}`): coarser the levers first, finer the pictures
  first; the levers return first too, so the care takes the rate's wavering and the pictures
  move under a lasting change alone. The thresholds the following steps at are settings,
  "Coarser under" and "Finer over" (`Thresholds{Under, Met}`, 92% and 98% of the budget by
  default). The light and the atmosphere are levers too: "Shadows follow the frame budget"
  (`AdaptShadows{On}`: the lamps' shadows dropped first, the shadows baked coarse next) and
  "Clouds follow the frame budget" (`AdaptClouds{On}`: the clouds are bodies out to a share of
  the camera's sight from where it looks and a sheet beyond, "Clouds as bodies out to",
  `CloudReach{Share}`, the budget halving the reach and doubling it back, the look as set);
  the clouds' shadows on the ground and the figures are switches too (`GroundShade{On}`,
  `FigureShade{On}`); the shadows' settings sit under `Picture/Shadows`
  (`control.PictureShadows`), the clouds' beside the weather in the atmosphere's section.
  board/topography starts with all three following, in the order care, shadows, clouds. The
  topography is one: "Full care follows the frame budget" (`AdaptCare{On}`,
  `Settings.AdaptiveCare`) steps the full care's reach down its ladder as the rate falls under
  and back up as it stays over, the slider beside it showing it and setting it by hand. The
  rate the adapter follows is averaged over a window set on the settings screen, "Samples the
  frame rate over" (`Sampling{Over}`, `Settings.Sampling`, 1 to 20 s, 2 by default): coarser
  once a window falls under the budget, finer once two meet it. board/topography starts both
  profiles in layers.
- A picture in layers is composed once, in the frame's pixels, and drawn a layer at a time
  with the pieces placed into each (`render.Laid{Lay, DrawLayer, DrawOver}` in place of
  `Grounded`; `gpu.Draw.Place`), the Directs drawing through the cropped camera (the sprites
  and the routes gather once a composition), so the three composes of a frame in layers are
  one; the figures at every pixel are drawn over layers too, tested against the layers' depths
  placed into the screen's (`Image.PlaceDepth`, `gpu.PlaceDepth` in place of `ScaleDepth`);
  "Show the layers" outlines every inner layer whatever the pass. `Benchmark_Frame_Topography`
  has `persp,footed`, `iso,layered,sharp` and `persp,footed,sharp`.

**Faster ticks and frames** (2026-10-19, etap 1 of `doc/plans-perf.md`)
- The world tick at 5,000 boxes from 215 to 169 µs and no allocations: `clampStep` compares
  squares instead of calling `Hypot`, every plugin's simulation block and the world tick's roles
  reader are bound once. With aabbworld v1.13.0 (`Translate` keeps a box inside the world where
  it is) 128 µs.
- The collision tick at 8,388 boxes from 4.06 to 3.35 ms and no allocations: `rest` finds the
  pairs met this tick in a set, not a scan of the contacts.
- The views' ground and cover are copied once, not every frame: the board's cover keeps the
  cells' `Version` and `Changes`; `Benchmark_Views_Copy`.
- `render/gpu` keeps its passes, submits, bind offsets (an arena reset after `Submit`, as GLES
  keeps the slice till then) and the present quad; text is drawn without splitting its lines,
  the glyph pieces kept; the telemetry panel's text refreshed four times a second; the lamps'
  uniform names and the bake's strips kept; the input buffer swapped, spawn groups reused.
- `gram-probe`: `run_demo.sh` takes `PROBE_SEED`.

**The light** (2026-10-19)
- `plugins/light`: the light over a world as one plugin (`light.NewPlugin(world,
  Config{LampShadows})`, made before the board and the topography). What shines is an entity
  with a `light.Source` knob: a lamp reaching from where it stands, or the sun, a distant source
  whose way and strength of the hour the atmosphere writes beside it each tick (`light.Shining`;
  a scene without a sky sets one with `WithDistant`). `light.Distant` (from `atmosphere/sky`'s
  `Sun`) is the working light, `Shining × Source`, so an effect on the atmosphere's entity dims it (an eclipse).
  The eight lamps nearest a camera light its picture: the entities, and the ground through the
  shaders' `lampLightAt`.
- `light.Shadow{Cast, Take}` (from `entity.Shadow`): how an entity casts its shadow and which
  shade it takes, `render.Taking` bits (the relief's, the blocks', the clouds', the lamps' light;
  `render.Shines` none), honoured by every shader; a cell takes what its kind's `Takes` says.
  The world's `Lighting` hands every drawn entity its `render.Illumination` (its light, the
  lamps', the direct light's share, what it takes); `world.ShadowLook` and `board/lit.go`'s light are
  gone, the board keeping the weather alone (`WithAtmosphere`).
- The shadows in one place: the ground's shade baked by the light (`internal/bake`, moved from
  the terrain: the relief's shadows from the frame's `GroundHeights`, over the topography's
  relief given it with `OverRelief`, and the `Baked` blocks'; over level ground the blocks'
  alone, so a flat board gets its towers' and bridges' shadows), the live shadows laid by it over
  whatever ground the frame drew (`internal/cast`, from the terrain's and the hexes' shaders):
  the sun's as the `ShadowPolicy` turns them (`WithShadowPolicy`, from the topography), and on
  level ground the lamps' too, from the `Config.LampShadows` lamps nearest the camera, Shift+L
  off and on for a weak GPU. H `CoarseShadows` is the light's. The flat sprites from above take
  the shade in relief too. A flat board's still is shaded and lit by the lamps per pixel
  (`look/shade.go`, `render.DrawMeshOptions.Multiply`).
- The clouds' shadows declared in a scene: `atmosphere.CastClouds(CloudShadows{Ground, Figures,
  High})`, the atmosphere taking the light plugin; `topography.NewPlugin` and
  `atmosphere.NewPlugin` take it. Madeira: a lantern at a bridge's head, shining warm, casting no
  shadow and taking none. A world without the light plugin is lit white and casts no shadow:
  navigation/square and navigation/hex make one and light it with `sky.DefaultSun` in the scene.
- `examples/look/light`: a flat board under a sun of the game's own (`sun.go`, `WithDistant`
  each tick from the clock): a tower Baked, walkers' patches, the hero's Silhouette, a lantern
  lighting the night and casting their shadows by it, lava taking no shade (`cell.Kind.Takes`).

**The minimap** (2026-10-18)
- `plugins/minimap`: a small picture round a player's camera (`minimap.Plugin.For(cam, player)`,
  placed and dressed by the scene): the ground in miniature (`minimap.Ground`:
  `board.Plugin.Miniature`, `topography.Plugin.Miniature`), a dot for each kind whose figure
  marks it (`Styled(minimap.Mark{Color, Size})`), the camera's view outlined. It reaches as far
  as `Config.Reach`, never past the world's last band, turns with the camera
  (`Config.Turning`, Ctrl+M) or keeps north up, shows and hides with Shift+M, and is drawn anew
  at most 30 times a second, a picture of its own neither anchoring the bands nor saved.
- A click on it takes the camera there: `ui.Clicked`, an Input taking its picture's press
  itself; `cameras.CenterAt{Camera, X, Y}`. The cursor over an element covering a player's
  picture scrolls and turns nothing there (`ui.Hovered`). `ui.Element.Show`, `Hide`.
- `camera.Headed`: the way along the ground that runs up a camera's screen. `render.GeoM.Rotate`.
  `render.StrokePolygon` is one draw, not one a side.
- Madeira (turning), Madeira on the simple map and motion/expanse have a minimap.
- Fixed: on a torus a camera's View in a world cut into sectors lost the entities across the
  seam from its window.

**The sectors shown, the bands switched off, a world of a hundred thousand** (2026-10-18)
- Shift+G shows a world's sectors over the ground, by their bands, by how the camera sees them,
  or not at all (`world.SwitchSectors`, `world.Plugin.ShowSectors`): in relief over the ground's
  depth on the GPU, on a flat world as quads under the figures.
- Ctrl+G switches the bands off, every sector in the first and the whole world alive, and on
  again (`world.SwitchBands`, `world.Plugin.SetBanded`); the panel says "bands off". Both keys
  are the world's only where it is cut into sectors.
- `sector.Grid` gives its `Side`, `Cols` and `Rows`. Madeira's sectors are two buckets a side.
- motion/expanse: a hundred thousand boxes on a torus of about 98 km, alive in bands round the
  camera; switched off, the frame rate falls from about 700 to under 10.

**The ground by the sectors seen** (2026-10-18)
- In a world cut into sectors the ground drawn is that of the sectors a camera sees. The relief's
  mesh is laid sector by sector, each whole and coarse (every second corner within, the edge
  whole and stitched, no crack against a whole neighbour), drawn by ranges of its indices at one
  go (`render.DrawMeshOptions.Ranges`); a hex board's prisms by sector, their tops alone
  coarsely; the flat board's cells of the sectors seen, plainly undressed with no grid coarsely
  (`look.Tile.Coarse`).
- The ground turns into the fog before the camera's sight ends, by the pixel
  (`view.View.Fogging`, the shaders' `Sight`); a flat tile through `Frame.Fog`, which now takes a
  rectangle (`look.Tile.Fog`).

**What a camera sees of the sectors** (2026-10-18)
- In a world cut into sectors a camera's View is of the sectors it sees (`view.NewSeen`), each at
  a `view.Level`: Exact; Coarse where a world unit spans fewer screen units than the camera's
  `Detail.Coarse`; Fogged in the fog before the end of its sight; Hidden past it, off the picture
  or beyond every band. It holds their entities alone; `View.Level`, `View.Fog`, `View.Sectors`.
  `world.Plugin.Seen()` lays the first camera's on the telemetry panel.
- An entity seen coarsely is drawn plainly: no shadow, no edges, flat where it would stand. One in
  the fog turns into the fog's colour (`world.FoggyLook`; `render.Sprites.Fog`, the billboards'
  haze), the atmosphere's or a scene's (`world.Plugin.WithFog`).
- The look's rules run on the chunks with an entity in view alone; vision draws the views of the
  observers in view alone.
- Fixed: a camera seeing the whole world drew the entities beyond every band.

**How far a camera sees** (2026-10-18)
- `camera.Detail{Sight, Fog, Coarse}` (`camera.Detailed`, `DetailOf`): how far a camera sees from
  its `camera.Viewpoint` (the eye, else the point it observes), the fog before that, the scale
  below which it draws coarsely. `cameras.Config.Detail` sets it for every camera; `cameras.Sight`
  on Ctrl+= and Ctrl+- (`Keys.Farther`, `Nearer`) sees a `SightStep` farther or nearer.
- A camera saves its sight: a camera from above is saved as `"top 1"`, one in relief as
  `"stick 3"`; saves of either from before begin afresh, logged.

**The board's places** (2026-10-18)
- `board.Around(n)` and `board.Ahead(n)` are the board's places, for ceremony's `cond.At` and
  `act.At`: `cond.At(board.Around(1)).If(lake)`, `act.At(board.Ahead(2)).Do(cmd)` where
  `cond.Around(1)` and `act.Ahead(2)` were. Ceremony names no places of its own (v0.3.0: the
  kinds are a host library's, `host.NewPlacing`); `unit.Standing` and `cell.Now` are no longer
  `host.Placed` nor `host.Headed`, the board's kinds taking them.

**Systems in the bands** (2026-10-18)
- Every system goes in the world's bands by a policy (`sector.Policy`): `Everywhere` every step
  in every band (navigation), `Paced` the farther bands a step every `Pace` over as many steps at
  once (motion's steering, velocity, movement and leaving; gravity along Z; the world's plans
  and effects), `Near` the first band alone (collision, bullet's flight, vision, gravity
  across). Nothing goes beyond the last band. A world without bands goes as before.
- `world.Plugin.Pace(policy)` is a goke query option (`goke.PacedBy` by the clock's steps, a rule
  a band) a system adds to its query and walks with `Query.Paced`; `steering.System.Paced` and
  `vision.ScanSystem.Paced` take one, the world hands it to ceremony's plans and effects.
  `clock.Clock.Steps()` numbers the steps.
- What lies beyond the last band is out of the world's space: no view, sight, query or
  collision meets it. The world keeps it asleep by sector and wakes a sector's sleepers as the
  sector comes back into a band.
- Far off a box collides with nothing and keeps no contacts, an observer sees nothing, a shot
  hangs where it is.
- Needs goke 3.5 (paced queries) and ceremony whose `NewPlans` and `NewEffects` take query
  options.

**Sectors of the world in bands round the players** (2026-10-18)
- `world.Config.Sectors` cuts the world into square sectors, `Buckets` of the space's buckets a
  side (4 by default), in up to five `sector.Band{Reach, Pace}` round the anchors: the first at
  the world's pace, each farther a step every `Pace`, what lies past the last off. Without bands
  the world is as before.
- Once a tick the world lays each sector in the band its nearest anchor reaches (farther only
  half a sector past the reach) and marks the entities by their sector's band: `sector.Band2` to
  `Band5`, `sector.Off`, the first band unmarked; the marks are saved. No system reads them yet.
- The cameras plugin anchors the world at the point each camera observes (`camera.Focused`: the
  window's middle, the stick's foot, the eye inside a unit), a minimap's none.
- `world.Plugin.Sectors()` reports the sectors and the entities by band on the telemetry panel;
  board/topography shows them.

**The stick in perspective** (2026-10-18)
- The free perspective camera is the stick too: its foot in the middle of the screen, the eye at
  the stick's end, Q and E turning and R and F leaning it about the foot; it no longer flies two
  cells over the highest ground nor narrows its view (but inside a unit). The wheel draws the eye
  and the foot towards the cursor, the stick between a cell and the world's diagonal, coming in
  no further than the eye stays free; a pan slides the foot at its height.
- Where the cage puts something solid at the eye, the spring lifts it straight up at once,
  still looking at the foot, and lets it down as the way clears.
- Tab keeps the foot, the turn, the pitch and the scale both ways: the stick as long as the focal
  length over the scale. LookFrom puts the eye, LookAt the foot.
- A relief camera's save is `"stick 2"`: one saved with the orthographic stick alone begins
  afresh, logged.

**The tactical camera on a stick, orthographically** (2026-10-18)
- A camera in relief hangs on a stick whose foot is the point in the middle of the screen: a pan
  slides the foot at its height, Q and E turn the stick about it (2.5° a tick, `TurnStep` π/72,
  eighteen to an eighth), R leans it steeper up to straight down and F flatter down to
  `MinPitch` (the other way round before; `Tilt` grows towards straight down). From above and
  isometrically are one orthographic view at another turn and pitch: the view from above turns
  too. A turn or a tilt stands the stick first on what is seen in the middle of the screen, so
  that stays there.
- Tab only switches between the orthographic view and the perspective, keeping the foot, the
  turn, the pitch and the scale, and only where `cameras.Config.Perspective` reaches it.
- The cursor in a corner of the window turns the view the way Q does in the left corners and E
  in the right ones, a third as fast (`cameras.CornerStep`), where the Config turns
  (`cameras.Keys.CornersTurn`); elsewhere it scrolls slantwise.
- One measure: `Zoom` is screen pixels a world unit in every view; isometrically a camera begins
  at `TileW/(√2·Cell)` (√2 for 64 x 32 tiles of 32 cells; was 1), `camera.Config.Zoom` and the
  zoom limits read so. The marquee meets a figure as wide as it is drawn.
- Behind a unit the camera keeps it in the middle of the screen (it lay a quarter of the screen
  lower, and in perspective below the screen's edge). In perspective the eye is held on an arm
  two cells behind it, not at the ceiling over the highest ground: R and F lean the arm, and it
  shortens at once where the cage puts something solid between, easing back out as the way
  clears (it used to look down more steeply instead). Isometrically it stands as near, the scale
  that arm's. Behind a unit nothing zooms the camera, and letting go gives the tactical zoom and
  eye height back.
- The ground and what stands on it are clear through a camera with an eye too, in perspective
  and riding, until the haze is asked for: one switch for every camera, off as a game starts
  (Ctrl+F, `topography.Plugin.WithHaze`, `Hazes`, `topography.Haze`, were `WithHazeFromAbove`,
  `HazesFromAbove` and `HazeFromAbove`; `air.Weather.Seen` takes whether to haze at all).
- A relief camera saved before the stick begins afresh, the log naming it; one from above loads.
- Seen straight down with the view turned, a flat sprite turns with the world: its corners lie
  where the camera lays them, where it lay in the screen's box round them; so do the outlines a
  footprint draws (the selection's, a route's, the boxes). A sprite the screen turns other than
  by quarters is read smooth, its border fading over a pixel, so it no longer crawls as it moves.
- navigation/square crosses a river by a bridge, and its wagon, too wide for it, by the ford, as
  navigation/hex does.

**The cameras, all in their plugin** (2026-10-17)
- Every camera is the cameras plugin's: the plain one from above (was `internal/camera`) and the
  views of a world in relief, from above, isometrically and in perspective, riding with a unit
  (were the topography's). `cameras.NewPlugin(w, cameras.Config{…})` takes what the game's cameras
  may do — `Turn` (Q, E), `Tilt` (R, F), `Perspective` (Tab) — how the relief is drawn (`Cell`,
  `TileW`, `TileH`, `HeightUnit`, `Headroom`, `MinPitch`, `FieldOfView`, out of
  `topography.Config`, which keeps `Shaping` and `Climbing`) and where the cameras may be: a
  `cameras.Cage` (`Free(x, y, z)`, `Span()`, optionally `Grained`), the topography being one.
- A scene makes a camera as it begins: `s.cameras.New(cameras.FromAbove, …)` or
  `cameras.Isometrically` (was `cameras.TopDown()` and `topography.Plugin.Views`); `cameras.Maker`
  is gone. The views' commands `View`, `Turn`, `Tilt`, `Ride`, `Look`, `LookFrom`, `LookAt` are the
  cameras'; the old `cameras.LookAt{Camera, Entity}` is `CenterOn`.
- The cursor at the window's edge only pans: the view no longer turns and bows when a pan meets
  the world's edge (`camera.Scroller`, `Pan.Edge`, `Pan.Corner`, `topography.CornerStep` gone).
- A camera behind a unit keeps it in sight against whatever the cage says is solid, forests and
  decks too, not the bare ground alone. Tests take a plain camera from `cameras/cameratest`.

**Motion, a plugin of its own** (2026-10-17)
- `plugins/motion` moves the entities: the steering (`plugins/motion/steering`, was
  `plugins/world/steering`), the velocity with the rules of a `motion.Moving` (`Still`,
  `Braking`), the move and the leavers past an open edge (`motion.Outside`, `motion.Leaving`);
  `motion.Drift` and `motion.UnitTemplate` were the world's. A game makes it first
  (`motion.NewPlugin(w)`) and runs its `RunPlan` right after the world's; a world without it
  keeps its entities where they stand (look/sky).
- What steers or pushes takes it as it is made: `collision.NewPlugin(w, m)`,
  `bullet.NewPlugin(w, m, sel)`, `driving.NewPlugin(w, m, sel)`,
  `navigation.NewPlugin(brd, w, m, sel, drv)`, `gravity.NewPlugin(w, m, cfg)`; a board's units
  need `board.Plugin.WithMotion`. Collision and bullet hand a leaver to `motion.Plugin.Leave`.
- The world keeps the spawns and the despawns (an entity's own `Despawn` is carried out in the
  world's step) and indexes the space after either; motion indexes it after moving.
- Motion runs after the world's step, its effects among them: an effect on the steering tells the
  step it begins, and what a rule of `Moving` or `Leaving` puts on or takes off lands with the
  next step's effects.
- The world's entity template carries the effects' markers and a `Patch` shadow by default
  (things standing on the board theirs from the start); motion's unit template a course.

**Kinds' templates by name** (2026-10-17)
- `kind.Template` is a handle a plugin names (`kind.NewTemplate(name, parent)`): the world's
  `EntityTemplate`, the board's `StandingTemplate` and `CellTemplate`. A plugin asks of them in
  its `KindTemplates(r *kind.Roster)` (`plugin.KindTemplater`): `kind.Require`, `r.Default`;
  `r.Spec(t, own...)` builds a kind's spec, a template's defaults over its parent's. The roster
  is written as it is first read, by the world and every plugin made over it in the order made;
  one made after that panics.

**Shadows as strategies** (2026-10-17)
- How an entity casts its shadow is its `world.Shadow{Cast}` (`entity.Shadow`), a knob: a soft
  `Patch` every frame, the `Silhouette` of its sprite, `Baked` with the ground, or `NoShadow`.
  Units cast patches and entities standing on the board are baked unless their kind declares
  otherwise; an effect turns it for one entity. `entity.Block` is gone: saves made before do not
  load.
- Baked shadows have no limit: every `Baked` entity is drawn into the shade as an instance, the
  darkest kept (`render.DrawMeshOptions.Darkest`), after the relief's. The shade fades band by
  band from its last bake into the new instead of jumping as the sun turns.
- The sun on the ground is a frame image every shader reads (`render.GroundShade`; WGSL
  `groundShadeAt`, `standingShadeAt`): what stands in relief darkens in a mountain's shadow at
  its height, in a block's near the ground and under the clouds.
- Each entity casts its live shadow once, through the world's `ShadowLook`, as the topography's
  `ShadowPolicy` turns it by the distance from the eye (`Plugin.WithShadowPolicy`).
- `weathering.Wring` is saved: a knob under an effect at a save goes back to its value as the
  effect ends after the load (ceremony keeps the originals).
- `render.Image.CopyFrom`. The topography demo: G has the selected cast their silhouettes; its
  fords cast no shadow.

**The board's surface as a look** (2026-10-17)
- What the board draws beyond its tiles is a look a game declares as it does a tile's or a sky's:
  a `board.Surface` noted in the Stage's Figures link (`board.Plugin.Surfaces`), its `Look`
  setting on the board's atlas the line the grid is drawn in (`Atlas.Grid(board.Line{Color,
  Width})`) and how wide a cell held is outlined (`Atlas.Holds`). Without one the board draws
  `board.DefaultGridLine` and `board.DefaultHoldWidth`. Every demo with a board has its
  `surface.go`; board/atlas draws its grid of its own.
- The grid is drawn in that line wherever it is: from above over a flat board, tile by tile, on
  the topography's ground and on its hex prisms (`look.RenderState.Grid`). Tile by tile every
  side of a cell is drawn once, in lines over the tiles and the materials alike.
- `board.Plugin.Surfaces()`, where whoever moves stands, is `board.Plugin.Footing()`.
- Gone: `render.Frame.Tile`, `TileRect` and `OutlineOn`, the composer's outline of a sprite,
  `look.Tile.Outlined` and `Covered`, `look.Dressing.Covers`,
  `look.RenderState.ToggleShowGridLines`.
- Looks a little different: the hex grid's border on a flat board is as dark as its inner sides,
  the hex prisms' lines are a dark grey instead of black, the square grid on the relief fades over
  a pixel instead of three quarters of one.

**The weather in places** (2026-10-17)
- Rain, storms and clouds never cover the whole map: a storm in the middle of rain, rain amid
  clouds, the clouds with fair breaks, each on at most the share of the world the knob
  `climate.Spread` on the atmosphere's entity gives — rain a quarter, a storm an eighth, fair
  breaks up to a quarter (`climate.DefaultSpread`), an effect turning it. The telemetry panel
  names the weather of the time and the one over the map's middle where they differ.
- The high clouds are no longer drawn over the map from above: from the tactical view they
  veiled it. They show on the sky and as their shadows on the ground.
- The topography's ground and hexes haze only through a camera with an eye: from above, all the
  lines of sight one way, the start of the camera's field was taken for an eye, and the whole map
  but its corner turned the fog's grey, the greyer the cloudier the sky. Seen from above the
  ground is clear unless asked (`topography.Plugin.WithHaze`, Ctrl+F, `topography.Haze`): then
  hazed by the air over it (`air.Weather.Seen`).

**Clouds at the peaks** (2026-10-17)
- The air masses carry their weather's damp (`weather.State.Damp`). Ground standing up into the
  low clouds holds them back: they pile up before a ridge, spill over it and clear past it
  (`air.Dome.Lift` over an `air.Land` the weathering walks, `climate.Climate.OnLand`;
  `air.Mass.WithLow`).
- Every cell of a weathered board hears the air over it once a second
  (`weathering.Overhead`, its words `Clouded`, `Damp`, `Reaches`, `Hours`), and a rule of a role
  it plays turns its knob `weathering.Wring`: the rain the low clouds over it let fall, draining
  the air's damp, and the damp gathering into clouds over it. Madeira rains on its windward
  slopes and gathers clouds over its hills of an afternoon.
- `weather.Default` is written a field a line.
- An effect on a board's cell changes the board only if the terrain changes under it: shown as a
  cover, granting tags or turning a knob of the board's own; one turning another plugin's knob
  alone leaves it, and the topography's surface, as they are.

**Low clouds over the relief** (2026-10-17)
- The low heaps hang in three bands fitted to the ground's relief, whatever its height: under the
  peaks, covering them and over them (`air.Weather.LowBand`, WGSL `cloudLowBand`), each in
  places of its own as the weather shares them (`weather.State.Ceilings`, `Weather.Ceilings`),
  drifting slower than the clouds, so a cloud flying on rises or sinks slowly. The relief runs
  from the board's low ground to its peaks (`atmosphere.Plugin.Over(board)`, which
  `WithWeathering` calls; `climate.Climate.Over`, `air.ReliefOf`, a relief under 1 km taken as
  1 km), the high shreds always over the low heaps (`air.BasesOver`). A heap's deck lies in its
  band, the heaped ones rising past it.
- Seen from under their top the low heaps stand before the slopes that reach into them, and the
  clouds hide and are hidden by whatever stands nearer: they lie as deep as where they begin
  (`aloft`; `backdrop.Clouds.Before` leaves those before the ground to it).
- `render.DrawMeshOptions.ReadDepth` reads a depth buffer at the size it was drawn at, whatever
  the size of the target reading it.

**Low heaps and high shreds** (2026-10-16)
- The clouds hang in two layers (`air.Layer`): the heaps low, 1.5 km up (`air.CloudLow`), their
  bodies with lumpy tops reaching `air.Weather.Top`, and the torn shreds, thin sheets each at its
  own height from into the heaps up to 6 km (`air.CloudBase`, `Weather.HighHeight`), as the
  weather's `Bases` say (`air.Bases(scale)`). The heaps come the more the sky is covered and
  heaped, the shreds with a few clouds already and in patches (`air.Mass.Layer`,
  `Weather.HighAt`): the two together or apart, in rain and in sun. The heaps are four times
  smaller than before, an ellipse with puffs of many sizes on its rim.
- Each layer's shadow falls along the way to the sun from its own height, the low ones nearer,
  the high ones further off; ground standing over the low clouds is out of their shadow
  (`air.Weather.Shade(x, y, z, sun)`, WGSL `cloudsShadeAt`). The terrain, the hexes, the flat
  board's ground and `air.CloudShadow` read the clouds' tile for it; `air.Weather.Cloud` takes
  the layer.
- On the sky the high layer lies behind the low one, flat or heaped; seen from above the line of
  sight passes through the heaps' bodies and meets the shreds' sheets at their heights
  (`aloft.New(weather, layer)`), the clouds thinning away into the ground; an eye under a layer's
  top sees it on the sky, behind the hills. The sun's and the moon's discs hide behind either.
- `climate.Config.OneLayer` keeps the clouds in one layer as before, for a flat map nothing stands
  up into: heaps and shreds mixed, their shadows straight under them.
- `Clouds` (Shift+V) goes through four looks (`atmosphere.CloudLook`, `Plugin.ShowClouds(look)`):
  flat sheets on the sky and from above, the low clouds as bodies, both layers as bodies (the
  high ones heaped thin on the sky too, the game's start), their shadows alone. Seen from above
  the low clouds stand deep and let the map show through.
- The telemetry panel shows the moon on a line of its own, the weather a line each for its name,
  its temperature and its wind, and how the clouds look.
- The high clouds shade the ground only with `air.Weather.HighShade`, switched by `HighShade`
  (Shift+S, with the camera free): on as the game starts, off the low ones' shadows alone.
- Rain and snow fall from the low clouds alone (`air.Weather.FallsAt`), drop by drop in the world
  between them and the ground (`precipitation.Drops`): a dot from above, a short line from the
  side, leaning with the wind, too small to make out from far off, where the rain's fog alone
  shows it. The rain drawn on the screen is gone.
- The clouds' shadows on the relief are worked out at its lattice's corners, cheaper than before.
- `render.GroundHeights`: whoever draws the ground hands the frame its heights
  (`Frame.GroundHeights`, the terrain does), which a shader reads with WGSL `groundHeightAt`; the
  clouds from above hide inside the ground by them.

**Clouds as bodies** (2026-10-16)
- Seen from above the clouds are drawn half see-through over the world
  (`plugins/atmosphere/aloft`): thin slices of the clouds' noise from the layer's height up, the
  higher ones only where a cloud is thick, lit from above.
- Seen from under them they are heaps: the sky looks through the layer, a cloud's base flat, its
  top domed as high as it is thick, darker underneath, its thin edges shining towards the sun
  (`backdrop.Renderer.WithBodies`), worked out coarser than the screen.
- A scene has them so (`atmosphere.Plugin.ShowClouds`), `Clouds` (Shift+V) switches to their
  shadows alone from above and a flat layer on the sky.
- The clouds' tile holds a pixel round every level of what lies past its far edge, so it reads
  across its wrap: a seam across the heaps' cores is gone.

**Chords left to the shortcuts** (2026-10-16)
- A key held, down or let go no longer fires with Shift, Ctrl or Alt held unless its binding is
  in chords (`control.Binding.InChords`, `Binding.Takes`): Shift+W changes the weather without
  scrolling the board, Shift+R shows the routes without raising the head. Driving's keys and its
  jump are in chords: a sprint with Shift, a jump while sprinting, a walk while a grenade charges.

**Pixels written among the draws** (2026-10-16)
- `gpu.Texture.WritePixels` of up to 65536 pixels, a part of a texture or the whole of it, draws
  them in place among the frame's draws, from the draws' uniforms: no texture of its own, no
  submission, in the order of the draws. The air masses' picture, vision's views and the
  terrain's lattice, up to that size, are written so as they change; a bigger write goes as
  before.
- The buffers a frame's draws are gathered in grow to what a frame gathered, so a frame of many
  draws is submitted once.

**The weather born at the horizon and carried by the wind; rain only under its clouds**
(2026-10-16)
- The weather over a point is its air mass (`air.Mass`: cover, billow, falls, damp). The masses
  over the world and its sky out to the horizon are an `air.Dome`: level 0 over the world in
  cells of 128 world units (`air.BoardCell`), each level further out in cells at least twice as
  big, out to `climate.Config.Horizon` (three times the sight through clear air, 120 km, when
  zero), every level a ring of `air.Patch`es, entities of a fixed size saved with the ECS. The
  shaders read them from the frame's image `AirMasses` (`air.DomeImage`, a level written as its
  window moves or a patch of it changes) through WGSL `airAt(p)`.
- A new weather is born at the horizon the wind blows from and carried in over the world as the
  old one sails off, the clouds never growing out of nothing over the land; the weather now (the
  panel, `climate.Weathering`, the globals of `air.Weather`) is the one over the world's middle
  (`climate.Weather.Over`). A weather lasts at least as long as the wind takes to carry it across
  the world; without wind it settles where it is. `ChangeWeather` (Shift+W) and `SetWeather`
  change it over the world and upwind of it within two seconds of game time. `climate.Config.Patchy` has the horizon
  bring weathers lane by lane (`climate.Lane`), each its own, likelier its neighbours'.
- Rain and snow fall only under their clouds, as thick as the clouds let fall
  (`air.Weather.FallsAt`): the drops on the screen, the snow laid on the board; the rain's haze
  and the sky's greyness are the mass's over the eye (`air.Under`), the sun's and the moon's discs
  hidden by the clouds where their light crosses the layer.
- `air.Weather` gains `At`, `Most`, `Falls`, `FallsAt`, `Visibility(x, y)` (the field is
  `Sight`, clear air's), `Dome`, `Dry`; `air.Falling`, `air.Sight`, `air.Under`, `air.Hazer`;
  `Weather.Frame` takes the point under the eye, `Weather.Shade` a point. The WGSL cloud
  functions take the mass (`cloudField(p, billow)`, `cloudCover(field, m)`, `skyClouds(…, m)`).

**Frame images** (2026-10-16)
- What every shader of a frame reads that is too big for uniforms is a frame's image: a name a
  package registers as it starts (`render.RegisterImage`, up to `gpu.FrameImages`, 8), read in WGSL
  as a texture of that name, handed by a source's Compose (`render.Frame.Image`) to the composer
  and every Direct through the `Uniforms` they already copy; a draw binds them in group 3, with a
  sampler `wrapped` repeating past their edges (`gpu.Draw.Frame`, `MeshDraw.Frame`).
- `render.Image.Defer` has an image filled the next time a draw reads it, when there surely is a
  GPU.
- The clouds' tile is the frame's image `CloudTile` (`air.Tile()`, baked once, read by
  `cloudTileAt`): the sky and the terrain no longer bake a copy each; `air.BakeTile`,
  `TileWidth`, `TileHeight` and the terrain's `CloudFrom` are gone, the sky's image0 is free.

**A sky of the game's own, of four parts** (2026-10-16)
- The sky is drawn in four parts, a `backdrop.Dome`: the vault, the sun, the moon and the stars,
  each WGSL to the contract of `backdrop/shaders/sky.wgsl` (`SkyVault`, `SkySun`, `SkyMoon`,
  `SkyStars`, handed a `SkyAt` and a `SkyDisc`) with uniforms of its own a `Feed` sets each frame.
  `backdrop.Earth()` is the Earth's sky, part by part `EarthVault`, `EarthSun`, `EarthMoon`,
  `EarthStars`; a part without WGSL draws nothing; `Sun.Size` and `Moon.Size` scale the discs,
  `Moon.Color`, `Moon.ByDay` and `Moon.Image` are the moon's. The shader is assembled as the sky
  is dressed (`Renderer.Dress`), panicking on a uniform or a name two parts declare or one of the
  library's (`render.SharedUniforms`), compiled the first time it is drawn, once for a source.
- A game's sky is an `atmosphere.Sky` in its `sky.go`, noted in the Figures link
  (`atmosphere.Plugin.Skies`), each Look setting the parts it draws its own way; none is the
  Earth's. board/flat and board/topography note the Earth's; the new demo look/sky has its own:
  a turquoise vault turning violet at night, a big orange moon showing by day, made-up stars.
- Which stars are drawn is the sky's look: `sky.Config.Stars`, `celestial.StarSky`,
  `RealStars`, `ScatteredStars` and `Heavens.Stars` are gone; `backdrop.Stars` holds a
  `Catalogue` (`celestial.Stars()`, drawn by `StarField.Place`, which takes it) and `Dots`
  (`backdrop.ScatteredStars()`). `Place.HeavensAt` takes no stars.

**The sky's colours from one place; the clouds' shadows in the ground** (2026-10-15)
- The atmosphere's sky hands every frame the sun and the weather itself: its clouds no longer
  wait for a lit board or a relief. `air.Weather.Frame` hands the sky's colours, `Fog` at the
  horizon and the new `SkyOverhead`, the WGSL `skyAt(up)` between them; the vault and the relief's
  water both take it (`overcastSky()` and the sea's own 1.15/0.7 blend are gone). Without an
  atmosphere the topography hands the frame its still sky, giving way to one already there
  (`render.Frame.Uniformed`); the board's lit dressing and the painter hand none.
- The light by the sun's height is a game's: `sky.Config.Daylight` (`sky.Daylight` rows,
  `sky.EarthDaylight()` when none), `Config.Moon` the moon the night begins under
  (`Sky.Moonlight`); `Heavens.SunColor` is the sun's own colour where it stands, `SunColorAt` is
  gone. `celestial.Up`, `Risen`, `Gone`, `Night` hold the thresholds the light and the sky share.
- The clouds' shadows on a flat board are part of its ground, laid right after it in the opaque
  pass (`look.GroundDressing`, the board's own `draw.Clouds`), as the relief's terrain shades its
  own: the materials, the grid, the cells held and the sight drawn over them are no longer
  darkened. `atmosphere.Plugin.Clouds()`, `board.Atmosphere.Clouds()` and the package
  `atmosphere/overcast` are gone.

**The Stage's picture: a plugin says what it draws** (2026-10-15)
- `plugin.Plugin.Renderer()` is gone. A plugin gives what it draws to `plugin.Installer.Draws`
  in `Install` and has its looks declared through `Installer.Looks`, run once the Stage's Init
  returns, before Spawn or Load; `world.Plugin.Picture()` composes everything the Stage's plugins
  drew, one picture for every scene, readied once (`Composer.Init` runs once).
- A scene shows `render.NewFeed(cam, a.world.Picture())` and names nothing that draws: the
  demos' `picture()` is gone, its look options open `screen()`. Every plugin made draws: the
  selection and the routes in motion/bullet, motion/platformer and start/split-screen, the cells
  held (Shift+O) in every demo with a board. `board.HoldsRenderer`, `atmosphere.Precipitation`
  and the atmosphere's `Renderer` are gone; the board draws the atmosphere's cloud shadows once
  `WithAtmosphere` puts it under the sky (`board.Atmosphere.Clouds`).
- `render.Layer` is `render.Drawer`, `game.Scene.Layers` is `Drawers`, `ui.Layer` is
  `ui.Drawer`; `render.NewComposer` takes `render.Source`s.
- Nothing hangs on the order plugins register in: the marks lie at levels, `render.OnTop(level)`
  (the selection's outline, its box being dragged over it, the cameras' scroll zones over all);
  a route's goals, the cells held and a bridge in hand lie over their ground in the world.
- Shift+X switches the entities' boxes between their bases, lying at their altitude under their
  figures, their solids, the twelve edges from altitude to top in a world with heights, and none
  (`collision.BoxesShown`); the solids lie over the figures, hidden by the ground alone
  (`render.At.OverFigures`); `render.Frame.Edge` is a line whose ends lie at heights of their own.
- A figure in relief stands upright in the world, as tall on the screen as its Height stands
  there: inside its solid, shorter the more steeply the view looks down (it was a card turned
  to the screen, taller than its body seen from above).

**What is drawn over what is Z's alone** (2026-10-15)
- `render.Tier` and its tiers are gone. A piece of a `render.Frame` lies at a `render.At`
  (`Frame.At(x, y, z)`, `Lifted`, `OnGround`; `OnTop` for a mark, `Furthest` the sky, `Nearest`
  the rain); every drawing method takes it in place of `(tier, depth)`, `Frame.Each` hands it.
- The composer draws the opaque ground first (depth written), the world back to front by where it
  lies, tested against the depth, its depth worked out on the GPU from its height
  (`gpu.Vertex.DstZ`, `gpu.Sight`), then the marks on top. A frame without a ground has no depth.
- `render.Direct` has no `Tier()`: it asks in Compose where it draws (`Frame.DrawOpaque`,
  `Frame.DrawAt`, `Frame.ReadGround`), `Target.Pass` saying which pass, `Target.Ground` the
  ground's depth alone for one that reads it (copied by a draw, `Image.CopyDepth`; a buffer read
  must be `Depth.Readable`); `Frame.Places` lists the asks.
- What lay on a tier above another lies at a lift: board materials, grid lines, sight, cloud
  shadows, routes; the figures at `world.FigureLift`. So the routes and cones drawn in the frame on
  a flat board, and the cloud shadows, lie under the figures; a material look under the figures
  standing higher.
- `render.Sprites` takes world rectangles and lays them on the GPU through the camera's matrix,
  a wrapping world's copies in one call (`Rect`/`Turned` without a camera, `Layer(at, under)`,
  16 floats an instance); the world's renderer no longer culls every figure on the CPU:
  `Benchmark_World_Draw` −35…−50%, a frame of motion/collision drawn in about 1.5 ms in place of
  2.15.
- The sky is drawn behind the world (`Image.FillBehind`), `celestial.StarField.Draw` takes a
  `render.Target`; `world.DirectLook.Begin` takes the frame; `board/look.Dressing` lays what runs
  across the board apart (`Across`), `Dress` takes an `At`; `vision.ConePoint` carries an `At`;
  `render.Still.Draw` takes the target and the camera, and draws its pieces in the order they came.
- A topography camera's pixel step is taken by the origin: far from it the relief and what is drawn
  on the CPU met a pixel or more apart. `GRAM_SHOT` saves a frame for comparing pictures.

**A board stands only in a world with heights** (2026-10-15)
- `board.NewPlugin` and `atmosphere.NewPlugin` panic in a flat world, as the topography did; the
  board's flat branches are gone (`terrain.NewKinds`, `BuiltSystem`, `Field.SetHeights`; units
  and entities on the board always carry a `Z`; a relief laid in a flat world is no longer an
  error of its own). A veiled or Solid kind of no `Height` stands at every height, so a flat
  map's forests dim and its walls cut as before. Every demo with a board sets `Heights: true`.
- Gravity chooses its mode by the pull's axis, not by the world: along Z a body falls onto the
  surfaces, across X and Y (`Pull{Y}`) it falls in the plane, now in a world with heights too —
  motion/platformer is one, Z its depth. A pull both ways, along Z in a flat world, or turned
  from one axis to the other in play panics; `WithSurfaces` is refused for a pull across.
- `vision.Sight.Blockers` work in a world with heights: an entity or a cover on none of the
  layers is looked over whatever its height.
- Bridges choose their kind by the map's relief, not by the world: over a map without relief a
  bridge is a deck at the ground's level, one cell of water or of what its road may not take, on
  no piers; over a relief a deck at a height on piers. `Type.Pier` no longer panics.
- Navigation always plans by levels; a slantwise step on the ground passes a corner of water
  along a deck lying on the ground (a flat map's slantwise bridge), as the plain planner did.

**One hero on WSAD, a lever and a plate that always answer, the figure in the look demos** (2026-10-14)
- `cond.Ahead(n)`/`act.Ahead(n)` (ceremony v0.2.1): the places on the cells one to n steps in
  front of a unit, the way it faces, beside `Around(n)`; `unit.Standing` carries its `Heading`
  and is `host.Headed`, the board filling `Tick.Ahead` (the grid's direction nearest the
  heading, stopping at the edge; a cell faces nowhere, so a `cell.Now` refuses it).
- Figures and tiles: a kind of entity in one piece — `world.Figure{Define(w); Look(a, w)}`,
  `board.Figure{Define(b); Look(a, w)}` for one standing on the board (defined over it with
  `NewUnits`/`NewEntities`, looked on the world's atlas as any), `board.Tile{Define(b); Look(a,
  b)}` for a kind of cell with its covers — and, `Stateful` (`Effects`) or `Ruled` (`Rules`),
  with the effects and the roles that are its own. The Stage's new `Figures` link, right after
  `Plugins`, notes them (`world.Plugin.Figures`, `board.Plugin.Figures`, `board.Plugin.Tiles`)
  and the Stage runs their parts in the Effects, Rules and Kinds sections after the game's own
  functions, in the order noted (`world.Plugin.FiguresIn`), so a game's `Effects` and `Rules`
  keep only what several kinds share; `world.Atlas.Looks` and `board.Atlas.Looks` declare every
  look in a scene; `Kinds` is for what is no figure. `board.Plugin.World` is the world the
  board lies over. The wire demo is written so (`hero.go` with its boredom, `lever.go`,
  `plate.go`, `trapdoor.go`, `gate.go`, `tiles.go`; the arena keeps the mortal role, the
  commands and the map), as is every demo (collision's balls, minimal's box and scenes' mover
  are figures in their `demo.go`): kinds alike are one table of values (the
  island's `ground` tiles, its `walker{kind, color, ordered}`); a plugin with a register of
  kinds gives its own figure — `bridges.Figure` and `bullet.Figure` (`Define(p)`, `Look(a *world.
  Atlas, p)`, `Stateful`, `Ruled`), `bridges.Plugin.Figures`/`bullet.Plugin.Figures` noting
  them among the world's, `World()` on both — so the bridge and the ammo are figures too
  (topography's, flat's and hex's `bridge.go`, bullet's `round.go` and `grenade.go`) and
  no demo has a `Kinds` link left; a figure's numbers —
  its size, speed, timings — stand beside it, lowercase; the demos' arenas are received as
  `a`, not `s`.
- `WithRenderer` is gone and a scene names no atlas: `world.Plugin.Renderer` and
  `board.Plugin.Renderer` dress themselves from the figures' and tiles' looks the first time
  they are asked (the board's sprites the cell's bounds across); `world.Atlas.Close` and
  `board.Atlas.Close` bake the sheet and hand it to their plugin (`SetAtlas`, for a foreign
  `render.AtlasSource` by hand), `Looks()` returns the atlas; every other plugin makes its
  renderer as it is made (`Renderer()` never nil; the demos' 41 `WithRenderer(nil)` lines are
  gone). What a plugin draws about a kind is
  styled by the figure, as the bridge is: `render.Style` (a marker, asserted beside the type),
  `render.Styles` and `render.StyleOf`, `world.Slot.Styled(s)` on the kind's slot,
  `world.Plugin.Styles()` after `WithRenderer` — `selection.Highlight{Line, Width}`
  (`DefaultHighlight`; `HighlightStyle`, `HighlightStyleFn` and `DefaultHighlightStyle` went),
  `vision.Cone{Color}` (`DefaultCone`; `DefaultConeStyle` went; the cone's colour is an instance
  attribute of the views' shader, `WithStyle` still a composer for every kind), `navigation.
  RouteStyle` (`DefaultRouteStyle` or `WithRouteStyle`'s the kinds' default; `routes.Lines` carry
  colour and width a stretch). `board.Plugin.ShowGrid`/`GridShown` are the grid's option, which
  `WithRenderer` keeps (it set the grid on itself before). Square's walkers are outlined and
  routed in their colours, the vision demo's hawk edges its view in its own.
- An eye sees up and down within its `Vertical` field, turned by its `Tilt` (`entity.Eye`,
  `Eye.Within`): the scan keeps what lies in the field by elevation, the view drawn is the ring
  of ground the field meets (the CPU's from the eye's height over level ground, the GPU's per
  pixel), and riding a unit `Inside` the camera's pitch tilts the unit's eye, given back on
  letting go — a sentinel on a wall looking down sees the foot of the wall, looking up what is
  over it. `Eye.Vertical` is refused in a flat world. Madeira's walkers look 50° up and down.
- In relief a pan drawn back lays the view down again as far as the far edge bowed it when
  pushed on, down to the pitch it started from, and no further.
- The cursor in a corner of the picture turns the relief's view a quarter as fast as Q and E
  (`topography.CornerStep`), the left corners anticlockwise, the right clockwise; at a side it
  scrolls as before; a corner is a square of `control.CornerReach` 120 px a side
  (`control.Edges.Corner`, `Corner.Signs`; `Edges.Any` there), where any other camera scrolls
  slantwise
  (`cameras.Pan.Edge`, `Corner`; `camera.Scroller.Scroll(dx, dy, corner)`). `cameras.Zones`
  (Shift+H, `ShowZones`, `ZonesShown`) lays the scroll strips and corner squares over every
  picture in translucent yellow, rounded, the strips a gap short of the corners, drawn by
  `cameras.Plugin.Renderer()`, which every demo's composer takes;
  hidden but in board/topography, which shows them from the start.
- A `color.RGBA` given to gram is straight alpha, as every colour in it is written, and is
  premultiplied on its way to the GPU (`render.Frame`'s pieces, `Image.Fill`, the shapes and
  text, the sprite `Canvas`, the board's grid lines, the routes' and the views' shaders). Go
  defines `color.RGBA` as premultiplied, which gram followed: a translucent yellow at alpha 10
  then added nearly full yellow light and came out as bright as an opaque one. Translucent
  colours — the cones, the bridge in hand, the panels, the ghost, the zones — are as faint now
  as their alpha says.
- `control.KeyReleased{Key}` fires as a key comes up, `Context.Held` how long it was down, and
  not after a chord with modifiers fired meanwhile. `bullet.Shoot` fires from the unit its
  `Camera` is fastened to, as driving's hand drives it, and throws `Power` of its range. The
  bullet demo is driven as wire is — WSAD, the camera following the soldier, a tap turning him
  — Space fires and Shift held and let go throws a grenade, the further the longer held.
- Demos: `rules/wire` is `rules/mechanisms` (`make demo-mechanisms`), drawn plain — the hero a
  rectangle, the lever a square of its position's colour — its rules as they were;
  `look/animation` is a gallery of the figure's and the lever's animations, each kind labelled:
  a walker on a patrol stepping and braking, an idler bored by stages, a puller, a lever
  swinging by itself on a plan; `rules/effect` gains haste (J, the selected twice as fast for two
  seconds); `look/appearance`, `rules/trapdoor` and `rules/pressure-plate` are gone, what they
  showed being in the others.
- The planner knows a unit's width: `pathfind.Body` carries its box (`Size`), and a step along a
  deck's band takes only a body no wider across the step than `board.Board.Lane`, the band less
  its railings on the step's level; a wagon too wide for a bridge goes round by a ford. Every
  other step takes any unit: a unit is no bigger than a cell's side, `board.NewUnits` panics past
  it.
- The navigation-vision demos are navigation's square and hex now, the old two gone (`make
  demo-navigation-square`, `demo-navigation-hex`): navigation alone, with no collision, units
  sent by a right click, each side outlined and routed in its own colour, sight cut by walls and
  dimmed by forests; the hex one has a river with a bridge its 16 px scouts cross and a wagon of
  22 px goes round by the ford.
- The world seen from above draws by height: a standing sprite at the top of its box
  (`Z.Top()`), a lying one at its Altitude and before those standing as high
  (`render.Sprites.Layer`, sorted on buffers kept from frame to frame); a flat world, with no Z,
  draws as before. An entity standing on the board takes a Z given besides in place of the
  board's. rules/mechanisms has heights: the hero walks over the trapdoors and the plate and
  under the gate's top.
- A unit driven by hand looks ahead from its side the way it goes, not from half its longer side:
  the mechanisms' hero, 16 across and 32 down, walks up to the fence inside the open gate instead
  of stopping 8 px short of it.
- `look/material` and `look/ember` are one demo, `look/material`: four embers drawn out of their
  own state circle the ward's pulsing material; G calms the ward (C follows the selected), F
  douses the embers.
- The make targets are named after the demos' directories, `demo-<group>-<name>`:
  `make demo-rules-effect`, `make demo-start-minimal`, `make demo-board-flat` (was
  `demo-board`), `make demo-navigation-square` (was `demo-navigation`); each runs
  `examples/<group>/<name>` after `go mod tidy`, and `split-screen` has one now.
- The entities' boxes (Shift+X) are collision's: `collision.Boxes`, `Plugin.ShowBoxes`,
  `BoxesShown`, drawn by `collision.Plugin.Renderer()`, which every demo with collision has in
  its composer and whose plugin it hands to players, so the key works everywhere (`world.Boxes`
  and `BoxesRenderer` are gone). The list of shortcuts puts a
  key under the plugin whose defaults gave it (the bridge tool's `control.Take` is carried by
  players and was listed under "General").
- The wire demo's hero is bored in a round: still 5 s he is bored (`BoredEf`), and bored he
  goes round the stages his plan (`plan.New`) puts on and takes off — 5 s blinking
  (`BlinkingEf`), 5 s stamping a foot now and then (`StampingEf`; a series of three quick
  stamps is the effect `StampEf`, drawn `Phased` along its course), two turns to look
  about (`LookingEf`, a quarter turn either way, each 4 s or, on a coin, 10: the long look an
  effect that lasts, `LookingLongEf`, the plan idling until it is gone) — until he moves.
  Blinking and stamping are looks:
  `render.Timed`/`TimedFacing`, a look going round a `Beat` of named frames each for its span
  (a blink is two beats of two frames), so periodic
  cosmetics draw few sprites and need no effects. `render.Loops.Frame(now)` picks the frame.
  The hero's old idle frames are gone; blink and stamp frames are derived from the standing one.
- Fixed: under two effects at once an entity was drawn by the look declared *earlier*, not
  later as said — a `render.Swap` finds the kind's own sprite, so the first swap to match held
  and the rest missed the twin it put in. The world's atlas now adds the effects' swaps latest
  declared first (`Atlas.swaps`), so the later look wins as documented; the wire demo's stamp
  showed nothing under the blinking stage before.
- `render.SpriteID` is two bytes: an atlas holds `render.MaxSprites` (65 536) sprites, every
  frame of every way under every effect among them, where a byte held 256 — the wire demo's
  figure alone took nearly all. `world.Kinds().NewSprite()` and the board's panic past the last
  in place of wrapping round to sprite 0 and failing later as "added twice". Saves holding an
  `Appearance` do not load.
- A tap on a standing unit only turns it: `driving.Plugin.WithTap(d)` has a `Toward` key held
  no longer than d turn the unit and not walk it (`steering.Driven.Held`, how long the hand has
  lain on it). `world.Braking()` is the word of an entity slowing down (`Moving.Course`, the
  steering's, nil without one): the wire demo's hero holds `BrakingEf` while braking and is
  drawn bracing (two frames more in `hero.png`); his profile sets off from nothing
  (`V0` 0, `Accel` 4x, `Brake` 6x his speed), so a tap turns him and a hold walks him.
- `plugins/telemetry`: the panel in the top-left corner saying how the game runs — FPS, TPS,
  where a frame's time goes (`render.Spent`, set by the engine), the entities, the game time,
  the plugins' `render.Reporter`s (`With`) and the game's own lines (`Line`; `Clear` drops
  them all) — a scene of its own (`telemetry.SceneName`) in every Stage with a world, made by
  the Stage where the game made none (`telemetry.Of`), hidden until ~ (among the
  players' `GameBindings`, listed under "General"; `telemetry.Panel`, carried by the players)
  or `.Shows(MainScene, telemetry.SceneName)`; the panel never takes the input. Drawn with
  `ui` in the theme's font. `render.TelemetryRenderer` and `NewTelemetryRenderer` are gone;
  the six demos that had them show the panel from the start; the panel has no border, is
  see-through, never shrinks (`ui.Element.Steady`: an element keeping the widest and tallest it
  has needed, for words that change) and lays a value of several lines under its label.
  `players.SceneKey` has `Ctrl`.
- Every plugin's `doc.go` ends with a `# Vocabulary` section: its moments (with their words
  and subjects), the facts for plans, the knobs and the commands, saying who may give each;
  `doc/behaviour.md`'s tables say the same of all of them. `cell.Rail` and `bullet.Body` are
  marked knobs (they were called so); `navigation.Blocked` asserts its subject; navigation's
  `Touch` words are named as every other word is ("pushed by ally").
- gram needs goke v3.4.1: `Query.Seek` after an `All` or `Pick` iteration on the same query read
  another archetype's column, so a `Trigger`'s entity was read with a wrong `Label` and the
  plate's command fired only when the stale offsets happened to fit — the trapdoors it opened
  shut two seconds later with the hero still standing on it.
- `cameras.Keys` has `ZoomIn` and `ZoomOut` keys, = and - among `DefaultKeys`; the topography's
  `Raise` and `Lower` moved to Shift+= and Shift+-.
- `world.Boxes` (Shift+X) outlines every entity's box in red through `world.Plugin.
  BoxesRenderer()`, a layer for a scene's composer: a look for finding out why things touch or
  miss. The wire demo shows it; its plugins' keys are bound in the Players section, so K lists
  them by plugin, the game's own (Space, G) under Game.
- The list of shortcuts (K) is a `ui` screen: the game's description first, a gap, the title,
  then the groups of keys in columns as wide as their lines, filled down the screen's height —
  the columns no longer overlap. `ui.Scene.Replace(screen)` puts a tree built afresh in a
  scene's place, for such listings. The groups' names are `ui.Heading`s, in the theme's new
  `Bold` font (`render.DefaultBoldFont`, Go Bold), the title a `ui.Title` in its `Large`
  (`render.DefaultLargeFont`, Go Bold at 20), and the keys and their labels are two
  columns laid by `ui`, aligned, not padded with spaces. A `ui.Fixed` part counts its pixels in
  what its split needs: a `Fit` column of a table with fixed gaps measured too narrow and ran
  into the next.
- A hand-driven unit asked to go more than 45° off its way brakes first, turns, then walks
  (`driving`): a hero reversing no longer walks a circle.
- `render.Sheet`, `NewSheet`, `DecodeSheet`, `Sheet.At`: frames cut out of an image in cells.
- The wire demo's action key is Space; a press is `ReachingEf` (a second), answered when the
  lever stands still, `PullingEf` the hands on it for the swing: pulls and pushes alternated
  quickly are all answered. `character.png` went.
- The animation and appearance demos draw the figure of `hero.png` (a `hero.go` beside each):
  stepping in eight directions while moving, standing at rest, stamping while angry.
- Under two effects at once an entity is drawn by the look of the effect looked under later
  (the world's atlas swaps in declaration order; it was a map's order). The wire hero's pull
  takes his boredom off, and he turns at once (`TurnRate` 0): a key pressed standing moves him
  the new way, not a step the old way first.
- Boxes need not be square: `board.Shape{Size, Width, Height}` — `Width` across the screen
  where the box is no square — builds a unit's or an entity's box (`Shape.Box`), and a
  `render.Sheet` cuts frames `w` by `h` (`NewSheet(img, w, h)`, `DecodeSheet(name, png, w, h)`;
  drawn into a square sprite a frame is stretched, and a box of its shape draws it true). The
  hero's frames are 16 by 32, his box the same, pixel for pixel, so he stops at the lever's post
  itself; the lever's frames are cut to the 12 pixels drawn, its box what is drawn.

**A lever used by touch, an effect as the axis of time of an animation** (2026-10-13)
- `collision.Meeting` carries `Heading` (the way Self faces) and `Toward` (from its middle to
  Other's); `collision.Facing(within)` is the word of Self turned to Other within the angle, so
  a thing used by touch — a lever — needs no board: touching it and facing it.
- `render.Phased(n, draw)` (`render.Phases`) is a look of n frames spread along an effect's
  course, once; the world's atlas takes it `Under` an effect that `Lasts` (reading what remains
  of it on the entity through ceremony's `Active.Left`), and a material under an effect reads how
  far it has run as its fraction. `render.FromImage(img)` draws an image into a sprite pixel for
  pixel: frames cut out of a sheet.
- A pair of colliders parted stays met while it touches: a `Contact` at rest (`Resting`) on
  both sides, no impulse, no `Struck`, a `Meeting` every tick, until the two come apart — a hero
  resting against a post uses it by touch.
- The world's atlas draws a figure in eight directions: `Facing` first, then `Animated` with a
  drawer of the angle and the frame (frames per way), `WhileMoving` (the frames go only while the
  entity moves), and looks under effects drawn every way (`render.PhasedFacing`,
  `render.LoopedFacing`; `render.Looped` is a look of frames round and round by the clock while
  the effect is on). `world.Still()` is the word of a `Moving` entity neither walking nor
  strafing.
- The wire demo is one hero walked on WSAD (`driving.Compass`, the camera `Follow`ing him), a
  figure drawn from a sheet (`hero.png`, after `character.png`, without the sword): standing,
  stepping, bored after three seconds (`StillEf` `Then` `BoredEf`, rules of `world.Moving`),
  pulling. The lever is a post of infinite mass he walks up to, pulled and pushed back at hand
  (U), drawn from a sheet of four frames (`lever.png`, after OpenGameArt's "Lever and Button",
  CC0) along its transitions; pulled it opens its trapdoors, pushed back it shuts them
  (`Toggle`); a prompt over the hero while a lever is at hand. The plate's trapdoors open
  `.For(2 * time.Second)`. The scouts, porters, wanderers, haste and the keys 1 and J went.

**First person as a shooter plays** (2026-10-13)
- Riding inside a unit the mouse looks round at once: the opt-in `camera.Config.MouseLook`,
  `cameras.MouseLook`, `cameras.MouseLookKey` and `camera.MouseLooker` are gone, and the cursor is
  captured while a camera rides `Inside`.
- A and D strafe (`driving.Shooter`, the default keys inside; `driving.Strafe{Way}`,
  `steering.Driven.Side`, `Helm.RequestSide`): `entity.Velocity.Side` is the speed across the
  heading, to the right over zero, which `Delta` adds, so the unit moves sideways facing on;
  `Tank` still turns on A and D for the arrows behind a unit and the demos that drive from outside.
- Space jumps inside a unit (`driving.JumpKey(Space).In(camera.Inside)` among the driving's
  defaults), sprinting with Shift too: `control.KeyDown` is a key going down whatever else is
  held, which `JumpKey` binds; the world's pause is Shift+P (P alone freezes the sun), navigation's `Routes`
  Shift+R.
- board-topography runs the gravity plugin: its walkers stand on the board's surfaces, leap on
  Space and fall off a deck's edge.
- Fixed: a jump at a bridge's railing in first person ended with the unit turned along the
  bridge and sliding. A wall holding a unit left a residual of its speed (`Velocity.Slow`,
  `SetDelta`), which `SetDelta` took for a heading once the hand was off and the course's
  speed ran along it: what a wall leaves of the speed below a ten-thousandth is a stop, facing
  on; the driving lets go of a unit held still at once (`Course.Speed` is no momentum then) and
  asks for no speed, side speed either, whenever the hand is off. A wall — the ground's or an
  entity's, a pier — turns no unit carrying a `steering.Driven`, the keys held or not: a failed
  leap at it pushes the unit back facing as it stood (it was turned 90° along the wall with the
  keys let go in the air). board-topography's walkers
  leap 1.5 m: a leap as high as the railing (1 m) never cleared it. `unit.Standing` carries
  `Feet`, `Level` and `Reach`, and `unit.Fallen` holds only with the feet down at the cell's
  ground: a body over water in the air or on a deck has not fallen in, one landing in it has.

**Ceremony's store behind a contract: the binding `ceremony/goke`** (ceremony v0.2.0, goke v3.4.0)
- The world runs ceremony through its binding over goke, imported as `cgoke`:
  `world.Plugin.Effects()` is a `*cgoke.Effects` (the register embedded, the runtime beside it:
  `Cast`, `CastFor`, `Dispel`, `Has` without a command buffer; `Effect.On` is gone), the plans
  run by `cgoke.NewPlans`, a kind's components spawned by `cgoke.Spawner` and named to a save
  by `cgoke.LoadComp` (`comp.Spawner`, `LoadToken`, `TypeOf` and `RowOf` are gone: a `comp.Comp`
  is `Type`, `Row` and `Fill`).
- A plugin's pass binds its hosts to the columns of its query — `cols := cgoke.NewColumns(qb);
  host.Bind(cols)`, `cols.Own(&s.col)` for a column it reads itself — and runs them
  over each block with `cols.Row(cursor)` (`Run(t, row, n, about)`, `RunWhere`,
  `PairRules.Read(q, row, i)` in place of `InChunk` and `At`); `host.Tick` carries no command
  buffer and `world.Plugin.Tick` takes the step alone.
- `kind.Spec` takes a `plan.Planned` (`plan.New`); `navigation` reads `store.Mind`.
- `bench/behaviour_test.go`: `Benchmark_Plans_Tick`, `Benchmark_Rules_Moving` and
  `Benchmark_Effects_Tick` measure the behaviour a tick, so a change in ceremony or its binding
  is held to the numbers.

**Behaviours moved out to [`ceremony`](https://github.com/kjkrol/ceremony) v0.1.0**
- How entities behave — rules, plans, effects, roles, commands, facts — is the library
  `github.com/kjkrol/ceremony`, which gram builds on with goke as the store; its language is
  documented there (`doc/ceremony.md`), and nothing of the game is in it. What moved:
  `entity/tag` → `ceremony/tag`; `entity/kind/comp` → `ceremony/comp`; `rule/effect` →
  `ceremony/effect` (without `Look`, `Sprites`, `Looks`); `rule/cond` → `ceremony/cond`;
  `rule/act` → `ceremony/act`; `rule/plan` → `ceremony/plan` (with the store's part for now:
  `plan.Mind`, `plan.Plans`, `plan.NewPlans`, `plan.PlanID`, `plan.MaxSteps`); `rule` (`Part`,
  `NewPart`, `Plays`, `Played`, the commands `Put`/`Take`/`Toggle`, `Trigger`) and
  `entity/label.go` (`Label`, `LabelOf`, `Whom`, `Named`, `Group`, `World`, `ID`) → the root
  `ceremony`; `rule/message.go` → `ceremony/fact` (`fact.Fact`, `fact.From`, `fact.Subject`,
  `fact.Message`, `MaxChain`, `AskLife`); `internal/steps` → `ceremony/internal/steps`;
  `plugin`'s `Rules`, `PairRules`, `StepRules`, `Columns`, `Own`, `Side`, `SideOf`, `Marks`,
  `Tick`, `TickSource`, `About`, `Met`, `Placed`, `Aimed`, `Hosted`, `ErrUnhosted`,
  `ErrHostBuilt`, `Host` → `ceremony/host`; `internal/hosts.Deliver` → `ceremony.Deliver`;
  `control/command.go` (`Command`, `Queue`, `CommandQueue`, `Carrier`, `Issued`, `Routed`,
  `Unwrap`) → `ceremony/command`. `plugin.Installer.Hosts` takes `host.Host`s,
  `plugin.CommandHandler.Queues` hands back `command.CommandQueue`s.
- What stays in gram: `entity` (`Base`, `Position`…), `entity/kind` (`Spec`, `Define`, the
  roster), `control` (input alone: `Binding`, the triggers, `Context`, `Keys`, `Tool`), `plugin`
  (the extension contract), `clock`, the world's registers of effects, roles, plans and
  commands with `effect_commands.go`, and every plugin's moments, facts, words and knobs.
- A sprite's look under an effect is the world atlas's: `world.Atlas.Add(kind, size,
  look).Under(effect, look)` issues the twin slot and `WithRenderer` swaps it in; `effect.Look`,
  `Effects.Sprites`, `Effects.Looks`, `render.Dresser` and `render.Slot.Under` are gone, and
  every demo declares its looks on `s.world.NewAtlas()`.
- The player's id is `command.Issuer` (`control.PlayerID` is gone, `command.Nobody` in place of
  `control.Nobody`), and `Issued.Player` is `Issued.Issuer`: who gives a command from outside
  the entities, nothing of a player in ceremony.
- Facts are marked `fact.Fact` by a method `Fact()` and confirmed beside the type
  (`navigation.Blocked`, `Arrived`, `bullet.Flight`), knobs `effect.Knob` by `Knob()`
  (`steering.Steering`, `cell.Ground`, `Floor`, `Wall`, `collision.Physics`, `gravity.Pull`,
  `sky.Moon`, `vision.Sight`, `render.Appearance`; `effect.Alter[T Knob]`), as commands are
  `command.Command` by `Command()` and moments `host.About` by `Who()`.
- Saves written before do not load: the component types' paths changed.

**Conditions in `rule/cond`, rules in `rule/act`, plans in `rule/plan`: every clause says whom**
- `rule` is five packages: `rule/cond` the conditions, `rule/act` a rule's steps and branch,
  `rule/plan` a plan's loops, `rule/effect` the states, and `rule` what ties them to a game —
  the roles (`Part`, `Obeys`, `Plays`), the commands about effects (`Put`/`Take`/`Toggle` with
  `On`/`By`/`For`) and the messages (`From`, `MaxChain`, `AskLife`). The roles' tag family is
  `cond.Roles`, `cond.Role` what a `*rule.Part` is; `act.Rule` is the interface a host takes,
  `act.Build` a branch built by hand. A rule's steps and groups stand in a plan; a plan's
  cannot stand in a rule, and the compiler says so (`act.Step` is a `plan.Part`).
- A subject is a value with methods (Go 1.27's generic methods): the clauses are
  `cond.Self.If(x)`, `cond.Other.If(x)` (the other of the pair or the moment's subject; nothing
  holds and nothing is done while there is none), `cond.Around(n).If(x)` (each place within `n`
  rings) and `cond.On(plugin).If(x)` (a plugin's own entity); `x` an effect, a role, a word of
  the moment, `cond.Chance(p)` (drawn for whom it is asked), `cond.Always` or `cond.Not` of one
  of them. Clauses join with `.And` and `.Or`; `cond.Not` of a whole condition turns it round.
  A role of Self or Other at the top of a rule narrows whom the host walks; anywhere else it is
  a guard.
- A moment's words are the plugin's, with a side: `cond.Word[P]` made by `cond.NewWord(name,
  func(P) bool)`, `.OfOther()` of the other, `.Holds(v)` for engine code — `unit.Fallen()`,
  `unit.StandingOn(e)`, `unit.OnKind(k)`, `vision.SeesNobody()`, `vision.Closing()` (of the
  other), `bullet.Within(d)` (of the other), `bullet.Lying()`, `sky.FullMoon()`, `clock.At(t)`,
  `clock.Every(p, o)`, `gravity.HarderThan(v)`, navigation's Touch words as functions
  (`PushedByAlly()`, `Blocks()`, `WaitedLong()`…) and Blocked's `Stuck()`, `Cornered()`,
  `StrangerOnGoal()`, `IdleAlly()`, `IdleAllyOnMyGoal()`; a word of the wrong side is refused as
  the branch is built.
- A rule is `act.Branch[P]{Name, When, Then}`, every field required (`Name` at the top), a nil
  one panicking by the branch's name. The steps are the subjects' methods: `act.Self.Do(cmd)`
  (was `Apply`), `act.Self.Put(e)`, `Take(e)`, `Hold(e)`, `act.Other.Put(e)`,
  `act.Around(n).Do(cmd)`; `act.Steps` and `act.OneOf` order them with branches inside. A rule
  turning to places runs once a place: the smallest part of it holding every place clause, one
  ring a rule.
- A plan is `plan.New(name, root)` of `plan.Loop[P]{Name, When, Then, Until, Timeout,
  Cooldown}` on the fact `P` or `any`, in `plan.Steps` and `plan.OneOf`; `plan.Self` has a
  rule's steps and `Wait(d)` and `Idle()`, `plan.Other` and `plan.Around` are a rule's. A loop
  ends as its head says: `Until` is success once it holds, checked every tick from the loop's
  start before the steps — a fact's value in it, `cond.Self.If(navigation.Arrived{})`, is the
  fact come afresh since the loop began (at most 8 in one `Until`), a word of a fact holds
  while carried and holding, and the `Then` runs once from the start, the loop waiting after;
  `Timeout` fails it after `d`; `Cooldown` keeps it from beginning again within `d` of its
  last run (was `.Every`). A fact in a `When` or in `Not`, an `Until` of `Other`, `Around` in a
  plan are refused as the plan is built. A patrol is `plan.Steps` of two loops:
  `plan.Self.Do(navigation.Onward{})` with `Until: cond.Self.If(navigation.Arrived{})`, then
  `plan.Self.Wait(pause)`.
- `rule.Trigger{}` (was `rule.Triggered{}`), given with `act.Self.Do`, is how an entity sets
  off every command whose `By` names it.
- Gone: `rule.Branch`, `Rule`, `Step`, `Cond`, `All`, `Under`, `UnderCond`, `Playing`,
  `Paired`, `Chance`, `Apply`, `Hold`, `OneOf`, `Steps`, `Until`, `Wait`, `Idle`, `Self`,
  `Other`, `Here`, `Around`, `On`, `Plan`, `Build`, `Roles`, the frames `.Timeout(d)` and
  `.Every(d)`; `vision.Seeing`, `collision.Met`, `bullet.Reaching`, `navigation.Touching`;
  `unit.Over`, `unit.On`, `Standing.Fallen`, `Sighting.Nobody`/`Closing`, the Touch's and
  Blocked's exported methods, `Moonrise.Full`, `Flight.Lying`. `Here` is gone altogether: the
  cell under a unit is a word of `Standing`, `Around(0)` the cells under the box where a step
  needs them. A `rule.Command` without an `On` is no step.
- Saves holding a `Mind` written before do not load: the plans' shapes changed.

**The grammar of rules and plans; patrols as plans**
- A `rule.Branch` says when, on whom and what: `Branch[P]{Name, When, On, Do}`. `On` is required
  at the top of a rule and of a plan — `rule.Self`, `rule.Other` (the other of the pair, the
  subject of the fact), `rule.Here`, `rule.Around(n)` — and a branch inside a `Do` acts on what
  the outer one does unless it says otherwise. `ForOther`, `Here` and `Around` as steps went.
- Conditions: a predicate, `All`, `Not` (of a predicate or a condition), `Under(e)` with
  `.On(entity.World)` or `.On(plugin)`, `Playing(role)`, `Chance(p)`, a moment's own word
  (`rule.Paired(role)` underneath). `Free`, `During`, `While`, `Self(tag)`, `Other(tag)`,
  `Carrying[T]()` went; `Chance` is a condition, not a step; `Once` and `Either` are written out
  of the bricks.
- Steps: `Put(e)`, `Take(e)` (the commands `Put`/`Take`/`Toggle` with an `On`; `Cast`, `Lift`,
  `Apply` of an effect and `Dispel` went), `Hold(e)` (was `Keep`), `Apply(cmd)` (was `Order`;
  `Trigger()` is `Apply(rule.Triggered{})`). In a plan `Until`, `Wait`, `Idle`; a branch of a plan
  takes `.Timeout(d)` and `.Every(d)` (`Timeout`, `Cooldown`, `Invert`, `Ordered.Until`/`Stay`
  went).
- A fact is a thing that happened: a plan's branch of a fact begins once as the fact comes to
  hold its When, runs its Do to the end though the fact goes, and not again until the fact comes
  afresh. `Through` went. The guard demo's rest, which began again every two seconds on the
  `Arrived` it kept, is once a coming.
- Messages: a command embedding `rule.From`, given with `Apply` on a branch whose `On` is
  `Other`, lands on that entity as a fact; a branch on the command's type answers it. `Ask`,
  `Agree`, `Refuse`, `Relay`, `Asked`, `Replied` and `Answer` went.
- A patrol is a plan: the unit carries its own `navigation.Round` (`NewRound(cells...)`), gives
  itself `navigation.Onward{}` for the next cell and waits for `Arrived`; `navigation.Patrol`,
  `MoveOrder.Round`, `Pause` and `Stood` went. `navigation.MoveTo.To` names the goal
  (`entity.Named`): a cell or a unit by name.
- Saves with a `Mind` written before do not load: the plans' shapes changed.

**Every unit holds the cell it stands on**
- The board has every unit hold the cell it stands on, every step: one spawned in the game
  (`world.Spawn`) holds its cell from its first step, and one pushed, thrown or moved by a game's
  own system while nobody leads it lets go of the cell it was `unit.At`, is `At` the one it stands
  on and has `unit.Entered` on. A unit in the middle of a step holds both its cells and is left to
  navigation, which plans a route again once its unit stands off it between steps
  (`navigation.Path.From`).
- `cell.Occupancy.Holders(c, visit)` hands over every hold of a cell: a game's own Occupancy
  implements it.
- `board.Holds` (Shift+O; `Plugin.ShowHolds`, `Plugin.HoldsRenderer` for a scene's composer)
  outlines every cell held in its holder's colour, a deck's further in.
- `examples/navigation/spawn` (`make demo-navigation-spawn`): N spawns a walker under the
  cursor, and the cells held are shown.

**One brick: `rule.Branch`, and plans a kind carries**
- The notation of rules and plans is one struct: `rule.Branch[P]{Name, When, Do}` — when, what.
  Given to a role it is a rule of the moment `P`; in a plan it waits for the fact `P` (`Through`,
  it goes on once begun though the fact goes); of `any`, it asks only of state. `When` holds the
  conditions as values — a predicate of `P`, `rule.All(…)`, `rule.Not`, `Under`, `Free`,
  `During`, `While`, `Playing`, `Self`, `Other`, `Carrying` — in the moment's own words:
  `vision.Seeing(role)`, `collision.Met(role)`, `bullet.Reaching(role)`, `bullet.Within(d)`,
  `gravity.HarderThan(v)`, `navigation.Touching(role)`. New steps `rule.Once(e, step)` (a rule's
  memory, named) and `rule.Either(a, b)`. `rule.Then`, `rule.If`, the step wrappers `Unless`,
  `Under`, `During`, `While`, `Playing` and the filters `All`, `Self`, `Between`, `Other`, `Having`
  as filters are gone; a host builds the Branch it is handed (`plugin.Hosted`).
- A plan is a value a kind carries: `rule.Plan(name, root)` in its Spec, as `rule.Plays`; the
  world defines it as the kind is registered. `world.Plans()`, `plan.Actor` and the package
  `rule/plan` are gone; the steps that last (`Until`, `Wait`, `Timeout`, `Cooldown`, `Idle`,
  `Invert`, `Ask`, `Agree`, `Refuse`, `Relay`, the facts `Asked` and `Replied`) are `rule`'s. A
  plan's shape changed, so saves holding a `Mind` do not load.
- The grenade's fuse is a plan the grenade carries — `Until` its `Flight` is `Lying`, `Wait`,
  `Order` a `Burst` — in place of an effect chained by `Then` and a rule of `Resting`.
- `examples/rules/guard` (`make demo-guard`): guards on a plan — patrol, step aside when blocked
  long, rest where they arrive, run to the gate while the alarm (A) is on.
- Fixed: a route of one cell drawn between two goals panicked the routes' renderer.

**The examples grouped**
- `examples/` is a directory a group of what the demos show — `start`, `look`, `rules`, `board`,
  `navigation`, `motion` — and a short name in it (`examples/navigation/spawn`); README lists
  them a table a group, simplest first, the animation, material and ember demos among them now.
  The make targets keep their names.

**The game's own keys listed apart**
- The list of keys (K) begins with the game's own under "Game": what it binds in its Stage's
  Controls section and its `players.SceneKeys`; the plugins' keys follow by plugin, the players'
  and the engine's last, under "General" (they were under "Game").
- A plugin's keys a game sets up (`driving.Tank`, `Compass`, `JumpKey`, `cameras.MouseLookKey`,
  `selection.FollowKey`) are bound in the Players section with the defaults: the demos moved them
  there.

**Bridges built by one set of rules, by a player too**
- `plugins/bridges`: a bridge is planned by `bridges/site.Plan` over a `site.Ground` — straight
  along one of the grid's directions, three cells at most (`site.Rules.Longest`), over water or a
  valley a figure deep (`Under`: the game's figures, not metres), its deck `Clearance` over the
  ground, never beside another bridge's span nor over a road but one crossing it square, its heads
  levelled at the deck (`Reshape`) without breaking a road beside them; a pier between every two
  spans. A game defines its kinds of bridges (`Plugin.Types().Define(name, Spec)`); a bridge is its
  parts, entities on the board: a band a cell and its piers. A level's file writes a bridge as one
  line, `{kind: bridge, from: [x, y], to: [x, y]}` (`Plugin.Spawn`, held to the rules at Populate,
  an error with the line), and `cmd/gramap` plans its bridges with `site` too: leaps from a road's
  cell to a head, the absurd spans and the bridges over slight dips gone.
- A player builds one with a tool in hand: `control.Tool`, `Take`, `Drop` and `Binding.With` —
  while a player holds a tool, its bindings take their triggers from those of no tool (the
  players carry it out, `Player.Tool`). Shift+B takes the bridge; a left click marks its first
  head, the cursor lays it out yellow where it may not stand (`Plugin.Reason` says why), green
  where it may; a click on green asks "Build the bridge?" (`Plugin.Window`), and Build levels its
  heads on a `ground.Shaper` (the topography's relief: `topography.Plugin.Flatten`) and spawns it at
  the next step.
- A diagonal road lies on a level cell alone (`ground.RoadFits`): never lower on one side than on
  the other.
- `camera.Picker.Pick` gives the height of what it picked, a deck a thin slab a line of sight
  under it passes (`topography`'s `solidAt`); `control.Context.Point`; `Board.LevelFor`,
  `ThinnestDeck`; `navigation.MoveTo.Level` (`EitherLevel`, `OnGround`, `OnDeck`), kept by the
  order and its goals: a right click on a bridge sends units onto it, one on the ground seen under
  it under it, and the goal's outline stands at its height. A route under a deck reads the ground
  at every eighth of a step under every deck over it (`pathfind.Levels.Over`), so a unit sent from
  a bridge down under it goes off the bridge and comes in from beside, never back from the head
  along the deck; one standing on its goal's cell on the other level plans on, and the goal's cell
  crossed on the deck on the way is passed, not stopped on.
- A bridge's deck and its piers are blocks (`world.Block`): the terrain bakes their shadows with
  its own as the sun goes — the sun's line from the ground passing through a block, a penumbra as
  the relief's — soft, and costing nothing between the sun's moves; a deck's pieces lying end to
  end on one line are one block. A deck stands on its beam in relief, its Height
  (`cell.Floor.Thickness`) down its long sides; the island's are 10 m thick (gramap's recipe
  `roads.thickness`, the clearance and the underpass worked out from it). `world.Slot.Upright`
  stands a sprite true in relief — on the four sides of its box from its Altitude up its Height
  and over its top (`world.UprightLook`), never a billboard taller than it stands: the demos'
  piers.
- A uniform may be an array of vec4s (`gpu.Uniform.Size` over 16, a multiple of 4).
- A hold of the board's occupancy is of a cell on one of its levels (`cell.Occupancy.CanEnter(c,
  deck, …)`, `Enter`, `Holder`; `driving.Keeping.MayStep` takes the level too): kept a cell each,
  a walker on a bridge's deck and one on the ground under it share the cell. A route says which of
  its steps lie on a deck (`navigation.Path.Decks`), a step holds each of its ends on its level,
  and the board holds the cell a unit stands on under a raised deck on the level its feet are on.
- Over ground that does not take a walker only a deck's band does (`collision.Field.Overhang`,
  the board's): a walker pushed off a bridge's side is over the water, so a push never puts it
  there.
- A wall, a railing, never turns a unit a hand steers (`steering.Driven`): riding in it, walking
  into a bridge's railing no longer swings the view along the bridge.
- `board.Each[R](level, f)`: a plugin builds its own out of a level's lines.
- `ui`: a modal element left out — a window whose title says nothing — holds no input, nor does
  an anchor round an element left out or hidden: the bridge's window, there always, ate the wheel.

**Bridges begin and end in the middle of a tile**
- A bridge runs from a head to a head: a band from the middle of a flat tile at its deck into the
  bridge alone (`cell.Floor.Links` one way), no railings on it, so the road comes onto it from
  any side; no bridge ends in a point four cells share. Only Graded bands are bridges.
  `board.Bridges` lost `Reach`: a head flat at the deck takes the place of the ends on the ground.
  `entity.Lie.Ahead` lays a head half a link long from its middle.
- `Board.CellFor(p, feet, reach)`: the cell whoever stands at a point is on, a deck's over the
  ground's — navigation's and the driving's cell of a unit, the target of a right click — and a
  step along a deck through a corner passes over the cells beside it (`Leg.Decked`): a unit by a
  slantwise bridge's corner went on and off it for ever. Where a unit may stand is read point by
  point (`KindFor`, the decks' surfaces); a camera picks the deck over the ground, finer near a
  narrow one (`Board.NearDeck`, `NarrowestDeck`).
- A pan the world's edge stops in relief turns the view (left: the eye clockwise; right: the
  other way) or bows it towards looking down (forward); back, nothing.
- `cmd/gramap`: a bridge's heads graded flat at its deck, no road's corner planned over a deck;
  `area.sea` grows the area from the Earth until that many cells of sea lie round the land, the
  kept `units:` shifted with it; a `flat:` block (cell, road, deck) for `-flat`. Both Madeira
  maps are 204 x 106 cells; the flat demo's cells are 50, its figures 20, roads 44, decks 48.

**Bridges as bands: slantwise, on a hex, railed and drawn along themselves**
- Every grid gives its directions through `grid.Grid` — `Directions`, `Opposite`, `Offset`,
  `Step`, `Corner`, `Flanks` — with `grid.Way`, `Straight`, `Direction`, `Nearest`, `Exit`, `Rim`
  and `cell.Links.Has` on them; the copies of the square's table in the painter, the simple map's
  bands and covers, the planner, the field and `cmd/gramap` are gone. `ground.RoadFits(g, c,
  corners, links, run)` takes the corners in `CellOutline`'s order.
- `cell.Floor` gains `Links` and `Width`: a band that wide from the cell's middle out to the
  neighbours it names, the ground beside it the cell's own, through a corner reaching over the two
  cells flanking it. `cell.Rail{Keeps, Height}` lost `Sides`: a railing stands along both edges of
  a band carrying anyone. `Board.DecksOver`, `KindFor(c, p, feet, reach)` (a point now),
  `Reaches`, `Fenced`; `Along` counts a band's links; `Board.Railed` is gone.
- Collision's field holds slanted walls besides boxes (`collision.Field.Walls`,
  `collide.FieldWall`, aabbworld v1.12.0): railings and a band's raised slab, their ends free where
  the bridge ends; a shot strikes one where its step first touches it (`response.SweepWall`).
- The planner steps across no railing (the step's segment crossing it, a raised one on the deck's
  level alone) and slantwise along a deck over the corner it cuts; a leg along one holds no corner.
- A bridge is straight, level, its ends within `Reach` of the ground and its deck `Clearance` over
  it (`board.Plugin.WithBridges(board.Bridges{Reach, Clearance})`): broken as a map lays it, it
  panics with the file and the line of its entity; broken in the game, it is not built, said in the
  log.
- `world.Lie{Length, Width, Edged, Edge}` (`entity.Lie`): the board heads a band's entity along it
  and has it lie its length, Width wide, edged by its railings; the world lays a Lying sprite level
  over that rectangle (`LyingLook.Lay`) and `Slot.Edges(draw)` stands a sprite along its long
  sides — strips from above, quads lit by the sun in relief. The demos draw one deck sprite.
- `cmd/gramap` bridges slantwise in relief, cuts the ground under a bridge down to its deck, writes
  each bridge's `width` (the recipe's `roads.deck`, a cell's with `-flat`) and lays the map with its
  bridges' rules before writing it; both Madeira maps made anew. navigation-hex-demo crosses a
  river on a bridge at 60°.

**By name**
- Defining registers and hands nothing back; the handle is `Named(name)`, wherever a thing is
  built on, and a game keeps its names as constants — every demo has a `names.go`, each name with a
  suffix saying what it is (`Ef`, `Cmd`, `Role`, `Plan`, `Kind`, `Cell`), and its
  Stage's struct holds plugins alone. The default weathers have names: `weather.Clear`, `Fair`,
  `Cloudy`, `Rain`, `Storm`.
- Effects: `Effects.Define(name, spec)` returns nothing, `Effects.Named(name)` is the effect.
- Roles: `world.Plugin.Roles()` — `Define(name, rules...)`, `Named(name)`. `rule.Role` is gone
  (`rule.NewPart` is the world's).
- Plans: `world.Plugin.Plans()` — `Define(name, body)`, `Named(name)` the component of a kind.
  `plan.New` is gone.
- Commands: `world.Plugin.Commands()` — `Define(name, cmd)`, `Named(name)`.
  `game.Initializer.Commands` and `world.Plugin.Triggers` are gone.
- Kinds: `kind.Define`, `board.Units.Define` and `bullet.Shots.Define` return nothing;
  `kind.Named[P](reg, name)`, `Units.Named(name)` and `Shots.Named(name)` are the kinds, the row
  type checked against the definition.
- Nothing a game defines is the program's: the roles' tags and the plans' register were global
  and are each Stage's now (its world's). Two Stages may use one name for different things, and a
  Stage binds only the plans it defines.

**A level in a file, what stands on the board an entity**
- A game's map in a YAML file: `board.Plugin.Lay(fsys, path)` seeds the board in the Spawn
  section — drawn a character a cell under a legend of kinds (roles, names, groups), the relief in
  metres (`cells` or `corners`, `Level.Heights` for `topography.Seed`), roads along paths of
  points, every river a path down to where its water goes whose points turn
  its kind and width — and hands back a `board.Level`; `board.Spawn[Row](level,
  board.Sides)` seeds the world with its entities whose kinds have rows of `Row` — what stands on
  the board and the units, each a kind, a side (the commands the game gives it), a name, a group
  and the row's fields tagged `yaml`, a `cell.ID` written `[x, y]`. An error says the file and the
  line; an entity no Spawn took fails Populate. Every demo spawns its `map.yaml` so; their
  spawning code, layout helpers and board constants are gone.
- The demos' maps are their own files, their kinds, colours and styles each demo's own:
  `examples/island`, the island worked out in code, is gone. `plugins/board/water` stays, for a game working its rivers out of its heights.
- `board.NewEntities[Row](brd, shape, at)`: kinds of entities standing still on a cell —
  `cell.On`, a box at the cell's middle. Their knobs `cell.Floor{Allows, Height}` and
  `cell.Wall{Keeps, Height}` count in the cell's kind (`cell.Built` on the cell's entity,
  `Board.Built`, `Built.Over` in `Board.Kind` and `Board.Bare`): a trapdoor carries walkers over a
  pit until an effect opens it, a gate is planned round and pushed out of; a Floor's Height is a
  deck the topography stands whoever it carries on.
- `rule.Here` and `rule.Around` act on the entities standing on the cells too, never on the units.
- `cell.Now.Trodden` and `Stood` are gone: a plate is a sensor standing on the board, pressed in a
  `collision.Meeting` (`rule.Then[collision.Meeting]("press", rule.All, rule.Trigger())`).
- `relief.MeanOfCells` is the board's: `ground.MeanOfCells`. `kind.EntryOf(name, row)` and
  `world.Roles.Lookup` are new.

**Sight over a relief, exactly and as often as asked**
- board-topography fell to 8–29 FPS: 37 cones of 10 km sampled the relief every 50 m every step,
  a tick of 14–95 ms the engine caught up on. Now `ground.Profile` (`Along(origin, dir, length,
  visit)`) is Heights that knows its ground along a ray: the topography's relief hands a ray the
  points where it crosses a cell's edge or the diagonal its top is folded along, read off the
  corners, and vision reads the ground there (aabbworld v1.11.0, `Cone.Profile`) — exact, a few
  points a cell; a ground without one is sampled every `WithGroundStep` as before, the board's cell
  by default.
- `vision.Plugin.WithFrequency(perSecond)`: every observer scanned so many times a second of game
  time, the observers taking turns; the rules of a `Sighting` go on every step on what each saw
  last. board-topography scans 15 times a second: a tick of 2–3 ms, the frame bound by the GPU
  at 2560x1440. With heights a scan is shared among goroutines from two observers a worker.

**Gravity, steps, decks, railings, leaps; the planner on two levels**
- `plugins/gravity`: bodies fall, stand on what bears them and leap — a character's controller,
  one plugin in two modes, the world's dimension. `gravity.NewPlugin(world, Config{Pull})`: the
  `gravity.Pull` a knob on its entity (an effect turns gravity over); a kind carrying
  `gravity.Body{Leap}` falls, carried at a `world.Drift` the world's move pass adds to its walk.
  With heights it stands on the ground or a deck within its step (`WithSurfaces(board.Surfaces)`),
  follows a slope down, falls off an edge, strikes a slab with its head; a flat world bears it on
  what collision found it touching against the pull (a platformer; the pull turned up, it lands on
  the ceiling). `Leap{}` and `Away{Speed, Rise}` (aimed, a blast's knock-back) are an entity's own;
  `Landing{Speed}` is a moment for rules. `unit.Airborne` is on while a body is in the air, and
  `unit.Standing.Fallen` never is then (`Standing.Airborne`).
- `driving.Jump{Camera}` and `driving.JumpKey(key)`: a unit the hand is on leaps. The driving
  walks a unit only onto ground its domain may stand on on the level of its feet; one under
  gravity only where it may step up to, the rest physics.
- `world.Z.Step` (`Z.Reach()`: the step, a quarter of the height without one) and
  `ground.Surfaces` (`board.Plugin.Surfaces`, the topography's relief): the highest of the ground
  and a deck carrying the domain within the step of the feet, and the underside of a slab over
  them. `relief.DeckAt` is gone: a unit steps onto a deck from any side, passes under one it fits
  under. `cell.Floor.Along` is gone; `cell.Floor.Thickness` is a deck's slab, which collision
  strikes a unit too tall for (`collision.Band.Step`, `Band.Above`). `Board.KindAt(c, deck)` and
  `Board.KindFor(c, feet, reach)` are a cell's kind on one of its levels.
- `cell.Rail{Keeps, Sides, Height}`: railings along a cell's sides on a square grid — thin boxes
  in collision's field, a leap over their top clears them, the planner never crosses one. The
  demos' bridges have them on their long sides and a slab.
- The planner goes by the unit's Z in a world with heights: a cell under a deck has two levels,
  a route goes onto a deck within a step of it and off it only onto a surface within the step,
  under it only fitting under its slab — never a fall.
- `cmd/gramap`: a recipe's `roads.figure` (metres, the tallest figure as the game draws it) sets
  how high a bridge stands over a road under it.
- `bullet.Blast` has a `Subject`, the shot bursting: an aimed command under `ForOther` is about it.
- `examples/motion/platformer` (`make demo-platformer`): a hero in a side view under gravity, A and
  D walk, W jumps, G turns gravity over, a hard landing dazes.

**Madeira, roads as Transport Tycoon lays them, bridges and fords on the board**
- `cmd/gramap` makes a map of any stretch of the Earth at any scale out of a recipe
  (`cmd/gramap/madeira.yaml`): heights from the Terrain Tiles on AWS, the ground, the rivers, the
  roads routed and the ground graded under them, bridges and fords, laid on a board before it is
  written; `-flat` without heights. The board and board-topography demos are Madeira, 192 x 96
  cells of 333 m, in its true proportions; the old island is gone.
- Roads lie as Transport Tycoon lays them: `ground.RoadFits` (level, an even ramp of
  `ground.RoadSlope`, 10°, run straight up, or a level diagonal; a bend, a fork, an end level),
  `ground.RoadJoins` on a hex grid. `board.Plugin.Lay` refuses a road breaking it with the line,
  and the topography's Raise, Lower and Level take back whole what would break one.
- A bridge and a ford are entities standing on the board: `cell.Floor` has `Cost`, `Graded` and
  `Along`, the way a bridge is come onto — a unit stays on the deck it stands on, goes up onto one
  only coming along it from its end, and whoever comes from the side, a road under the bridge,
  stays under it. A road leads onto a bridge or a ford at its path's ends, `{onto: [x, y]}`.
  `cell.Crossing`, `Board.Crossing`/`SetCrossing`, `Layout.Crossings`, `network.Across` and a
  level's `crossings` are gone. A `world.Velocity` given to a kind of `board.NewEntities` takes the
  still one's place.
- `world.Slot.Lying()` lays a sprite flat — its looks under effects, frames and twins too: a
  `world.LyingLook` (the world's flat look, the board's lit look, the topography's billboards)
  lays it under what stands, in relief at the entity's altitude, on the ground where it stands
  higher.
- `world.Scale.Figures` and `Scale.Figure(m)`: how many times bigger than life a game draws its
  figures; speeds and sight stay real.

**The calendar's day**
- `calendar.Config.Day` is `DayRealTime`, `DefaultDay` `DefaultDayRealTime`: how much real time a
  day takes at tempo 1, counted in game time.

**Looks are the scene's**
- A flat board is lit by the atmosphere through the board: `board.Plugin.WithAtmosphere(a)`, a
  `board.Atmosphere` (`Sun`, `Air`, the shape of `topography.Atmosphere`), in place of
  `atmosphere.Plugin.WithBoard`; the demos call it, `topography.WithAtmosphere`, the painter's
  styles and `vision.WithViews` in their scenes, as the renderers are made.
- `vision.Plugin.ShowCones`, `HideCones` and `ConesShown` in place of `Hide(bool)` and `Hidden`.
- `atmosphere.Plugin.WithWeathering` is called as the atmosphere is made, its effects defined in
  the Plugins section, not in Effects.

**Saving and loading, the engine's commands**
- Saving and loading are the engine's: `game.Save{Slot}` saves the active Stage,
  `game.Load{Stage, Slot}` enters a Stage from its save — from any Stage, a menu's Continue —
  `game.Enter{Stage}` enters one afresh and `game.Quit{}` ends the game. Commands like any other,
  bound to keys or ui buttons; every Stage carries them, one without a world too, and the engine
  carries them out after the input. `Runtime.Save`, `Load` and `Issue` (a command given as nobody,
  how a ui scene without `Issue` gives its buttons') are the same at hand. A Stage's saves lie in
  `Props.Saves`, a file a slot.
- `game.Stage` has `Loaded()` in place of `Restore(Persistence)`: called instead of Spawn when the
  engine entered the Stage from a save. The `Restore` link of `game/stage` is gone.
- The players' default keys are K, F5 (`game.Save`), F9 (`game.Load`) and Shift+Esc
  (`game.Quit`) in every game; `players.Plugin.WithSaves`, `players.Save` and `players.Quit` are
  gone. The demos no longer load at start: F9, or scenes-demo's menu.

**Commands**
- A command is a `control.Command`: a type with the method `Command()`, confirmed where it is
  defined (`var _ control.Command = MoveTo{}`). Every command of the library is one, and whatever
  takes commands takes a `control.Command`, not `any`: `control.Queue`, `Issued`, `Carrier.Put`,
  `Give`, `players.Plugin.Issue`, `kind.Entry.Told`, `rule.Order`, `ui.Button`, `ui.Scene.Issue`.
  The binding built from a `Context` is `control.Build[C]` (it was `control.Command[C]`), its
  command's type `Binding.Type()` (it was `Binding.Command()`); `control.Routed`,
  `Contextual`, `rule.Router.Route` and `ui.About` hand back a `control.Command`.
- The register of a Stage's commands about effects is `world.Plugin.Commands()` (it was
  `Castings`), the type `rule.Command` (it was `rule.Casting`); the world's carrier is
  `world.Plugin.Carrier()` (it was `Commands()`).
- A command kept in a register is given to a key only as the register hands it back:
  `control.Give` panics for a `rule.Command` made on the spot.
- What a plugin gives is in its root package's `commands.go`: `board.Grid` (B shows and hides the
  grid), `players.Quit` (Shift+Esc), `players.ShowShortcuts` (K), `players.Save` (F5, given
  `WithSaves`), beside `Pan`, `Zoom` and `Give`; `atmosphere.Freeze`, `Later`, `Earlier`,
  `ChangeWeather`, `SetWeather` in place of `sky.Freeze`/`Later`/`Earlier` and
  `climate.Change`/`Set`; `world.Pause`, `Faster`, `Slower` in place of the clock's. The parts keep
  methods (`clock.TogglePause`, `sky.Shift`, `climate.Change`), no commands.
- A scene hands its input to `players.Plugin.Handle(events, runtime, composition)`, which also
  carries out `Quit`, `ShowShortcuts` and `Save` and runs the game's own keys
  (`Plugin.OwnKeys`). The list of shortcuts is the players' own scene, in every Stage that uses
  them (`game.Scenic`): `Plugin.Shortcuts(keys)` is gone.
- The default keys are the same in every demo and none repeats them: Space pauses (the world's
  tactical pause), Shift+Esc quits, K lists the keys, B the grid, F5 saves. `bullet-demo` fires
  on F.

**No hooking**
- A game hands its rules to nobody. `game.Initializer.Hook` and every plugin's `Hook` are gone: a
  rule is a role's, a role is played, and once `Init` returns the engine gives the rules of every
  role played to the plugin in use that catches their moment (`plugin.ErrUnhosted` for one none
  catches, naming the rule and its role).
- A plugin tells the engine the hosts of its moments' rules in `Install`:
  `plugin.Installer.Hosts(hosts...)`, a `plugin.Host` being a `Rules`, a `PairRules` or a
  `StepRules`.
- A kind of cell plays roles: `board.Plugin.Plays(kind, roles...)`; `cell.Entry.Roles` is gone.
- The world and the atmosphere play roles (`world.Plugin.Plays`, `atmosphere.Plugin.Plays`): a
  rule of a `clock.Moment` or a `climate.Weathering` fires while the plugin plays its role;
  `plugin.StepRules` takes a role's rule.
- `plugins/collision/hooks` and `plugins/vision/hooks` are gone: a plugin ships no ready-made
  reactions. The collision and vision demos write theirs in rules; `vision.Sighting.Nobody` and
  `Sighting.Closing` are the conditions they need.

**A plugin is an entity**
- Every plugin has one entity of its own in the world, called by the plugin's name
  (`world.Self`, made with `world.NewSelf(w, name, knobs...)` and embedded in the plugin): it
  carries the plugin's knobs, the roles the plugin plays and the effects it is under. A plugin is
  whom a command may be for — `rule.Cast(e).On(s.atmosphere)` — plays roles (`Plays`), and learns
  its knobs were turned from `Changed`. Made as the Stage is set up, found again by its name in a
  loaded game.
- The world is no exception: its own entity is the clock's, named by `entity.World` and by the
  plugin alike. `rule.While(plugin, e, step)` is `During` for any plugin's entity.
- A `climate.Weathering` is about the atmosphere's entity, no longer the world's: an effect its
  rule applies is a state of the atmosphere.
- A plugin's entity holds every effect at once (`effect.Wide`); units and cells still hold eight.
- The moon is the atmosphere's knob, `sky.Moon{Color, Strength, Face}`: an effect on the
  atmosphere turns the night's light and the moon's face (`Config.LightAt` takes the Moon).
  `sky.Moonrise` is the moment the moon comes up, with `Moonrise.Full`. The topography demo has a
  blood moon: at a full moon's rise, or on M.
- Saves made before do not load: the clock's entity bears a name now.

**A Stage defined in sections**
- `game/stage`: `stage.New(name).Plugins(f).Players(f).Cells(f).Effects(f).Rules(f).Commands(f).
  Kinds(f).Controls(f).Looks(f).Scenes(f).Shows(names...).Restore(f).Layout(f).Units(f).Update(f)`
  is a `game.Stage` defined a part at a time, always in that order: each link hands back a type
  with the later links alone, so a chain out of order does not compile; any link may be left out
  but `Update`. The Stage keeps its name, makes its stack, shows the first scene and tracks the
  Composition itself.
- What is defined out of its section is refused (`plugin/section`): a plugin used outside
  Plugins, a kind of cell outside Cells, an effect outside Effects, roles given to a plugin or a kind of cell outside Rules,
  commands outside Commands, a kind of unit outside Kinds, keys bound outside Players and
  Controls, drawing rules outside Looks, the board seeded outside Layout, units outside Units.
  Plugins takes anything; a Stage with an `Init` of its own is checked for nothing.
- Every demo and `examples/start/minimal` is defined so. `effect-demo` lost its roads.
  `atmosphere.Plugin.WithWeathering` may come after the plugin is used.
- One way to write a rule: `rule.On` and `rule.Moment` with its methods are gone, replaced by
  `rule.Then[P](name, filter, step)` and the package's steps.

**Commands, names and groups**
- What somebody asks for about an effect is one command, written as a sentence: `rule.Cast(e)`,
  `rule.Lift(e)` or `rule.Toggle(e)`, `.On(whom)`, `.For(d)`, `.By(source)`. Whom is
  `entity.Named(names...)`, `entity.Group(names...)`, `entity.World`, or the selection's
  `Selected(roles...)` and `Pointed()` (the entity under the cursor as the key is pressed). A key
  gives it with `control.Give(trigger, label, cmd)`, a script with `players.Issue`, a rule with
  `Order`; an entity sets off the commands whose `By` names it with the step `rule.Trigger()`.
  The game hands its commands to `ctx.Commands(cmds...)`, and a name one of them says that nobody
  bears, or one two bear, stops the game as it starts.
- An entity is called by what makes it: `cell.Entry{Name, Group}`, `kind.Entry.Named(name)` and
  `InGroup(group)`; it carries an `entity.Label`, saved with it.
- Gone, each replaced by the above: wires (`world.Plugin.Wire`, `rule.Wire`, `Wired`, `Signal`,
  the steps `OnWire` and `WhileWire`, `cell.Entry.Wired`), `world.Apply` and `world.Dispel`,
  `selection.Apply`, `rule.Part.Can` and `selection.Plugin.Abilities`. Saves holding wires do not
  load. `examples/rules/wire`, `trapdoor-demo` and `pressure-plate-demo` are written with commands
  for named cells and groups; `effect-demo` freezes whoever the cursor points at with F.

**A game without tags**
- What a plugin keeps of a unit is changed by that plugin's command: `players.Give{To}` hands it
  to a player, `selection.Allow{Selected}` and `Forbid{}` say whether it may be selected, and
  `kind.Entry.Told(cmds...)` has the entity give them itself as it is made — carried out in the
  first step. A kind names no owner and no Selectable tag, so one kind serves several players.
  `Player.Owner()` is gone; `selection.Plugin.IsSelected` is a drawing rule's condition.
- `rule.Other(role)` lets through the pairs whose other plays a role; `vision/hooks` are rules
  for a game's roles to obey — `Flee(threat, fleeing)`, `Chase(prey)`, `Search(prey, looked)` —
  and `hooks.Tags`, `DefineTags` are gone.
- The cells' tags of places are gone (`cell.Tags`, `cell.Family`, `cell.Tag`, `cell.Entry.Tags`,
  `unit.Standing.Places`): a place is a role its cell plays, or what it is called. Saves holding
  them do not load.

**Rules**
- `rule.Then[P](name, filter, step)` is a rule without a body: its steps are the package's own
  functions, the twins of a Moment's methods (`rule.If`, `OneOf`, `Steps`, `Apply`, `Keep`,
  `Order`, `Around`…), its conditions predicates of the moment — `unit.Standing.Fallen`,
  `unit.On(kind)`, `rule.Not(pred)`. A step its moment cannot run panics by the rule's name.
- A role a kind plays (`rule.Plays`) is hooked by the engine once `Init` returns; `ctx.Hook`
  remains for rules of no role and for roles cells alone play. One the Stage hooks itself is
  hooked once.

**Board**
- A state of the ground is a cover, the cell staying the kind it is: `board.Plugin.Covering(e)`
  is a slot of the board's atlas laid over the cells under the effect `e` along a line of its
  own — cutting the corners of a block of cells, a cell alone a diamond — not along the cells'
  edges; on the simple map, a square grid (whole cells on any other). `Board.States(c)` and
  `unit.Standing.States` are the effects on a cell, `unit.Over(e)` the condition of standing on
  one under `e`; `effect.Effect.Shows` has an effect that alters nothing change its entity as it
  begins and ends. `examples/rules/effect` keeps grass, road and water what they are: snow and ice
  are effects turning their knobs, drawn as covers.
- `render.Frame.SpriteBlendPart` blends a part of a sprite over a part of a tile.
- A kind of cell is what it is, never how it looks: `cell.Kind.Color`, `cell.Kinds.Draw` and the
  board's own atlas are gone. `board.Plugin.WithRenderer` takes the game's atlas
  (`Plugin.NewAtlas`) and panics on nil; the simple map lays the ways and crossings as bands cut
  out of their kinds' sprites (`render.Frame.SpriteFan`: a polygon filled with the part of a
  sprite under it), so a way shows its kind's look as a cell of the kind does.
- `Board.At(x, y)` is the cell at grid coordinates (it was `CellIndex`); `board.Plugin.Board()` is
  the board (it was `Res.Logic.Board`).

**Drawing**
- `effect.Effect.Look(sprite)` is the atlas slot drawn under the effect in place of a sprite,
  issued as it is first asked for — in the scene's `Layers`, where the atlas is drawn — and
  swapped in by `world.Plugin.WithRenderer` itself, after the rules of `Draw`.
  `effect.Effects.Named(name)` finds a defined effect again at building. `examples/rules/effect`
  is laid out a section a thing: plugins, player, cells, effects, roles, kinds, scenes.
- `render.Swap(twins, when...)` draws an entity as the twin of the sprite it would be drawn with,
  from a table a sprite a kind: a kind's own look under a state, swapped in under the effect's
  marker (`e.Mark().In`), a twin a way faced after `Facing`, a kind with no twin left as it is;
  two states compose in the order the rules are given. `render.With` takes conditions too.
  `examples/rules/effect` freezes each kind in its own look this way, the `frozen` effect left to
  the knobs it turns; `Alter(Appearance)` remains one look for every kind.

**Demos**
- `examples/motion/bullet`: a soldier on WSAD (`navigation.DriveBindings`) shoots rounds with Space
  the way it faces and throws grenades with G at the cursor, over a low wall and into a high one;
  a wound, a fuse and its bang are effects, the shots' doings rules of `collision.Meeting`,
  `bullet.Landing`, `Resting` and `Blast`.

**Bullets**
- `plugins/bullet`: shots as entities of the world a `Shoot` spawns at a unit's muzzle — by a
  player from its selected units, by an entity for itself, aimed at a moment's subject — defined
  by `bullet.NewShots(w).Define(name, Body{Size, Speed, Range, Gravity, Lands})` as an `Ammo`,
  flown by the plugin every step past the world's step cap and swept by collision, in an arc when
  thrown, landing where collision found a contact, at their range, on the ground or at an edge:
  a `Landing` for the rules (Struck with Other, Wall with Cell, Grounded, Left), the shot gone
  unless it `Lands`; a landed shot a `Resting` every step until a `Burst`, a `Blast` for every
  entity within its radius. A weapon is the game's: rules and effects over them.

**Effects**
- Several effects cast in one pass on an entity under none yet all land: the `Active` on its way
  to the entity carries every one of them, where only the last cast did, and a tag family they
  attach to it carries every one's tags, where only the last attached did.
- A rule's `ForOther` on a moment of one entity naming a Subject — a bullet `Landing`'s entity
  struck — acts on that one, as on the others a pair's moment met.

**Following and driving are the players'**
- A camera knows what it is fastened to: `camera.Fastening{Entity, How}` on every
  `camera.Fastenable` camera, `How` one of `Loose`, `Centred`, `Behind`, `Inside` (`Outside` all
  but the last), `camera.HowOf`. `camera.Mode`, `ModeOf` and `Rider` are gone;
  `control.Binding.In` takes hows (`In(camera.Inside)` for `In(camera.FirstPerson)`,
  `In(camera.Outside)` for `In(camera.Free)`).
- `players.Follow{}` (C, in a game with a selection) fastens the player's camera `Centred` over
  the one unit it has selected, or lets go; told by an entity as it is made
  (`Told(players.Give{To}, players.Follow{})`) its owner's camera follows it from the start. The
  players keep a `Centred` camera on its entity; `Pan` lets go, `Zoom` keeps. `selection.Follow`,
  `FollowSystem` and the tag `Followed` are gone; `selection.Plugin.Chosen` is the one selected
  unit of a player, a `players.Chooser`.
- `topography.Ride{Camera}` (V) takes a fastened camera closer round its entity: behind it,
  inside it (first person) where the game reaches the perspective, over it again; the camera
  system keeps `Behind` and `Inside` by the camera's fastening. `topography.Follow`, `Drive`,
  `LookOut` and `Plugin.WithSelection` are gone; the topography never knows the selection.
- `players.Drive{Ahead, Turn, Way, Sprint}` is the player's hand, summed a tick into
  `players.Hand` (`Plugin.Hand`, `OwnHand`); navigation, given the players
  (`navigation.Plugin.WithPlayers`), steers each unit by its owner's hand — the unit the owner's
  camera is fastened to, else the units it has selected — writing `steering.Driven`; the
  topography's camera system writes only the eye's part of it (`Face` while aiming, `Flown`,
  `Climb`). `navigation.Drive` and `DriveBindings` are gone: `players.DriveBindings()` (W, S, A
  and D outside any entity, for a game to bind in place of the camera's keys),
  `players.DriveKeys(up, down, left, right)` (four keys into a `Way`), and the players' defaults
  drive the unit the camera is fastened to (W, S, A and D riding inside it, the arrows behind it).
  A unit driven carries the marker `navigation.Driving`; a tick without a hand brakes it and, once
  it stands or has an order, its `Driven` is taken off, so it steps aside again. A contact only
  sensed — a shot — bumps no unit under orders.
- `split-screen-demo` has no systems of its own: each block is told `Give`, `Allow{Selected}` and
  `Follow` as it is made, driven by its player's `DriveKeys`.

**Spawn in the running game**
- The command `world.Spawn{Entry}` adds an entity of a kind to the running world, as `Seed` does
  before the game; `world.Plugin.Spawn` gives it as the game's own. The world's spawn system
  carries it out at the next step of the simulation, after the plans, refusing with a log line an
  unknown kind, a wrong row, a full world, a size out of bounds or a box past an open edge. After
  a load the room left under `Config.Entities.MaxCount` is counted from what was loaded.

**Swept entities**
- `collision.Sweep` marks an entity that moves itself further in a step than the world's cap: the
  space holds the stretch of its step for the tick, every pair and every solid box on the path is
  refined to the segment, and the nearest contact alone stays. `Contact.Along` says where along the
  step it lies, `Contact.Sensed` that the contact was only detected. A swept entity is a sensor
  whatever its `Physics`; two swept pass through each other; `Sweep.Ignore` (with `Ignoring`) is
  the one entity it passes through, its shooter; a wrapping world refuses it. Saves carrying a
  `Collider` from before do not load: `Contact` grew.

**Collision with heights**
- In a world with heights a pair of colliders meets only where the heights the two span overlap
  (`collision.Band`, `BandOf`, `Everywhere`), and the ground stops an entity only in a solid cell
  whose own band — from below up to its kind's `Height` over its level — meets the entity's:
  `collision.Field.Solid` takes the entity's band beside its layers. Whatever says no height (no
  `Z`, a `Height` of 0, a solid kind without `Height`) spans every height and meets all; a flat
  world asks none of it. Two short units on stepped or sloped ground, their bands apart, now pass
  each other.

**Rules hooked by the Stage; roles**
- `game.Initializer.Hook(rules...)` hooks each rule, and every rule of a role, on the plugin in use
  that hosts its moment, after the plugins are used and before `Init` returns; a rule none hosts is
  an error wrapping `plugin.ErrUnhosted`, named by its `String`. A plugin's own `Hook` still works
  until the Stage's `ecs.Setup`.
- `rule.Role(name)` is a behaviour entities play: `Obeys(rules...)` narrows each rule to its
  players on top of its own filter. A kind
  plays roles through `rule.Plays(roles...)`, a cell through `cell.Entry.Roles`; `m.Playing(role,
  step)` asks it of an entity or of a place `Around` turned to. 64 roles a program, saved by name.
- `cell.Now.Stood` (`Trodden`) says a unit stands on the cell.
- `climate.Weathering` rules are hosted by a `plugin.StepRules`, like the clock's: run once a
  step, a filtered or narrowed one is refused with `plugin.ErrUnhosted`.
- The roster's `kind.Role` is `kind.Template`, and `Roster.Cell` is what every cell a board makes
  carries.

**A box pushed out through an open edge leaves**
- Collision writes the box of whoever it pushed out through an open edge to its `Pos`, as
  aabbworld v1.10.0's `collide.Engine.Left` now tells it (a `collide.Leaver`, id and box). Before,
  the push stayed in the index: the box kept its place over what had pushed it, was marked
  `Outside` and unmarked every step, and was never despawned. Needs aabbworld v1.10.0.

**No Go code in a rule; drawing in `render`**
- `rule.Each`, `rule.Every` and `rule.Pair` are gone: a rule is `rule.On` alone, its Go no more
  than the conditions of `If`. What a plugin did through them is its own work in its own pass.
- The ground's pace: the board's pass over its units writes each one's `steering.Pace{Share}`
  (1/cost of the cell under it, the slope the way it goes) and the world's velocity pass
  multiplies the speed by it — from the step after the unit stood there, a step late.
  `TerrainSpeed` is gone.
- Navigation answers bumps by reading the `collision.Collider` contacts of its units under orders
  in its own pass; it hooks nothing on collision.
- `chooks.CountContacts` and `LogContacts`, `vhooks.LogSightings` and `bhooks.LogFalls` are the
  plugins' options: `collision.Plugin.WithStats(&stats)` (`collision.ContactStats`, was
  `hooks.ContactStats`) and `WithLog`, `vision.Plugin.WithLog`, `board.Plugin.WithLog`.
  `plugins/board/hooks` is gone.
- The weather on the board is the atmosphere's own system (`weathering.Weathering.System`), not
  a rule of the clock; `Weathering.Rule` is gone.
- Steering by command: `steering.Away{From}`, `Toward{To}` (aimed at the moment's subject) and
  `Turn{Angle}`, which an entity gives itself and the world carries out through its `Helm`, one a
  step. `vision.Sighting.Subject` is the nearest one seen; `Sighting.Helm` is gone. An aimed
  command now fails while the rule's moment names nobody.
- `vhooks.Flee(tags, fleeing)` is two rules — away from the nearest Threat, else from the nearest
  one closing — run `During` an effect the game puts on the world; `NewFlee`, `Flee.Rule` and
  `SetEnabled` are gone. It flees the nearest, not a weighted sum of everyone in view.
  `vhooks.Chase(tags)` heads at the nearest Prey; looking round when none is in view is
  `vhooks.Search(tags, vhooks.Looked(w, d))`, once every `d` of game time (it was wall time).
- `world.Dispel{Effect}` takes an effect off the world, beside `world.Apply`.
- `climate.Weathering` is about the world's own entity (`World`, `Who`), so its rules may cast a
  state of the game.
- Drawing rules are `render`'s: `render.Appearance` (`world.Appearance` is an alias),
  `render.Over`, `As`, `With`, `Show`, run every frame by `render.Rules`, given with
  `world.Plugin.Draw` and `vision.Plugin.Draw`. `world.Facing` picks the sprite from the way an
  entity goes. `world.Drawing`, `vision.Viewing`, `vision.ShowViewOf` and `plugins/world/hooks`
  are gone; `vision.Plugin.Draw(render.Show(selected.In))` draws the selected views alone
  (`tag.Tag.In` is the condition of carrying a tag). `chooks.HitOverlay` is a `render.Rule` for
  `world.Plugin.Draw`.

**Rules in one place: package rule**
- `plugin.Rule`, `Tick`, `TickSource`, `Marks`, `MaxFamilies`, `ErrUnhosted` and `ErrHostBuilt`
  are `rule`'s; `rule.Rule` is a sealed interface, made by `rule.On` (a value of any other kind no
  longer compiles as a rule). The hosts (`EachHost`, `PairHost`, `ListHost`, `Own`) are `rule`'s
  too and `plugin/host` is gone; `plugin` keeps the plugin contract alone. In `rule`, `On` and
  its filters are in `rule.go`.
- Plans are package `rule/plan`: `plan.New(name, body)` (was `rule.Plan`), `plan.Actor`,
  `plan.Command`, `plan.Mind`, the asks (`Asked`, `Replied`, `Chain`, `Answer`), `plan.NewPlans`
  (was `rule.New`). The engine running the steps of both is `rule/internal/engine`; `rule.Step`
  and the plan's types are its aliases. Saves name the mind and the asks after the engine now
  (`engine.Mind`), so a save from before does not load.
- `plugins/board/internal/rule` is `plugins/board/internal/moments`, out of the way of `rule`.

**gram's core out of the world; the world tidied**
- `entity` (with `entity/kind`, `kind/comp`, `entity/tag`), `clock` and `rule` (with
  `rule/effect`) are at the module's top beside `plugin`, `control`, `render` and `camera`:
  `github.com/kjkrol/gram/rule`, not `…/plugins/world/rule`. Every plugin and game used them and
  none imports a plugin; `plugin` itself imported `plugins/world/entity/tag`. The world still
  makes and runs their systems and registers their components; `steering` and `view` stay its own.
- Removed, as no game used them: `world.Plugin.Attach`, `Detach` and `Declare` (components come
  and go through effects and the plugins' facts), `Bodies`, `NewBodies` and `Kinds.Reserve`,
  `comp.Template.WithEffect`, `Clock.Now`.
- The world's drawing rules (`Overlay`, `As`, `With`, `Facing`) are `render`'s now (`render.Over`,
  `As`, `With`, `Show`; `world.Facing`) — see above; `examples/look/appearance` shows them
  changing what is drawn while the Appearance stays as it is.
- No longer public: `VelocitySystem` and `MoveSystem`, the `Renderer` type (`Plugin.Renderer()` stays),
  `Plugin.NewView` and `DropView` (`ViewFor` stays), `view.View.Refresh`, `clock.DefaultTempos`,
  `Clock.Paused`, `Tempo`, `SetPaused`, `SetTempo` and `Written` (the clock's commands set it),
  `steering.Steepest`, `effect.MarkerPrefix`.
- Navigation's and collision's tests that composed a step of their own out of the world's move
  system run on the world plugin, as a game does.
- The world's register of kinds and tags is `plugins/world/internal/kinds`, its flat look
  `plugins/world/internal/look`; `world.Kinds` hands a game its part. `plugin/behavior.go` is
  `plugin/rule.go`.

**The last of the behaviours gone: rules alone**
- `world.Behavior` is gone: the world's `Hook` took a bare goke system and ran it before
  movement, beside the rules and plans; no game used it. `Hook` takes rules alone now, and the
  plans run first in each step.
- `collision.Struck` comes only to an entity that struck something; `Struck.Hit` is gone — a rule
  of it is `m.Apply(hit)`, with no `If`. `rule.EachHost.RunWhere` runs a host's rules over the
  entities of a chunk a moment is about.
- Files and tests named after behaviours carry the rules' names: `collision/meeting.go` and
  `struck.go`, `vision/sighting.go`, `plugin/host/rules.go`.

**The collision tidied: the answer's arithmetic in `internal`, the engine's insides hidden**
- The arithmetic of the answer to a contact — the impulse two sides trade, the footing that keeps
  a side off ground that does not take it — is `collision/internal/response`; the system hands it
  its sides. `Field` and `FieldBox` stay in `collision`.
- Removed, as no game used them: `ShapeTest`, `Contactee`, `BoxesTouch` and
  `Plugin.WithShapeTest` — overlapping boxes touch, the box is the shape; `hooks.ContactStats.Reset`.
  `Physics.Weight`, `Bounce` and `Immovable` are the plugin's own now.
- No longer public, used by tests alone: `collision.New` (the engine without a world plugin),
  `CollisionSystem`, `NewCollisionSystem`. The collision demo's save-and-load test, which tested
  the engine's index after a load, is collision's own now; the hooks' tests run the plugin in a
  world, as a game does, on helpers the collision's tests share (`collision/internal/collisiontest`).

**The navigation tidied: what stands alone in `internal`**
- navigation keeps the game's types (`MoveOrder`, `Path`, `Leg`, `Goal`, `Round`, `Patrol`, the
  facts, `Touch`, `Entered`, the commands, `Spacing`, `RouteStyle`) and the systems working on
  them; the route finder is `internal/pathfind` and the routes' lines on the GPU, with their
  shader, `internal/routes`. Their tests went with them.
- No longer public, used by no game: `PathRenderer`, `NewPathRenderer` (WithRenderer builds it),
  `RouteTier`, `EnteredName`.

**The topography in parts: the game's entries at the root, the vocabulary in two packages, the rest in `internal`**
- A plugin's code lies in three layers (CLAUDE.md, "A plugin's packages"): the plugin's package
  holds what a game constructs and drives it with — the constructor, `Config`, options, the
  commands it handles; public subpackages hold the vocabulary a game and other plugins share and
  the contracts plugins read; `internal` holds the machinery.
- `topography` holds the cameras' commands — `View`, `LookFrom`, `LookAt`, `Look`, `LookOut`,
  `Turn`, `Tilt`, `Follow`, `Drive`, `TurnStep`, `TiltStep` (were `cameras.…`) — and the shaping —
  `Raise`, `Lower`, `Level`, `Shaping` (were `relief.…`), carried out by a system of its own.
  `Plugin.Relief()` is a `topography.Relief`: `At`, `Step`, `Altitude`, `SetHeights` (was
  `*relief.Relief`; `GroundAt` is `At`).
- `topography/relief` keeps `Climbing`, `DefaultClimbing` and `MeanOfCells`; `topography/painter`
  keeps `Style`. `cameras`, `billboards`, `hexes`, `terrain`, `water` and the rest of `relief` and
  `painter` are in `plugins/topography/internal`; the cameras read their commands through
  `icameras.Orders`, which the plugin implements over its queues.
- Tests sit in the package whose code they test; what they share is `internal/topotest`.
- Saves made before this do not load: the heights' component (`relief.Heights`) moved.

**The board in parts: an API in packages, its machinery in `internal`**
- `plugins/board` keeps the `Plugin`, the `Board` (the terrain read and written: `Kind`, `Bare`,
  `Set`, `SetAll`, `Way`, `SetWay`, `Crossing`, `SetCrossing`, `Along`, the versions, `Touch`),
  the `Layout`, the `Map` contract and `NewUnits`; the rest is in packages of their own:
  - `plugins/board/cell`, what is said of one cell: `cell.ID` (was `board.CellID`), `cell.Kind`
    (`CellKind`), `cell.Kinds` (`CellKindDict`; `board.Plugin.CellKinds()` in place of
    `CellKindDict()`), `cell.Name`/`Named`, `cell.Domain` with `cell.Land`, `Water`, `Air`, the
    cell entity's `cell.Plot` and `cell.Ground`, `cell.Way`, `Crossing`, `Links`, the game's tags
    of places (`cell.Family`, `cell.Tag`, `cell.Tags`, was `board.Places`), the moment of a cell,
    `cell.Now` (was `board.Cell`), `cell.Terrain` and `cell.TerrainMap` (now with the Layout's
    tags, `TerrainMap.Tags`), the Layout's `cell.Entry` (was `board.CellEntry`) and
    `cell.WayEntry`, `cell.Occupancy` with `SingleOccupancy` and `MultipleOccupancy`;
  - `plugins/board/unit`, an entity on the board: `unit.At`, `unit.Mover`, `unit.DomainAt` and the
    moment `unit.Standing` (were `board.At`, `Mover`, `DomainAt`, `Standing`);
  - `plugins/board/grid`, the topology: `grid.Grid`, `grid.DefaultGrids`, `grid.Link` (were
    `board.Grid`, `DefaultGrids`, `Link`); `board.Toward` is the method `Grid.Toward`;
    `grid.Shape`/`ShapeOf`, square or hex, in place of `board.SquareShape`, and
    `Board.Shape()` of `Board.Square()`;
  - `plugins/board/look`, how a board is drawn: `look.Look`, `Dressing`, `EvenLit`, `Parallel`,
    `ParallelLook`, `Tile`, `FlatLook`, `Nothing`, `RenderState`, `MinGridCell` (were `board.…`),
    `look.Map` (the drawing part of `board.Map`) and `look.Renderer`, `look.NewRenderer(b, atlas,
    m, space)` in place of `board.NewRenderer`; a tile's `Sway` is nothing where nothing stands
    at a height;
  - `plugins/board/ground`: `ground.Heights`, `Cover`, `Readied` (were `board.…`).
- The board's machinery is in `plugins/board/internal`, which nothing outside the board imports:
  the cells' state and entities (`internal/terrain`), the rules of a `unit.Standing` and of a
  `cell.Now` with their systems and the board's own rule slowing units by the ground
  (`internal/rule`), the ground's cover and solid field (`internal/field`), the grids' types
  (`internal/grids`), the simple map's bands (`internal/draw`), and the release of the holds of
  whoever left the world, a system of its own now (`internal/occupancy`).
- The board's ground is a field of its own, inside it: `Board.Walk`, `Ready`, `Solid` and
  `Overhang` are gone; `Plugin.Cover()` is the cover (a `ground.Readied` too), and
  `Plugin.WithCollision` hands collision the solid ground.
- Gone, used by nothing: `Board.SetMany`, `TerrainMap.SetMany`, `Plugin.Top`, `Plugin.Slope`,
  `Grid.Contains`, `board.CellAABB` (the tests have their own), `board.HexCapStrips`,
  `Plugin.DefaultAtlas` (`WithRenderer(nil)` still draws from it). `board.Center(pos)` is
  `pos.Center()`, a method of `world.Position`. `NewBoard(grid)` takes the grid alone.
- Saves made before this do not load: the components' type names changed.

**Entities behave in one vocabulary: rules, plans, effects, commands, facts**
- `plugins/world/rule` is how entities behave (`doc/rule.md`). Two constructors, each taking a
  function that writes the steps for a builder (Go 1.27's methods with type parameters). A
  **rule**, `rule.On(name, filter, func(m *rule.Moment[P]) rule.Step)` — a `plugin.Rule` — is what
  is done at a moment a plugin catches in its own pass — a `unit.Standing` or `Cell`, a
  `vision.Sighting`, a `collision.Meeting` or `Struck`, a `world.Moving`, `Leaving` or `Drawing`, a
  `climate.Weathering`, a `clock.Moment`, a `navigation.Touch` — hooked on that plugin; the filter
  says whom it fires for: `rule.All`, `rule.Self(tag)`, `rule.Between(a, b)` (pairs, for a moment
  that is `rule.Met`), `rule.Having[T]()` (a component). A Moment's steps are instant (`OneOf`,
  `Steps`, `If` on the moment, `Not`, `Apply`, `Keep`, `Dispel`, `Chance`, `Unless`, `Under`,
  `Order`, `ForOther`, `Here`, `Around`); a lasting one is refused as the rule is made. There is
  no step running Go code: `Call` and `CallOn` are gone. A **plan**, `rule.Plan(name, func(a *rule.Actor) rule.Step)`, is the component a kind
  gives its entities: what they do over time, run by the world in every step of its simulation and
  saved with the game; an Actor's steps are the same and `When[F]`/`On[F]` (branches on a fact),
  `If`, `Until`, `Wait`, `Timeout`, `Cooldown`, `Idle`, and conversation between entities — `Ask`,
  `Agree`, `Refuse`, `Relay`, the facts `Asked` and `Replied`, a `Chain` of at most `MaxChain`,
  asks dropped after `AskLife`. One type, `rule.Step`, for both; a function writing part of either
  takes the Moment or the Actor. **Effects** are cast by steps: `Apply`, `Keep` (held while its
  branch runs, or while a rule keeps firing it), `Dispel`, `Unless`, `Under` — an effect's
  presence is a rule's memory. A rule keeping an effect someone dispelled has it back the step
  after; a plan's `Keep` gives way. `Chance(p, step)` draws from the world's seed
  (`world.Config.Seed`), the game time and the entity, keeping nothing; every `plugin.Tick` comes
  from the world (`world.Plugin.Tick`, a `plugin.TickSource`) with `Time` and `Seed`. A **command** is what an entity gives itself, `Order(cmd)`, the same command a
  player gives, fire and forget — in a plan a `Command` whose `.Until[F](…)` or `.Stay()` gives it
  once in a reactive branch: the world carries it (`control.Carrier`,
  `world.Plugin.Carry`/`Carrier`; the engine carries every `plugin.CommandHandler` a stage uses,
  `plugin.Tick.Commands` hands it to rules), the handler told who gave it
  (`control.Issued.Entity`, `ByEntity`; `CommandQueue.PutFrom`, `Queue.AddFrom`); an `Aimed`
  command is told the `Subject` of the fact it stands under or of the rule's moment. A **fact** is
  what a plugin tells an entity with a `Mind`, and how a plan learns what came of its commands
  (`Until[F]()`, a fact come afresh, or `Until(pred)`). `Mind{Plan, Running, Slot, Since}` holds
  at most `MaxSteps` (128) steps.
- **Markers**: states an entity switches on and off are bits of a plugin's family `States`
  carried for good (`comp.Marks[F]()`, the roster's defaults), never components put on and taken
  off — which moved the entity in memory, some 200 ns a time (`Benchmark_Marker_*`).
  Every effect has its own marker of `effect.States`, "effect.<name>", on while it runs
  (`Effect.Mark()`): what rules of any plugin filter by, `rule.Self(frozen.Mark())`; at most 63
  effects. `effect.Changed` is on for the step after an `Alter` rewrote an entity's components —
  the board learns of a cell's ground so — in place of `Active.Altered`, `effect.Idle`, the
  `effect.Idling` moment and `host.EachHost.RunRows`. `Active` stays on an entity, empty when no
  effect runs; navigation's `CellEntered` is the marker `navigation.Entered` (the cell is the
  unit's `unit.At`); collision's hit is an effect whose marker `HitOverlay` reads:
  `hooks.Hit(w, d)` hands back the `effect.Effect`, `ShowHits(hit)` and `HitOverlay(hit, with)`
  take it. Saves made before this do not load (`Active`'s slots changed).
- `effect.Then(next)` casts the next effect when one's time is up, not when it is dispelled. The
  world fires the clock's moments, in a system of its own just before the effects' pass; the
  `effect` package no longer knows the clock, and `effect.New` takes the namer of the markers.
- **Knobs apart from state**: a plugin gives knobs, components it only reads and an effect's
  `Alter` turns; what its system writes lives beside them, given where missing — an `Alter`
  ending puts back the original, which put back stale speed and heading before. `steering.Steering`
  is the knobs (`TurnRate`, `Reflex`, `MaxSpeed`, `Sprint`, `Accel`, `Brake`, `V0`, and `Halted`,
  standing whatever asked); `steering.Course` the state (`Want`, `Pending`, `Delay`, `Speed`,
  `WantSpeed`), a unit's default; `steering.Helm{*Steering, *Course}` asks (`Request`,
  `RequestSpeed`, `RequestSprint`, `RequestBack`, `Steerable`); `vision.Sighting.Helm` in place of
  `Steering`. `vision.Sight` loses `Seen` to the component `vision.Sighted` and gains `Ahead`, the
  sight looking the way the entity moves (`Sight.Looking`). Saves made before this do not load.
- `rule.Placed` moments stand on places of their own: `m.Here(step)` acts on the cells under the
  entity, `m.Around(rings, step)` on the rings of neighbours too, each cell once — `unit.Standing`
  is one, and `board.Cell`, every cell at every step while a rule of it is hooked, the board's new
  moment. Moments are data alone: their host tells the places round in `plugin.Tick.Around`. The
  unit's cell component is `unit.At{Cell}` (was `board.Cell{ID}`). A `clock.Moment` is the clock's own entity's (`Moment.Clock`): an effect a clock rule
  applies lands there, a phase.
- **A player acts by effects**: `selection.Apply{Effect}` puts an effect on the player's own
  selected units (an ability), `world.Apply{Effect}` on the world itself — its own entity, the
  clock's — a state of the whole game, which rules and plans read with the new step
  `During(e, step)` (`plugin.Tick.World`; `rule.New` takes the world's entity). The new
  `trapdoor-demo` (`make demo-trapdoor`): 1 and 2 pull two levers, each opening its own strip of
  trapdoors under whoever stands on it; J hastens the selected scouts. Cells carry the game's tags
  of places for good, `cell.Tags`, given in the `Layout` (`cell.Entry.Tags`; an entry without a
  `Kind` keeps the default), which rules of a `cell.Now` filter by (`rule.Self`), and
  `Standing.Places` are those of the cell under a unit; the `pressure-plate-demo` (`make
  demo-pressure-plate`) opens each strip while a scout stands on its plate, whoever stands there
  ordering `world.Apply`. The navigation demo's H, opening holes under the units, is gone.
- navigation: a patrol, `navigation.Patrol(pause, cells...)` — a `MoveOrder` with a `Round` walks
  to its goals in turn and round again, for ever, standing the pause on each; reached or given
  up, it goes on. The demos' wanderers are one kind, each with its own round, in place of a kind
  and a plan a row.
- `cell.Occupancy` lets go of whoever left the world: `Release(gone)`, called by the board every
  step. A despawned unit — fallen in, say — kept its holds before, its cell and the one it was
  stepping into, blocking them for good under `SingleOccupancy`.
- A plugin's own hooks and the ready-made ones are written on `plugin/host` (`host.Each`,
  `host.Every`, `host.Pair`): the board's terrain speed, navigation's bumps, vision's
  `ShowViewOf`, `world.Draw.*`, collision's `CountContacts`, `LogContacts`, `HitOverlay`, vision's
  `Flee` and `Chase`, the weathering's clock. New: `plugins/board/hooks.LogFalls()` and
  `vision/hooks.LogSightings()`. The demos: sight follows travel (`Ahead`), a caught prey gives
  itself a `Despawn` (`ForOther`), the witch freezes `Around(1, …)`, a frozen boat is `Halted`.
- Needs goke 3.2.4: 3.2.3 wrote an archetype's values in one order and read them in another when a
  component type was registered before the entities' others but put on them after — values landed
  in other components' columns (a board's cells with markers, from the first save).
- One carrier of commands a stage: the players give theirs to the world's (`Carrier.Put`,
  `Takes`, `Empty`); `players.Plugin` keeps no queues of its own, and its `RunPlan` no longer
  empties every queue at the end of a frame — which dropped an entity's `Despawn` given after the
  world's pass, so a unit that fell in never went. A command waits for its handler's pass;
  `CommandQueue` has `Empty` in place of `Clear`.
- Collision's hit is an effect: `hooks.Hit(fx, d)` defines it, `ShowHits(hit)` casts it on a
  `Struck` that `Hit()`s, `HitOverlay(hit, with)` draws it — in game time; `HitMark` is gone.
- Gone: `plugin.Behavior` (now `plugin.Rule`), `RegisterBehavior` (now `Hook` on every
  plugin), `vision.Between`, `collision.Each`/`Between`/`Every`, `board.Each`/`Every`,
  `world.Each`/`Every`, `effects.Each`/`Every`, `climate.Every`, `effects.Schedule` (a rule of
  the clock's `clock.Moment{Last, Now}` with `clock.At(t)` or `clock.Every(period, offset)`;
  `calendar.Daily`/`Yearly`/`Seasonal` give the period and offset; `weathering.Weathering.Rule`
  in place of `Schedule`). `plugin/host` gains `PairOf`, `EachWith`, `StateOf`, `SideOf`,
  `AnySide`, `ListHost` and `Own`; rules over one component share its column.
- Packages: `plugins/world/kind` is `plugins/world/entity/kind` (and `kind/comp`); the tags
  (`plugin.Tags`, `Tag`, `Any`, `Anything`, `MaxTagsPerFamily`) are the leaf
  `plugins/world/entity/tag`; `plugins/world/effects` is `plugins/world/rule/effect` (package
  `effect`), whose `Define` hands back an `effect.Effect` that casts on its own effects
  (`Cast`, `CastFor`, `Dispel`, `On`); `plugins/collision/behavior` and `plugins/vision/behavior`
  are the packages `hooks`: ready-made rules, whole, for a plugin's Hook —
  `hooks.CountContacts(&stats)`, `ShowHits(hit)`, `LogContacts()`, `HitOverlay(hit, with)` (for the
  world), `Chase(tags, every)`, `NewFlee(tags).Rule()`.
- `world.Despawn`, a command an entity gives itself to leave the world; `unit.Standing` carries
  the entity's `Domain`, `Standing.Fallen()` in place of `Fell(domain)`. The demos' falls and
  drownings are rules ordering `Despawn`; the effect demo's ice is rules keeping `frozen` and
  `slip` with `Keep`.
- collision: a push apart never puts a unit further over ground that does not take it — water to
  a walker, a hole: the side it would put there holds as at a wall and the other goes the whole
  way. `collision.Field` has `Overhang(layers, box)`, the board's field's; ground turning
  to water under a unit still lets it fall in.
- navigation's crowd is rules, as in StarCraft II, its own and unexported: hooked by the plugin
  unless a game gives its own with `WithCrowd`, and a game adds rules beside them with `Hook`. An
  ally standing makes way and stays aside while the one on the move goes on past
  it; one on the move stops on touching one of its order that has arrived (`MoveOrder.Group`, a
  fresh one each `MoveTo`; `LastOrder`, which every unit carries, the group it last came to the end
  of), so a group gathers round its point; one on the goal who does not make way — a stranger, an
  ally with no room — has it stand beside; anyone else
  is gone round, and with no way round it steps aside a while; of two head on the lower id waits.
  The rules are of the moment `navigation.Touch` — two units touching, their boxes or a
  refused step — which navigation hosts (`Plugin.Hook`, tag filters too). Commands `StepAside`,
  `Detour`, `Pass`, `Hold`, `Settle`, `Stop`, carried out for the unit that gives them, the
  engine's rules kept inside: a unit steps aside only where the ground takes it, no steeper than a
  cliff, nobody standing — never into water, a hole or a wall. Facts `Blocked` (with `WaitedOut`
  and `Cornered`) and `Arrived` for units with a plan; a `MoveTo` or `LookAt` a unit gives itself
  orders it alone. Navigation's own
  decisions about others are gone — its last word is the stall: a unit making no headway plans
  afresh, then stands. A step aside draws no goal outline.
- `players/owner.Allies`. `MoveOrder.HitUnit`: a unit struck, told from the ground — entity 0 was
  taken for the ground before.
- The topography demo has 20 of the player's units standing on the plateau, to watch the crowd.
- Saves made before this do not load: `MoveOrder` and `rule.Mind` changed shape, and the
  effects' components are of the package `rule/effect` now.

**Units belong to players**
- `plugins/players/owner`: whose a unit is — `owner.Family`, a tag a player (`owner.Of(id)`, saved
  by `owner.Name`), `owner.Obeys(owners, by)`; a leaf importing only the tags and `control`.
  `players.NewPlugin` registers the family with the world's kinds; `Player.Owner()` is the
  player's tag, given to a kind with `comp.Tagged`.
- A player selects, orders and rides its own units alone: `selection.Select` and `Follow`,
  navigation's `MoveTo` and `LookAt`, the topography's `cameras.Follow` and `LookOut` act only on
  what the issuing player owns; another player's selection stays. A unit nobody owns belongs to
  the virtual player `control.Nobody` (the game's code, a script, an AI run as nobody) and takes
  commands from it alone — a game whose players select units gives them their units.
- The demos give their units to the player at the keyboard; the island has a rival without a
  keyboard (`players.Add`) whose blue walkers start at every other stop; the split-screen demo's
  blocks are their players' by the owner tag (its `Driver` component is gone).

**Packages: the celestial sphere apart, the topography in parts**
- `plugins/atmosphere/celestial` is the celestial sphere, out of `sky` and the atmosphere's root:
  `Place{Latitude, NoonWay}` (`SunPath`, `Sphere`, `MoonAt`, `HeavensAt`), `SiderealTime`,
  `Phase`, `Way` and its values, `Heavens`, the stars (`Star`, `Stars`, `StarSky`,
  `RealStars`, `ScatteredStars`) and their catalogue, the moon's face (`MoonFace`) and the stars
  drawn on the GPU (`StarField`). `sky` imports it: `sky.Config.NoonWay` is a `celestial.Way`,
  `Sky.Heavens` a `celestial.Heavens`; `sky.SunColorAt` is the sun's colour at a height.
- The atmosphere's two renderers left its root, each with its shader: `atmosphere.Backdrop` is
  `backdrop.Renderer` (`backdrop.New`; `WithRunning` is `WithShown`, the stars and the moon
  alone), the flat world's clouds' shadows are `overcast.Renderer` (`overcast.New`).
  `Plugin.Renderer` and `Plugin.Clouds` hand them out as before.
- `plugins/topography` is the plugin over its parts, none of which imports it: `relief` (`Relief`,
  `New`, `Corners`, `Heights`, `HeightsRun`, `MeanOfCells`, `Climbing`, `DefaultClimbing`,
  `Shaping`, `Raise`, `Lower`, `Level`, the `Shaper`, the heights' and the altitudes' systems),
  `painter` (the board's Dressing in relief, the sheets, `Style`), `water` (the materials, `Shore`,
  `Shores`, `Flow`, the water layers, one `Shore` where there were two), `terrain`, `hexes` (the
  prisms), `billboards` (the world's Look in relief, the entities' shadows) and `cameras` (the
  views, the camera commands `View`, `Turn`, `Tilt`, `LookOut`, `Look`, `Follow`, `Drive`,
  `LookFrom`, `LookAt`, `TurnStep`, `TiltStep`, `LookStep`, `Control`, `Maker`, `Switch`). No
  aliases: a game says `relief.MeanOfCells`, `painter.Style`, `cameras.View`.
  `topography.NewPlugin`, `Config` and the Plugin's methods stay; `Config.Shaping` and
  `Config.Climbing` take the relief's types.
- The billboards ask the cameras through contracts (`camera.Rider.FirstPerson`,
  `camera.Eyed.Eye`, `camera.Projection.Sorts`), not their insides.
- `render/gpu` zeroes a texture as it is made (gogpu did not: a partial first draw showed another
  texture's old data) and frees a released resource only after the next submission the GPU has
  finished, not while a submission may still read it.

**The real sky: the stars, the moon, the sun setting**
- The night shows the real stars — the Yale Bright Star Catalogue to magnitude 6.0, 5080 of them
  (`celestial.Stars`), in their colours, twinkling low — turning round the pole over the climate zone's
  latitude with the sidereal time, drawn under the sky as GPU instances (~0.2 ms a frame);
  `sky.Config.Stars` picks `RealStars` (the default) or `ScatteredStars`, the made-up ones.
- The moon goes its own way along the ecliptic, 5° off it, rising and setting with the stars and
  drifting 13° a day eastwards among them; its face is NASA's CGI Moon Kit's, lit by its phase,
  its north towards the pole; it lights the night brighter (`moonStrength` 0.5).
- `celestial.Heavens` has `Sphere` (the celestial sphere as it stands), `Pole`, `Stars`, `OnSky`;
  `Turn` is gone.
- The sun sets behind the horizon as it goes down rather than vanishing; the sun's and the moon's
  discs keep their width on the sky, so they grow as the camera zooms in.
- The clouds hide the stars, the moon and the sun behind them, and take their light from the sky
  and the sun or the moon: dark at night, silver under the moon.

**Clouds: torn shreds and big heaps, looked up in a tile**
- A weather's cloud cover and how heaped its clouds are (`Billow`) are ranges thrown as it comes,
  like its wind (`weather.State.Clouds` is `[2]float32` now; `climate.Weather` has `CloudsTo`,
  `Billow`, `BillowTo`; `air.Weather.Billow`). The default weathers are clear (no clouds), fair
  (a few big heaps far apart), cloudy, rain and storm.
- The heaps are some 3000 world units apart, form whole as the cover reaches their own and grow as
  it grows on; thick ones darker underneath, their edges shining towards the light.
- The clouds' noise is periodic and baked once into a tile with levels (`air.BakeTile`,
  `air.CloudTile`, `air.HeapTile`); the sky and the terrain look it up per pixel — fixed to the
  world as the eye turns, evened out towards the horizon — and the terrain no longer bakes the
  cover every frame. Clouds on the sky cost 3.5–4 ms at 2560x1440 where they took 7.
  `air.CloudsOverhead` is gone: the sky's clouds are its own shader's.

**Switches and the hour**
- `atmosphere.Running` (`Config.Running`, `Plugin.SetRunning`, `Plugin.Running`) switches the day,
  the weather's changes, the wind, the clouds, what falls, the weathering, the stars and the moon;
  all on by default, none saved. Underneath: `climate.Running` (`Climate.SetRunning`),
  `Weathering.SetRunning`, `Sky.SetMoon`.
- `calendar.Config.Start` and `sky.Config.Hour` are hours on the clock, `time.Duration`s
  (`23*time.Hour + 30*time.Minute`), no longer parts of the day.
- The board-topography demo writes out its weathers and every switch to play with.

**The sun goes on smoothly**
- The sky's light goes on tick by tick (`sky.Config.Steps` zero, the default now), or in the
  steps a game asks for; it no longer jumps 3.75° every 96th of a day.
- The terrain bakes its shadows anew a strip a frame as the sun goes on — 0.4 to 0.85 ms of the
  GPU a frame at 2560x1440 where a bake of the whole took 5 to 10 at once — and all of it at once
  when the sun leaps a degree (a frozen light moved) or the ground changes.
- H (`topography.CoarseShadows`, `Plugin.WithCoarseShadows`) bakes the shadows half as fine a
  side: softer edges, about half the work.

**gram on WebGPU: Ebitengine gone, the whole picture on the GPU**
- The engine runs in a gogpu window (pure Go WebGPU over Vulkan) and draws through `render/gpu`,
  WGSL throughout; only `render/gpu` and `internal/engine` import gogpu. `GRAM_FPS_LOG`,
  `GRAM_FULLSCREEN`, `GRAM_VSYNC=off` for measuring; per-frame data goes through mapped staging
  buffers, Wayland's frame gating off.
- `render.Direct` sources draw with shaders of their own at their tier into a `render.Target`: the
  screen and the frame's shared, reversed depth buffer (`render.Depth`); `NewMeshShaderWith`,
  `Shader.Instanced`, `DrawMeshOptions` (depth, a prepass, instances, the frame's depth to read);
  `camera.SceneTransform` and `Transform.Unproject` from a camera's `Rays`.
- The relief's ground is a mesh of its lattice on the GPU (topography/terrain): the board painted
  flat, lit per pixel with shadows baked on the GPU, the clouds' cover, water only on wet cells,
  the grid, fog, and a skirt of level ground to the horizon. The heightfield, G and
  `Config.Heightfield` are retired.
- The world's entities are billboards drawn on the GPU against the ground's depth, their shadows
  draped over the terrain (`sky.Sun.ShadowOf`, `sky.Patch`); `Hides` is retired; from above the
  world's flat look draws its sprites as GPU instances (`world.DirectLook`, `render.Sprites`).
- The sky, the sun, the clouds on the sky and what falls are Direct sources; the views of sight
  are baked per observer and laid over the ground read from its depth, or over level ground along
  the camera's lines of sight, past a wrapping world's seam too (`vision.ShowViewOf` shows only
  the selected entity's); the routes are laid over the ground the same way.

**Hex boards in relief as prisms on the GPU**
- Over a hex grid the topography's ground is a prism a cell, a face down to each lower neighbour,
  coloured from the tiles composed once from above and drawn every frame into an image of the
  world; the board's tiles lay nothing, the units stand on it as GPU billboards, their shadows laid
  over whatever ground the frame drew, read from its depth.
  navigation-vision-hex's CPU drawing went from 1.2 to 0.25 ms a frame.

**The sea to the horizon, a brighter sun, steady waves**
- The sea's waves are noise of five sizes, shaded to and from the light, reflecting the sky by the
  way to the eye per pixel in a perspective, calming far off instead of flickering; they run along
  x — the wind's wander no longer swings the sea to and fro — the wind making them rougher.
- The sun is a white disc in a halo and a wider glare of its light, no longer greyed.

**Removed with the CPU composing of the relief**
- The topography's tile blocks, its tiles' light and shadows per corner, its clouds per corner and
  its parallel dressing workers (the dresser now only paints, in white), the CPU billboards,
  `sky.Sun.Shadow` and `sky.ShadowTier`, `air.Weather.Overcast`, `OvercastOn`, `Shadowed`,
  `OvercastQuad` and `CloudQuad`; `examples/webgpu-island` and `make demo-webgpu`.
  `topography.Plugin.WithShadows` now turns the terrain's GPU shadows off.

**Flat boards and their clouds on the GPU**
- A flat board seen from above is composed once and kept on the GPU (`render.Still`), composed
  anew only when a cell changes, its grid drawn by a shader; the board demo's CPU drawing went
  from 3.2 to 0.3 ms a frame at 2560x1440. A `look.Dressing` lighting every tile alike says so
  with `look.EvenLit`; the ways' and rivers' bands are now lit by the sun as the tiles they lie
  on.
- The clouds' shadows over a flat world are one draw on the GPU, their noise worked out every 8
  pixels: 0.6 ms of the GPU at 2560x1440 where they took about 6.5.
- `gpu.Draw` gains `Place` and `Tint`, `gpu.Kept` keeps triangles on the GPU.
- A flat world's views of sight are drawn on the GPU over level ground, past a wrapping world's
  seam too, for observers without a `vision.SightOutline`; one with it keeps its outline, cut by
  the entities as the scan found it.
- The navigation-vision demos draw their ground again: their composers take the topography's
  renderer.

**Animations move every frame**
- What is drawn goes by `clock.Clock.Shown`: game time run on past the last tick by the real time
  the engine holds toward the next (`Clock.Pending`), at the tempo. The sea, the rain and what
  sways no longer stand and jump when the frames outnumber the ticks (100 Hz against 60).

**The heights in runs of a fixed size**
- `topography.Heights` is a run of `HeightsRun` (1024) heights, `First` and `Count` saying which,
  on as many of the topography's entities as the relief takes, in place of one entity holding a
  slice: goke keeps them in its own memory and no longer logs a dereference at start. They are
  written when the ground changes, not every tick. A save's heights have a new shape.

**A try of WebGPU (examples/webgpu-island)**
- The island as a mesh the GPU raises from a texture of its heights, with a depth buffer, the
  sun's light and the shadows it casts through a 2048-pixel shadow map, a rippling sea, and 400
  units as boxes drawn in one instanced call, on gogpu (pure Go WebGPU over Vulkan): about 3 ms
  of the GPU and 0.2 ms of the CPU a frame at 1024x768 on an Intel UHD 620. The WGSL is one file
  per thing (`shaders/`). Behind the `webgpu` build tag; `make demo-webgpu` runs it.

**Shift sprints in first person; the hawk flies where the rider looks**
- Riding in a unit, W with Shift held drives it at its profile's `Sprint` times its top speed
  (`steering.Steering.Sprint`, `RequestSprint`; `steering.Driven.Sprint`, `topography.Drive.Sprint`),
  speeding up past the top `Sprint` times as quickly; following without the perspective, the up
  arrow with Shift does the same. The world still moves a body at most half its size a tick, so
  the island's walkers go about 3.75 times, the hawk about 2.5 times as fast. The weather's
  Shift+W holds with the camera free only.
- An entity that flies, ridden, holds its height over sea level whatever the ground under it
  does, and climbs and dives only along the way the eye looks: the camera writes
  `steering.Driven.Flown` and the look's rise (`Driven.Climb`, the sine of the pitch), the drive
  system goes as much less along the ground (`Driven.Slope`, 80° at the steepest), and the
  topography's altitude system climbs it by the rise over the run it made in the step. It keeps
  `unit.Mover.Clearance` over the ground, pushed up where the ground rises to it, and stays under
  `unit.Mover.Ceiling` over sea level; its `Lift` follows, so let go it keeps its height over the
  ground again. The island's hawk keeps its own height, 20 m, over the ground and stops 100 m
  under the clouds.
- The island demo's `Sprint` is 4.

**A day four times as long**
- A day is 16 minutes of game time unless the calendar says otherwise (`calendar.DefaultDay`;
  4 before): the sun, the light and the weather go by four times as slowly in real time.

**The ground traced on the GPU with its water, waves, clouds' shadows and grid**
- The traced ground (G) draws what the tiles lay over the ground: the sea's glint, its waves
  turning to the shore and breaking into foam on it, the water running down the rivers and over
  flowing cells, the glint where a river turns into the sea, the clouds' shadows, and the grid
  (B) where a cell spans six pixels or more — with the topography's own materials
  (`SeaGlint`, `RunningWater`), per pixel. It is traced at half the window's size, so its grid is
  about two pixels wide and soft.
- The dresser paints the board's water beside its albedo, in the same passes and repainted for
  the cells that change: running water's flow, the running and the still water's shine, the
  glint at a mouth, each with its coverage in a colour of its own, so what the tiles lay over the
  water — the coast's grounds, a road, a bridge — covers it here too (`heightfield.WaterLayers`,
  `FlowSpan`). The way to the shore from every corner is worked out anew only round the cells
  that begin or cease to shine (`dresser.Coast`), not as the ground is shaped.
- `heightfield.Surface` (`Painted`: albedo, water, shores, the grid) takes the place of
  `heightfield.Albedo`; the lattice is one image of four quadrants: heights, normals, the cells'
  tops, the shores.
- `render.ShaderSourceWith` builds a shader on the composer's library — its uniforms, helpers and
  every material registered (render/library.kage, split from compose.kage) — for a source drawing
  itself; no material may be registered after. `render.Direct.Draw` is handed the frame's
  uniforms (`render.Uniforms`, `UniformsOf`), so such a shader reads the sun, the air and the
  clock the frame set. `look.MinGridCell` is exported; `weather.kage` has `cloudShade`.

**S brakes, then backs away; the island's units four times slower**
- A driven entity asked back (`steering.Driven.Ahead` -1: S riding, Down following) brakes to a
  stop at its Brake, no longer at once, and then backs away at its V0 — a quarter of its top
  speed without one — facing as it does, as long as it is held, stopping at an edge behind it.
  `steering.Steering.RequestBack` asks for it: a `Speed` under zero backs away along the facing,
  and from one way to the other the steering brakes to a stop first. A backing entity's velocity
  (`world.Velocity.Value` under zero) keeps its facing through a bounce (`SetDelta`), and the
  board's slope slows it the way it goes, not the way it faces. A camera letting go of its unit
  leaves it braking, no hand on it, where it stopped it at once.
- The island in relief walks its units at three quarters of a cell a second, a quarter of what
  it did.

**The heightfield coloured from the board painted flat, lit smoothly, whole from a low eye**
- The ground traced on the GPU is coloured from the board's albedo: the whole board painted
  flat, 16 pixels a cell — every cell's base (the sea under a coast), the grounds running in,
  the ways and the crossings, as the tiles' ground sheet paints them (`dresser.Albedo`,
  `heightfield.Albedo`; `board.Plugin.Atlas` is the atlas it paints from) — blended between its
  pixels, so rivers, roads, bridges and coasts show on it; the kinds' flat colours are gone. It
  is painted anew for the cells that change, as the ground sheet is.
- The way the ground faces is worked out per lattice corner on the CPU as the tiles' light is,
  from the rise between the corners either side, and blended across a cell in the shader, so
  the light runs on smoothly from cell to cell; the terrain's shadows fade in over a penumbra
  instead of stepping.
- A line of sight going up from under the top of the relief — the eye riding in a unit looking
  at a peak — was clipped away before it marched; the range shows from a low eye now.
- The shader walks a line of sight cell by cell over the lattice and meets the two triangles of
  a cell exactly, passing over a cell whose highest corner it stays above with one read (a
  fourth image, the cells' tops); it stepped half a cell or more before and jumped over the
  steep peaks' tips, cutting them flat and the silhouettes into steps.
- The island demo's `TestShots` adds first person in one selected walker, the head raised,
  traced and as tiles.

**The clouds drawn pixel by pixel, higher; the heightfield traced at half size**
- The clouds on the sky are worked out per pixel: each looks along its own line of sight (the
  frame's `EyeAt`, `LookDir`, `LookDX` and `LookDY` uniforms, the camera's `camera.RayField`) up
  to the cloud layer and takes the clouds' noise there, so they stand still as the head turns;
  before, the noise was read at the corners of 64-pixel pieces and blended between them, and
  swam about. The ground's cloud shadows are worked out per pixel the same way. One noise on the
  CPU and the GPU (`air.Weather.Cloud`, weather.kage's `cloudField`): value noise on a
  permutation-polynomial hash mod 289, exact in floats on both. The layer hangs 6 km up
  (`air.CloudBase`; 3 before), so the clouds look far. `Weather.CloudQuad` takes the piece alone.
- The heightfield is traced at half the viewport's size and scaled up (`heightfield.Config`
  `Downscale`, 2 unless set; 1 every pixel), its normal from the cell's four corners alone, its
  shadows in 16 steps of three quarters of a cell, its march no finer than half a cell: a quarter
  of the pixels and a third of the texture reads a pixel. On the island's Intel UHD 620 the
  tiles' perspective ran at 30 frames a second, the heightfield traced whole at 30 to 40.

**The ground traced on the GPU from its heightmap**
- `topography/heightfield` is the topography's other way of drawing the ground: one shader
  traces every pixel's line of sight over the relief (heightfield.kage) — the heights a lattice
  image of 16 bits a corner, a colour a cell from the kinds' Colors, the ground split into the
  two triangles a tile is, lit by the sun with its shadows cast, hazed towards the Fog as far off
  as it lies — in place of the tiles, which lay nothing then (`look.Nothing`); what stands on
  the ground is drawn as before, a billboard the ground hides from the eye left out
  (`Renderer.Hides`). `Config.Heightfield` reaches it and G switches ([`Heightfield`],
  `Plugin.ShowHeightfield`); `Plugin.Renderer` is its renderer, for the scene's composer beside
  the board's. Drawn through every view, from above, isometrically and in perspective, from the
  camera's lines of sight (`camera.Rays`, a `camera.RayField`: the ray of a screen point from six
  vectors). Not yet measured on a GPU, nor drawn with the ground sheet's blends and water: a
  first cut, the kinds' colours only.
- `render.Direct` is a Source that draws a part of the picture itself, with a shader of its own,
  where its tier comes among the frame's pieces; the composer leaves a nil layer out.
- The island demo's `TestShots`, run with `GRAM_SHOTS` naming a directory on a display, draws
  the demo's views into PNGs — the isometric start, zoomed out, the perspective, the view from
  above, and the three with the ground traced on the GPU — for a look at what the GPU makes of
  a frame. It found the heightfield reading its images outside their texture regions (a flat
  black plane); fixed.

**The tiles dressed and the cones scanned on every CPU**
- The board's renderer dresses the tiles on several goroutines at once when the Map's Dressing
  is a `look.Parallel` and its Look a `look.ParallelLook` (`board.Plugin.WithWorkers`: 0 every
  CPU, as it starts; 1 none): every visible tile is Warmed on the frame's goroutine, the dressing
  made Ready, then the tiles are shared out in runs, each drawn by a Worker of the dressing and
  of the look into a frame of its own (`render.Frame.Branch`, `Append`) and appended in order —
  piece for piece the picture one goroutine draws. The topography's dresser is one: a worker
  reads the tops as Ready read them (frozen), keeps its own scratch and its own clouds, and
  writes only its own cells' light, shadows and bakes; the shores, met by the tiles round a
  corner, are warmed first. The island composes in 2.6 ms from above, 1.8 isometric and 3.9 in
  perspective through 1080p — 4.3, 2.7 and 6.8 on one goroutine (8 threads).
- Vision scans observers enough on several goroutines at once (`vision.Plugin.WithWorkers`), a
  scanner of its own each — its view, its lookup, the cover walked for it — in runs cut across
  the ECS's chunks (a chunk of outlines holds a few); the behaviors then run one observer at a
  time, in order, as before. The board reads every cell's cover at once beforehand
  (its cover's `Ready`, the `ground.Readied` contract) rather than cell by cell through the ECS as a ray
  meets it, and one query settles the space's index first. 500 observers scan in 0.26 ms, 0.49
  with outlines — 0.54 and 1.31 on one goroutine. An outline's shadows are cleared only as far as
  its samples reach.
- `internal/parallel` shares a run of items among goroutines. The benchmarks' harness replays the
  world's clock after the plan, as the engine does: `Benchmark_Vision_*` had measured an empty
  tick since the clock came; `Benchmark_Board_Island` and `Benchmark_Vision_*` measure on every
  CPU and (`serial`) on one goroutine.
- The composer hands Ebitengine a run of quads in one append rather than quad by quad
  (`Benchmark_Composer_Render`: 0.39 → 0.35 ms for 18 thousand pieces, 1.9 → 1.7 for 72
  thousand). Handing the frame over without copying its vertices was measured and left: the
  composer's own share is a tenth of composing the island — 0.3 ms of the whole island from
  above, 0.2 in perspective through 1080p, 0.03 isometric — and Ebitengine copies and converts
  every vertex it is handed per call whatever is passed, so a frame's vertices handed whole to
  every call would cost more, not less.

**The sky of the day, with the clouds on it**
- Through a perspective the backdrop is a mesh of the sky from the horizon up: paler at the
  horizon, deeper overhead (`air.Overhead`), greyed by the cover, the sun in it, and on a layer
  `air.Base` high (`air.CloudBase`, 3 km) the clouds themselves — the same clouds, by the same
  noise at the mesh's corners, that lay their shadows on the ground (`air.Weather.CloudQuad`,
  the `Clouds` material of weather.kage), hazed away towards the horizon; nothing from above the
  layer. `camera.Rayer` is a camera that says which way a screen point looks; the topography's
  perspective is one. `render.Frame.Quad` fills a quad in a colour per corner.

**One Eye for the cone of sight and the camera riding in the unit**
- `world.Eye{Height, Angle}` is where an entity looks from and how wide: `Height` over its
  bottom (zero: its top), `Angle` the whole field across. Vision's cone takes its width and its
  eye from it (`Sight.HalfAngle` and `Sight.Eye` are gone; a Sight without an Eye is not
  scanned; `Eye.Height` is refused in a flat world), and the first-person camera rides where the
  Eye stands and shows the Eye's angle across the screen, the height following the screen's
  shape, so the cone drawn is what the rider sees. `MaxSightRadius` is 600; the vision renderer
  drapes the shadows in the scan's ground step (`Renderer.WithGroundStep`, set by the plugin's).
- The island's units see 3 km, 72° across from their top, the ground sampled every 50 m.

**Routes drawn as lines, goals as outlines**
- The navigation renderer draws every selected unit's goals as the entity's outline where it
  will stand — on the ground at the spot, orange-yellow, the Marks tier, always — and its routes,
  on Shift+P (`navigation.Routes`, `Plugin.ShowRoutes`), as a thin orange line over the ground in
  pieces of the ground's step, straight through any camera; the arrow sprites, which wobbled in
  perspective, are gone with `PathSprites`, `RegisterDefaultPathSprites`, `SetPathSprites`,
  `Direction` and `WithTops`. `RouteStyle` (`Plugin.WithRouteStyle`) is the colours and width;
  `WithRenderer` takes no atlas to use.
- The vision cones start hidden; Shift+C shows them.
- The island's water runs half as fast: `Flow` 30 on the brooks and streams, 22 on the rivers.

**Cells kept reactively**
- Under `CellSpacing` a unit routes over the ground alone, blind to where the others stand, as
  under `BodySpacing`: a step into a held cell is the collision — it waits, asks the one standing
  there off the cell, and after a second of no headway notes the cell for its routes to go round;
  one standing gives way to a free cell square off the way, else beside, and comes back; two
  meeting head on, the greater id goes round; a goal someone stands on is settled beside after
  half a second, a passer-by waited for; a corner of a slantwise step held is gone round square.
  `cell.SingleOccupancy.Holder` and `MultipleOccupancy.Holder` tell who holds a cell.
  `MoveOrder.Held` is new (saves change shape). A unit lingering on a goal lets its step's cells
  go, so a yielder no longer holds the cell it left.

**Turning units with the mouse**
- A right drag turns the selected units to look at the cursor as it moves (a `LookAt` at every
  move past `clickSlop`, 4 px) and moves nothing when the button comes up. A right click — the
  button up where it went down — moves as before, but on the release, not the press; Shift alike.
  The Shift+S right click is gone: the drag looks there. The `LookAt` command stays.

**Roads followed round their bends**
- A slantwise step between two cells not linked by a way cuts the corner beside the way and is
  priced by the ground under the way at the destination (`board.Board.Bare`), not by the way: a
  road is followed round its bend instead of cut across the grass (a step between two road cells
  across the bend cost the road's √2 before, less than the two steps round), and no corner is cut
  onto a bridge over water a walker may not enter. A road laid slantwise is taken along its
  links (`board.Board.Along`) at its own price.
- `board.CellKind.Graded`: ground built up and cut into the slope — the islands' roads and
  bridges — is spared the slope, in the planner and on the move; `Way.Over` and `Crossing.Over`
  carry it. On the island no route between two road cells 4 to 20 apart leaves the road now;
  with the corner rule alone 1108 of 2841 still did, over steep road.

**Cameras in relief kept over the map**
- From above and isometrically the topography's camera keeps the whole screen over the world at
  sea level, as the top-down camera does: a pan (WASD, the cursor at an edge, a middle drag)
  stops where a corner of the screen reaches the world's edge, and zooming out stops where the
  screen just fits over the world — the widest view is nearer than before (on the 96x64 island
  zoom 0.66 for 0.25), the void beyond a diamond map is never shown, and neither are its corners.
  A save with a lower zoom comes back at the floor.
- Zoom keeps the ground under the cursor where it is drawn, at its own height: a hill under the
  cursor no longer slides away as the wheel turns.
- In perspective the ground point in the middle of the screen stays over the world, and the eye
  flies no higher than shows the world's diagonal across the middle of the screen at the flattest
  pitch; zooming at the ceiling turns the head so the ground under the cursor stays put, the eye
  flying on towards it where the pitch floor holds the head. `LookFrom` and `LookAt` still place
  the eye anywhere.

**The cones of sight on and off**
- `vision.Plugin` is a `plugin.CommandHandler`: `vision.Cones{}` hides every view drawn — the
  cones and the ground out of sight — or shows them again, Shift+C by default; `Plugin.Hide(bool)`
  and `Plugin.Hidden()` from code, `Renderer.Hide`/`Hidden` on the renderer. A look, not saved;
  the scan goes on. Hand the plugin to `players.NewPlugin` for the key; the demos with sight do.

**The world in sub-packages, `Heights` for `Quasi3D`**
- `plugins/world/steering`: `steering.Steering`, `steering.Driven` and `steering.System`
  (`steering.NewSystem()`) were `world.Steering`, `world.Driven`, `world.SteeringSystem`
  (`NewSteeringSystem`). Every profile in a kind, `board.Units.Define`, `vision.Sighting.Steering`
  and the navigation say `steering.Steering` now.
- `plugins/world/view`: `view.View`, `view.EntitySet` and `view.System` (`view.NewSystem`) were
  `world.View`, `world.EntitySet`, `world.ViewSystem`; `view.New(bounds)` is what `Plugin.NewView`
  makes, `View.Refresh(space, area)` what the system does to each. `world.Plugin.View/NewView/
  ViewFor/DropView` and `players.Player.View` hand out `*view.View`.
- `plugins/world/entity` holds `Base`, `Position`, `Velocity`, `Z` and `Layers`; the world
  re-exports them as type aliases, so `world.Base` and the rest stay, the same types, and saves
  are unchanged by it.
- `world.Config.Heights` was `Quasi3D`; `world.Plugin.HasHeights()` was `Quasi3D()`. The refusals
  say "set world.Config.Heights".

**Layering: the world knows its entities, the ground is the board's, the sky the atmosphere's**
- `render` is generic drawing again. `Frame.Uniform(name, values...)` hands the shader any
  uniform a material declares in its own Kage; the composer's own are `Toward`, `Clock`, `Pixel`
  and `Fog`, the colour a plain sprite far off turns to (`Frame.Fog`, the former `Hazed`). Gone
  from render: `Daylight`, `Weather`, `Frame.Daylight/Weather/Wind/Drift/Clouds/Haze/Hazed/
  Overcast/OvercastOn/OvercastQuad`, `Sway`, `CloudAt`, `CloudCover`, `Shadowed`, `Overcast`,
  `CloudShadow`, `overcast.kage`, and the sun's and the weather's uniforms and functions in
  `compose.kage`. `NewTelemetryRenderer(tps, entityCount)` prints no collisions: the collision
  plugin's `behavior.ContactStats.Reporter(tps)` does, through `With`.
- `plugins/world` holds entities only. Gone: `Sun`, `Lamp`, `DefaultSun`, `Weather`,
  `SetSun/Sun/Sunlit/SetWeather/Weather`, `Scale.Visibility`, `ClearAir`, the contracts `Ground`,
  `Cover`, `Field`, `FieldBox` and `SetGround/Ground/SetCover/Cover/SetField/Field`. The world's
  renderer hands its `Look` every entity in white light with its `Appearance.Sway`; the Look —
  a view plugin's, or the atmosphere's — lights it, leans it and lays its shadow. The flat look
  draws as it is.
- `plugins/board` is the ground: `ground.Heights` (a point's height and the sampling step; the
  Map's, `Map.Heights()`, a topography's relief, nil on a flat map; `Plugin.Heights`),
  `ground.Cover` (the Board; `Plugin.Cover`), and `Plugin.WithCollision(c)` hands collision the
  Solid cells as its `collision.Field`. `vision.Plugin.WithBoard(brd)` (or `WithHeights`,
  `WithCover`) has sight follow them; navigation reads the board's heights. A flat board's tiles
  are drawn as they are; `look.NewRenderer(brd, atlas, m, world.SpaceCfg{})` takes no sun.
- `plugins/atmosphere` is the sky. `sky.Sun`, `sky.Lamp`, `sky.DefaultSun` (from world), with
  `Sun.Frame` (the uniforms of `sky/sun.kage`: `Sun`, `SunStrength`, `SunColor`, `SkyColor`,
  `Ambience`, `sunWay()`) and `Sun.Shadow` (an entity's shadow, from the world's renderer);
  `sky.New(cal, cfg, latitude)` holds its light, `Sky.Sun()`. New leaf `plugins/atmosphere/air`:
  `air.Weather` (from world), `Visibility(scale, w)`, `ClearAir`, `Weather.Sway`, `Cloud`, `Shade`,
  `Shadowed`, `Overcast/OvercastOn/OvercastQuad(f, ...)`, `Haze(cam, x, y, z)`, `air.Overcast(sky,
  clouds)` and `Weather.Frame(f, sun)` (`air/weather.kage`: `Wind`, `Drift`, `Cover`, the
  `CloudShadow` material, `overcastSky()`). The climate keeps the air (`Climate.Air()`);
  `atmosphere.Plugin.Sun()` and `Air()` give both; `Backdrop` moved to the root
  (`NewBackdrop(space, sun, air)`); `precipitation.New(sun, air)`, `weathering.New(brd, air, ...)`;
  `climate.Weathering.Weather` is an `air.Weather`. `Plugin.WithBoard(brd)` lights a flat board
  and the world's sprites by the hour and leans what sways, wrapping the board's Map and the
  world's Look.
- `plugins/topography` stands under an `Atmosphere` (`Sun() sky.Sun; Air() air.Weather`):
  `Plugin.WithAtmosphere(a)`, `sky.DefaultSun` in still clear air without one, so a relief
  without an atmosphere is shaded as before. The dresser lights, shades, lays cloud shadows and
  hazes by it; the topography's look lights the entities on level ground, leans them with the wind
  and lays their shadows on the relief. `Plugin.Heights()` is the relief; `water.kage` reads
  `Clock` and `SunStrength`.
- `control.Context.Ground` is gone: `World` is a `camera.Picker`'s pick, else `FromScreen`.
- Demos: `board.NewPlugin(...).WithCollision(c)`, `vision.NewPlugin(w).WithBoard(brd)`,
  `topography.WithAtmosphere(atmo)` in `board-topography`, `atmosphere.WithBoard(brd)` in `board`.

**Time**
- `plugins/world/clock`: the tactical clock. Game time is the sum of the simulation's steps, kept
  as `clock.State{Time, Tempo, Paused}` on the clock's own entity and saved with the game. Space
  is the tactical pause — the simulation stands while the player selects, orders, plans routes and
  shapes terrain — ] and [ set the tempo (½, 1, 2, 4 by default, `Config.Tempos`), as sub-steps of
  one length so every tempo runs the same simulation (`Config.BiggerStep` runs one longer step
  instead). The engine pause (`Runtime.Pause`) stays the menus'. When a frame hits its cap of
  ticks for a while the tempo comes down a notch and the report says "held back".
- `RunPlan` is the interface part of a plugin's tick, run once a tick at every tempo and in the
  pause; what simulates is handed to `clock.Simulate` inside it and replayed by the engine after
  the game's `Update` as many times as the tempo says. Every built-in plugin is split so:
  movement, collision, navigation's driving, vision, the board's cells and standing, the
  atmosphere's weather and the effects simulate; views, commands, selection, shaping and the
  cameras run at once. `clock.Simulate(c, ctx, step, block)` runs the block at once with a nil
  clock, for a module run without a world. Behaviours run where their host does: every host runs
  in the simulation.
- `world.Plugin.Clock()`, `Queues`/`DefaultBindings` (the players carry the world's commands
  always), `Clock.Reporter` ("00:00 (paused)", "(x2)", "(x2, held back)") and `Clock.HUD`, a
  screen layer with the game time and the tempo. `render.Frame.Time` is the world's clock's
  (`render.Clocked`), so water, sway and rain stand in the pause and hurry with the tempo.
- `plugins/effects` moved to `plugins/world/effects`, made and installed by the world
  (`world.Plugin.Effects()`); effects last in game time. `effects.Schedule` (`Effects.Schedule()`):
  entries in code — `At(moment)`, `Every(period, offset)` — fired by clock time in the step their
  moment falls in, so a loaded game does not refire what came before the save. `clock.Phase` is
  the family of the clock's tags: an effect the schedule casts grants one to the clock's entity
  (`Clock.Entity()`) and a behaviour asks `Clock.In(phase)` to run only while it holds. `Idling`
  lost its `Base`.

**Boards and topography**
- `board.Map` is what a board is drawn and priced by beyond its cells: `Look`, `Dressing`, `Top`
  (a cell's corners and level as drawn), `Climb`, `Least` and `Slope` (what a step and the speed
  cost beyond the kind's). `board.Plugin.WithMap` sets one, `Map()`, `Top`, `Climb`, `Least` and
  `Slope` delegate; `SetLook` and `SetDressing` are gone. The board's own map is the simple map: a
  flat world from above, the ways and crossings as plain bands in their kinds' colours, a step at
  its kind's cost times the distance. `CellKind.Color` is how a kind looks without an atlas of the
  game's, `CellKindDict.Draw(name, drawer)` a drawn look; `WithRenderer(nil)` draws from the
  board's own atlas of them (`DefaultAtlas`). `look.FlatLook()` is the flat look for another
  map to fall back on.
- The board is flat: its heights, shaping, climbing and the units' altitudes are `plugins/topography`'s.
  `Plot` is the cell alone; `Relief`, `SetRelief`, `SetHeights`, `GroundAt`, `Altitude`,
  `Corners`, `Climb`, `Climbing`, `Lift`, `Flatten`, `MeanOfCells`, `Layout.Heights`, `Shaping`,
  `Raise`/`Lower`/`Level`, `WithShaping` and `WithClimbing` left it; `Board.Touch(c)` counts a
  change made beyond the board. The board is no longer a `plugin.CommandHandler`.
- `plugins/topography` is `plugins/landscape`, `plugins/isometry` and the heights in one: a map
  in relief. `topography.NewPlugin(world, board, Config{Cell, TileW, TileH, HeightUnit, Headroom,
  Isometric, Shaping, Climbing})` is the board's Map, the world's Ground and the maker of its
  cameras; `Style`, `StyleOf`, `WithShadows`, `WithSelection`, `Seed(heights)`, `Relief()`. The
  ground's heights are a `topography.Relief`: on a square grid a lattice of corners the cells
  share — no vertical walls by construction — on any other a level per cell; `Corners`,
  `SetCorners`, `Altitude`, `GroundAt`, `SetHeights`, `Lift`, `Flatten`, `Climb`; they live on the
  topography's own entity (`topography.Heights`), saved with the game. `topography.Climbing`,
  `DefaultClimbing`, `Shaping`, `Raise`, `Lower`, `Level`, `MeanOfCells` as they were in board.
- Two views, switched at play: `topography.View` (Tab) has a camera look isometrically or from
  above, keeping the ground point in the middle of the screen and a cell as wide as it was; the
  view is saved with the camera and a game begins from above unless `Config.Isometric`. From
  above the tiles lie flat and the entities as the world draws them (`world.Plugin.FlatLook`);
  isometrically blocks and billboards. `Turn` (Q, E) and `Tilt` (R and F now, PageUp/PageDown
  were) work isometrically; `Follow` (V) and `Drive` (the arrows) in both views.
- Navigation prices slopes through the board's map (`board.Plugin.Climb`, `Least`) and lays its
  route sprites on the tiles as the map draws them (`PathRenderer.WithTops`).
- The isometric view tilts no flatter than `topography.Config.MinPitch` (30° by default, the 2:1
  view's; 10° was): flatter, the near relief hides what lies behind it. In a view with depth the
  board's renderer draws only the cells on the screen, not every cell under the rectangle round
  it.
- Bindings may hold in some camera modes only: `control.Binding.In(camera.Free)` or
  `.In(camera.FirstPerson)`; `camera.ModeOf` is FirstPerson for a `camera.Rider` riding in an
  entity. The players plugin fires only the bindings holding in the camera's mode, accepts two
  bindings on one trigger in modes apart (`Binding.Overlaps`), and the shortcuts (K) list only
  what holds now, titled "first person" while riding. The camera's WASD, middle drag and edge
  scroll hold while it is free. `control.CursorMove` fires on a mouse move; while a local
  player's camera rides, the players plugin captures the window's cursor and the move reaches
  that player wherever the cursor is.
- `world.Config.Scale` (`world.Scale{Metres}`): how many metres a world unit spans. With one the
  world is a stretch of the Earth — `Scale.Drop`, the ground sinking (1 − 0.13)·d²/(2·6371 km)
  under an eye's level, the air's refraction taken in; `Scale.Horizon`; `Scale.Visibility`, how
  far one sees through the weather's air (40 km clear, far less in rain and snow), set into
  `Weather.Visibility` by `SetWeather` — and a game gives heights and sizes in metres through
  `Scale.Units`. The perspective sinks the ground far off (past the horizon out of sight), sight
  sinks the ground, the cover and the entities under the observer's level (nothing past its
  horizon is seen), and the air hazes the tiles and units far off to the sky's colour
  (`render.Frame.Haze`/`Hazed`, `camera.Eyed`). Riding in a unit the eye is on its top
  (`world.Z.Top`), never under the top of its cell as drawn, the near plane a thousandth of a
  cell. The island demo is 100 m a cell: peaks to 2 km (`island.Metres`), units 2 m tall with
  eyes at 1.7 m, the hawk 300 m up, snow from 480 m; `island.Kinds` takes the forest's height.
- Riding low in perspective, the tile the eye stands in — and those round it, and those behind it
  — had corners behind the eye, which a projection throws millions of pixels off: the tile covered
  the sky, as if the head were under the ground, and one whose middle lay behind the eye took the
  far detail, blurred. Such a tile is drawn in pieces now, those in front alone (16 a side near the
  eye), a tile wholly behind not at all, the blends and ways laid over tiles left out where not
  wholly in front, and a tile's detail taken at its nearest corner in front.
- `world.Look.Sprite` and `Drawn` take the entity's `world.Z` rather than its altitude: billboards
  stand as tall as the entity's Height. The island demo's units are giants, 3 world units (9.4 m)
  across and 20 m tall, eyes at 18 m, their sprites painted at 22 px.
- `topography.Relief.GroundAt` reads a square cell's ground on the two flat triangles its top is
  drawn as, split as `render.Frame.Fold` splits it, not between its corners: what stands on the
  ground stands on the ground drawn (a unit's eye 2 m up fell under the drawn slope on 759 of the
  island's 6144 cells, by up to 267 m at a kilometre a cell).
- Through a perspective each tile gets the detail of where it is drawn — water, smooth grounds and
  ways near the eye, the ground sheet on the horizon — rather than the whole frame the detail the
  middle of the screen has: looking far off, the river and the roads near the eye were drawn as
  bare cells. `camera.Scaler` / `camera.ScaleAt` (a world unit's size at a point, 0 behind the
  eye) size it, and the grid per cell, the units' soft shadows, the sight's shadows and the
  billboards too.
- `render.Frame.Soft`: a piece taller than 4.5 of its fades read as a blended sprite and was
  drawn white (the sight's shadows through a perspective); the blended sprites' mark is now far
  over what any fade can read (`softCap`). The sight's shadow pieces not in front of the eye are
  left out, not thrown across the screen.
- Rain slants with the wind where the middle of the screen looks, and never flatter than it falls:
  through a perspective the world's origin could lie behind the eye and the streaks ran across the
  screen as bands.
- In relief the cameras' `Bounds` and `Visible` hold the ground the screen may show at any height
  from the relief's lowest ground to `Headroom` over its highest (`topography.Relief.Extent`), not
  only at sea level: the isometric view no longer loses a strip of high ground at the bottom of
  the screen, and the perspective and first person no longer lose the ground about the eye (the
  sky showed under the hills) or everything when looking up. The sun is drawn where its direction
  vanishes (`camera.Vanisher`), not from two far points: it no longer vanishes as the eye turns a
  little or shows where it is not.
- A third view, in perspective, where the game reaches it (`topography.Config.Perspective`; Tab
  goes round from above, isometric, in perspective): an eye flying over the world, never lower
  than two cells over its highest ground, seeing `Config.FieldOfView` degrees top to bottom (45).
  WASD move it along the ground, Q and E go round the ground point in the middle of the screen,
  R raises the head and F bows it (the eye where it is; in the isometric view too, the other way
  round from before), the wheel comes in down to the ceiling and narrows the field of view from
  there, and widens it back and lifts the eye the other way. `LookFrom` and `LookAt` put the eye
  and its look where the game wants them. Follow (V) in perspective looks down more steeply where
  the ground would hide the unit and eases back as the way clears. `LookOut` (V, given the
  perspective) rides in the selected unit, first person: the eye a cell over the unit's top,
  going with it and pinned to the way it faces; W walks it on, S stops it, A and D turn it, the
  mouse looks round (`topography.Look`, the cursor captured): across turns the view at once and
  the unit to face it (`world.Driven.Face`), up and down raise and lower the head; the wheel
  narrows the view, Q, E, R and F do nothing, V or Tab leave it, back to the view the camera was
  in. Without the perspective V is Follow as before, the arrows driving. Through a
  perspective the sky's backdrop (`sky.Backdrop`) draws the sun's disc and glow where the way
  towards it vanishes, over the horizon, dimmed by the clouds; the hills draw over it. The view
  from above and the isometric view are as they were; the three share the ground point in the
  middle, the heading, the pitch and the scale there as Tab goes round, and the view is saved
  (the eye inside a unit is not: a load comes out). First-version limits: the composer sorts by
  cell as before, textures interpolate affinely across a tile, the sun glints towards one
  direction for the whole screen.
- The flat `island-demo` is gone; `island-25-demo` and `island-isometric-demo` are the island in
  relief through the topography, from above and isometric (Tab switches either).
- A click lands where it is drawn on any relief. `camera.Picker` (`Pick(sx, sy)`) is a camera
  that finds the ground under a screen point itself; the topography's walks the line of sight —
  from the eye in perspective, the Earth's curve and all, from over the highest top isometrically
  — half a cell at a time over the top as drawn (a kind's `Height` standing on its cell), then
  halves down to a thousandth of a unit. `control.Context.World` asks a Picker first; the rounds
  of unprojecting at the height of the last answer are left for other cameras, since they settle
  only on gentle slopes: on the island's 100 m cells and 2 km peaks a click fell on the wrong
  cell, off the board or on the unit's own cell. The perspective's middle ground point, which
  Turn goes round, is picked the same way, and the cameras read the drawn top, not the bare
  ground.

**Demos**
- `examples/island` is the island the board demos share, a public package: `Layout(grid)` — the
  board's layout, the heights for a topography and the stops — `Kinds(relief)` in their `Colors`,
  `Style(topography)`; its tests moved with it. `island-demo`, `island-25-demo` and
  `island-isometric-demo` are gone; in their place `board` (the island on the simple map, from
  the board's own atlas, a flat day over it), `board-topography` (the island in relief, isometric
  or from above on Tab, the weather on the ground) and `board-atlas` (a small flat board drawn
  from the game's own atlas of drawn sprites). The navigation-vision demos take the topography
  for their hills. Every demo with players has the shortcuts scene on K. Old demo binaries at the
  repo root were removed.

**Keys and the shortcuts scene**
- One key table for every game with players: W, A, S and D scroll the camera (on the screen, so
  along a turned isometric view too); Q and E turn it and R and F tilt it (PageUp and PageDown
  were); Tab switches the view from above and isometric; C has the camera follow the selected
  unit (F was); V fastens it behind the unit and the arrows drive it; Space is the tactical pause,
  ] and [ the tempo, P freezes the light, Shift+] and Shift+[ move the frozen light; Shift+W
  changes the weather (W was); a right click with Shift and S held looks there (S alone was);
  = and - raise and lower the ground, an L-drag levels it.
- `players.SceneKeys`: a scene's own keys — quit, save, the grid, full screen — with labels and
  what they do, run from the scene's HandleEvents (`Handle`). `players.Plugin.Shortcuts(keys)` is
  a ready scene listing every key of the game by plugin and the scene's under "Game"
  (`players.Written` writes a trigger); a game adds it to its stack, opens it on K
  (`Shortcuts.Open`, the engine paused meanwhile) and Esc or K closes it. The demos with players
  use it: K the list, Shift+Esc quits (Esc did), F5 saves, B the grid. The engine's full-screen
  key is F11 (Shift+F was: it shared F with the tilt held).

**Atmosphere**
- `plugins/sky` and `plugins/climate` are `plugins/atmosphere`: one plugin over the world on the
  world's clock, `atmosphere.NewPlugin(world, Config{Calendar, Sky, Climate})`, with
  `Calendar()`, `Sky()`, `Climate()`, `Renderer()` (the backdrop), `Precipitation()`, `Clouds()`,
  `Reporter()`, `HUD()`; the players carry its keys. Its RunPlan runs the light at once and the
  weather in the simulation.
- `atmosphere/calendar`: the clock at a fixed scale — a day every `Config.Day` of game time from
  the moment a fresh game begins at — so the date is saved with the clock and never jumps.
  `calendar.Year` (`GameYear`, `EarthYear`), `Season`, `Moment{Date, Time, Year}` with `OfYear`,
  `Season`, `Moon`, `Hour`, `Written`, `MoonName`; `Calendar.Now`/`At`; `Daily(hour)`,
  `Yearly(ofYear)` and `Seasonal(season)` give a schedule entry its period and offset;
  `Reporter`, `HUD`.
- `atmosphere/sky`: the sun and the moon of the calendar's hour (`Config.LightAt`), set into the
  world in `Config.Steps` a day, at the climate's zone's latitude. The light can be frozen: P
  freezes it at the hour it stands or lets it go, Shift+] and Shift+[ move a frozen light half an
  hour on or back; only the light freezes — the calendar, the weather and the schedule go on — it
  changes at once, in the tactical pause too, and is not saved. `Config.Frozen`/`Hour` begin a
  game with a frozen light. `sky.Backdrop` is the sky behind the world. The day's pace and its
  own pause are gone: the clock's tempo and pause are the day's.
- `atmosphere/climate`: the zones and the weather as they were, on the calendar's day and the
  simulation's steps (`climate.New(world, calendar, cfg)`, `Climate.System`); `Weather` lost
  `SeenDate`/`SeenTime`; `climate.Every` hears every step; Shift+W changes the weather (W was).
- `atmosphere/precipitation`: the rain and the snow, `precipitation.New(world)`.
- `atmosphere/weathering`: what the weather does to the board, once the game's own — snow lying,
  ice on the water, what sways swaying — as effects on the cells from the world's schedule, once a
  second of game time (`atmosphere.Plugin.WithWeathering(board, weathering.Config{Snowy, Ice,
  Water, Sway, Swaying, High, Seed})`); the game makes the snowy kinds and the ice, the weathering
  looks them up by name.
- The clouds' shadows are `render`'s: the `CloudShadow` material of `render/overcast.kage`,
  `Frame.Overcast`, `Frame.OvercastOn` (the landscape's were) and `Frame.OvercastQuad`, laid on
  its own over a screen quad (`Frame.Material` for any material on its own; `render.Screen` gives
  a viewport's corners and the world under them). The clouds' noise is worked out on the CPU at a
  piece's corners (`render.CloudAt`, `Frame.Drift`) and shaded between them by the shader
  (`render.CloudCover`), where every pixel worked out four octaves of noise before; a piece the
  clouds miss gets no shadow pass at all (`render.Shadowed`). The water takes the shadow off its
  light the same way, once. A flat map's `atmosphere.Plugin.Clouds()` lays a mesh of pieces over
  the screen. Full-screen on an integrated GPU this is what the frame was paying for.
- A flat world is lit too: `world.Plugin.Sunlit()` is true in a world with heights and, in a flat
  one, once something set the sun (`SetSun`) — the sky of a day going by tints the tiles and the
  sprites by the hour, night dark, dawn warm — and `atmosphere.Plugin.Clouds()` lays the clouds'
  shadows once over the screen. `look.Tile.Light` without a dressing is the sun's light on level
  ground where the world is sunlit.

**Movement costs**
- A kind's Cost 1 is full speed and the cheapest step: on the islands a road and a bridge; the
  ground off them costs 2.5 times what it did (earth 2.5, sand 4, rock 3.25, forest 7.5), flyers
  and boats still 1. `board.Climbing` gains `Ease` and `Steep`: a descent is quickest at a fall of
  `Ease` (1 in 10 by default, 0.7 as long) and slows past it by `Steep` a unit, so the steeper
  either way the dearer; the slope multiplies the kind's cost, in the planner and in the Moving
  behavior alike.

**Networks**
- Roads and bridges. `board.Crossing` is what crosses a cell over its way — a bridge over a river:
  a way of its own on the cell entity, admitting whoever it admits over too at its cost, the water
  running on under it (`Crossing.Over`, `Board.Crossing`/`SetCrossing`, `Layout.Crossings`);
  `Board.Kind` lays ground, way and crossing in turn. `network.Route` finds the cheapest way over
  a grid at a game's cost, `Network.Path` lays it, and `Network.Across(river, kind)` lays a road
  over a river as ways and crossings. The landscape draws a crossing over its way. The islands'
  roads run from stop to stop round the lowland, round the rock where they can, a bridge over
  every course they cross. Saves written before the crossings do not load.
- `plugins/board/network`: what runs from cell to cell across a board as a graph over its grid —
  nodes of a board kind, a width and a fade (`Network.Set`); `Link` for a road both ways, `Flow`
  down for water, its last cell on to where it leaves; `Links`, `Down`, `Along`, `Crossings` (where
  a road meets a river), laid on a board by `Ways()`. `water.Network.Net(kinds)` hands the courses
  over as one; `water.Network.Links` and `Along` are gone. The islands lay their water from it.

**Movement**
- `world.Steering` holds a motion profile — `MaxSpeed`, `Accel`, `Brake`, `V0`, `TurnRate` — and
  `SteeringSystem` writes the base speed every tick; navigation steers through it: a lookahead
  point, waypoints passed by projection, braking to rest on the goal, a queue of goals
  (Shift + right click), routes previewed to every queued goal.
- A unit under orders that struck someone stops, plans again and holds that route for a while
  (`MoveOrder.Bumped`, `Cooldown`), so units head-on on a road step aside instead of pushing each
  other for ever. `navigation.Plugin.WithCollision(c)`; the ground struck counts too.
- `Occupancy` is kept per domain (`CanEnter`/`Enter` take a `Domain`): `SingleOccupancy` lets one
  entity per domain into a cell, so a flyer and a walker share one; `MultipleOccupancy` stays a
  stack of tokens. Navigation seeds it from `Cell` + `Mover` at Setup, fresh or loaded — the
  demos' spawn effects are gone. island-demo uses `SingleOccupancy`.
- `world.Layers`, the planes an entity is on (one bit each; none, or no component: every plane),
  read by collision and by sight. Two colliders touch only where their layers meet; a solid cell
  stops only the layers its kind keeps out, so a wall admitting Air lets a flyer over, and the
  demos' hawk carries `Physics` on the Air layer. `Collider.Layers` is gone.
- `vision.Sight.Blockers` replaces `Clear`: the layers that cut or dim an observer at all (zero:
  every entity). An entity on none of them is looked over as if absent and still seen, so a hawk
  with `Blockers` of Air looks over walls, forests and walkers, and a walker with Land looks under
  the hawk. `CellKind.Veils` says whom a veil dims (zero: everyone; the demos' forests veil Land).
  Whatever a ray reaches within its budget is now seen, a forest looked into included (aabbworld
  v1.7.0).
- Routes and legs lose their footing when the terrain changes under them; a unit stuck where its
  domain may not keeps its order.
- The camera pans in screen pixels at any zoom.
- `game.Props.Resizable`: the window can be resized and maximized, the screen is the window, and
  the world camera follows it (`Camera.SetViewport`: the middle kept, a world smaller than the window
  scaled up to cover it). Shift+F toggles fullscreen in every game (`Runtime.ToggleFullscreen`).
  The world demos are resizable. `render.CachedRenderer` follows the screen's size, drawing anew
  when it changes; collision-demo and vision-demo get the players plugin, so their camera pans,
  zooms and scrolls at the edges. `Camera.CenterOn(x, y, z)` puts a world point at a
  height in the middle of the screen.
- A right click on the cell a selected unit stands on turns it towards the point clicked, and a
  right click with S held (`navigation.LookAt`) has every selected unit finish its step, stop and
  turn there: `MoveTo.At`, `MoveOrder.Face`, turned by the steering in place. A trigger may ask for
  a key held besides its modifiers (`control.Mods{}.Holding(ebiten.KeyS)`); players track the keys
  their bindings hold. The demos' sight follows the heading, turning in place included.
- F follows the one selected unit with the camera (`selection.Follow`, tag `Followed`,
  `FollowSystem`); F again, or moving the camera by hand, stops it; zooming does not.
- A unit that looks further ahead than half a cell (the hawk) keeps its leg until its centre enters
  the waypoint it passed, instead of re-planning its route every step.
- How units keep out of each other's way is `navigation.Spacing`, set by
  `Plugin.WithSpacing` and read by `Plugin.Spacing()`. `CellSpacing` is the model so far: a cell
  each as the board's Occupancy says, legs, a free cell each for a group, the cell's centre.
  `BodySpacing` keeps boxes apart, several to a cell: a unit routes over the ground alone, not
  knowing where the others stand, and learns of them by striking them — it steps round whoever it
  struck towards its goal and never onto ground its domain may not take, notes the cell of one
  standing for its routes to go round, stands elsewhere round its point when that one stands on
  its spot, and after a few stalls stands where it is. A group sent to a point gets its spots
  round it, a box and a box's gap apart, the point's cell first and then the cheapest round it,
  on no ground the unit may not take and no step (the top under a corner more than half the
  unit's height off the top under its middle), the far rows to the units furthest on. One
  standing, struck by one on the move, gives way: just off the line between them, a second aside,
  then back where it stood, facing as it did. `AutoSpacing`, the
  default, keeps boxes apart when the world's largest box is at most a third of a cell. The board
  demos keep cells; `board-topography`, its units a tenth of a cell, keeps boxes.
- `MoveOrder` has `Spot` and `At`, where in the Target the unit stops and the point it was sent
  to; `Linger`, how long it stands on its Target before a queued goal, and `GivingWay`; and the
  strike and stall fields `BodySpacing` keeps. `Waypoints` are `Goal`s (`Cell`, `Spot`, `At`) and
  `Enqueue` takes one.

**Isometric view**
- `camera.Projection`: `TopDown` (the default, unchanged) and `Isometric` (Transport Tycoon's 2:1
  diamonds, heights lifting a point); `Camera.Project/Unproject/Depth` and `Projection()`,
  `camera.Config.Projection`. An isometric camera keeps a screen window over the projected world
  and refuses a wrapping one. `Camera.Viewport` is the screen in pixels; players read it for edge
  scrolling instead of deriving it from the world bounds.
- `render.Sorted` draws several `render.Submitter`s back to front by depth as one picture; the
  board's and the world's renderers submit their quads (cells at their altitude, entities at their
  `Z.Altitude`) besides drawing them as before.
- Through an isometric camera the board's renderer draws relief: raised ground shows the faces
  towards the viewer down to its lower neighbours, tall kinds (a wall, a forest) stand as blocks.
- Through an isometric camera entities are billboards standing on their projected centre; the
  vision fan is draped over the ground (`vision.Renderer.WithGround`), path sprites lie on the
  cells' diamonds and the selection highlight rounds the diamond under the unit
  (`selection.HighlightStyle.Draw` takes the altitude). Picking follows the relief: a command
  `Context` carries the world's `Ground` and `World`/`WorldBox` land on the ground under the cursor
  (a move order on a hill goes to the hill), and a `Select` carries the `Screen` rectangle it was
  drawn in, so the selection hits entities where they are drawn — a unit on a hill, a hawk in the
  air (`NewSelectionSystem` takes the camera). `render.QuadBatch.AppendCorners`,
  `render.ProjectCorners`, `render.Billboard`.
- `island-isometric-demo`: the island in a Quasi3D world through an isometric camera — hills 20 and
  mountains 40 up with sloping sides, forests 8 tall, units upright, a hawk 40 up; `island-demo`
  gains sight cones and the hawk on the Air plane.
- Path sprites through an isometric camera lie on the tile as it is drawn, corner heights included.
- On a square grid the ground slopes between cells: `Board.Corners` (each corner the mean of the
  cells meeting there), `GroundAt` interpolated, tiles drawn tilted, faces only where a top stands
  above its neighbour's, lit from the upper left: a slope rising towards the light is brighter, one
  falling away darker. `Grid.Coords` inverts `CellIndex`.

**Heights**
- `world.Config{Quasi3D: true}` gives a world heights; the default is flat and no plugin guesses
  the mode from the data. Entities carry `world.Z{Altitude, Height}`; a flat world refuses a Z.
- Board: `CellKind.Altitude` (ground level) and `Height` (what stands on the cell), `Mover.Lift`,
  `Shape{Size, Height}` for `NewUnits`, `Units.Define(name, unit.Mover{Domain, Lift}, …)`. The
  `Board` keeps a raster of altitudes (`Grid.Ordinal`, `GroundAt`) rebuilt when the terrain
  changes and is the world's `Ground`; the board writes every `Z.Altitude` each tick from the
  ground under the entity plus its `Lift`.
- Vision: `Sight.Eye`; in a Quasi3D world the cone has heights (aabbworld v1.7.0: eye, entity
  bands, ground sampled every `Plugin.WithGroundStep`), so a hawk 40 up looks over a wall 10 tall,
  a forest and a hill a walker's cone stops at. `Blockers` are refused in a Quasi3D world, `Eye`
  in a flat one. Collision stays on `Layers` in both.
- In a Quasi3D world a `SightOutline` reaches the full `Sight.Radius` and keeps the ground out of
  sight as `Shadows` (up to `MaxShadowsPerSample` `Band`s per angle, from aabbworld v1.8.0's
  `View.Shadows`); the renderer fills them over the ground as holes in the view (`ConeShader`,
  `DefaultShadow`). A flat world keeps its reach cut at walls.
- The vision demos run in a Quasi3D world with a hill; aabbworld is taken from v1.8.0.
- Slopes slow a climb and speed a descent (`board.Climbing{Up, Down, Free}`, `DefaultClimbing`: a
  climb of 1 in 10 takes twice as long, Air flies over; `board.Plugin.WithClimbing`). A cell's
  slope is read off its own corners whichever way one crosses it: the board's Moving behavior
  along the entity's heading, the planner through `Board.Climb`, the slope of the cell a step
  enters, times the kind's cost (its heuristic counts every step at the steepest descent,
  `Climbing.Least`). A hex cell is level: there the step's rise between the two cells counts.
- The ground has no vertical walls: on a square grid neighbours share the corners where they meet.
  `Board.SetRelief` moves the neighbours' corners with a cell's, and a relief an effect writes into
  one cell's `Plot` is sealed to its neighbours' the same tick, and again when the effect ends.
- A flat world's ground may have heights (`Layout.Heights`): no entity stands at one, but slopes
  cost as in a Quasi3D world and the board shades them, level ground keeping its sprites' colours.
- The islands are land and water: the fields, hills, mountains and the road are gone, and a range
  of peaks up to 250, a plateau and the lowland are the heights alone — island-demo's flat island
  too. No forest grows on them until plants get a plugin; the forest kind, its snow and its
  swaying stay for it.
- Running water: `CellKind.Flow` makes a shiny kind run down the slope of its cell, as fast as the
  Flow by the square root of the slope; `look.Tile.Flow` hands the current at each corner to
  `render.Frame.Stream`, whose shader carries ripples and flecks of foam down with it and turns
  it white where it runs fast: rapids and waterfalls.
- Ways: `board.Way{Kind, Width, Links}`, what runs across a cell over its ground — a stream, a
  river, a road — on every cell entity beside `Plot` and `Ground` (saved, and an effect may alter
  it). Its kind decides who may cross the cell and what it costs (`Way.Over`; `Board.Kind` lays it
  over the ground), the ground keeps the rest. `Board.Way`, `SetWay`, `Layout.Ways`
  (`WayEntry`), `TerrainMap.Ways`; `grid.Link` and `Grid.Toward` name a neighbour by the grid's
  direction, the bits of `Links`. `Tile.Way` cuts it into bands from the cell's middle out to
  halfway to each neighbour it runs on to, the width eased between cells, and a square where it
  turns; `Tile.DrawWay` draws them over the tile, as water running down the band where the kind
  shines.
- Kinds blend: `CellKind.Spread` has two kinds that both spread meet along a line their cells
  draw, not along the cells' edges. The landscape weighs each neighbouring kind at a tile's
  corners, the middles of its sides and its middle by the share of the cells meeting there, and
  `render.Frame.SpriteBlend` shows it where the weight is over a half, fading in over the mean of
  the Spreads: a staircase of cells becomes a slant, a cell alone a rounded diamond. A cloud's
  shadow (`Frame.OvercastAt`) is as faint as the sprite under it. `CellKind.Under` has a kind —
  water — lie under the others: a tile next to it is drawn as it, glint and all (`Tile.Base`), its
  own kind laid over by the share of cells not under, and the water's tile has the land round it
  laid over it, so a coast runs round. The islands' earth, sand and rock blend, over the sea and
  ice under them.
- A way curves: the two ways out of a cell to its widest neighbours are one band round the cell's
  middle, any other joins it curving in, so a winding stream bends smoothly from cell to cell; a
  way out to one neighbour alone ends square across itself.
- Rivers run out into the sea. `Way.Fade` (and `WayEntry.Fade`) has a way show the less the
  further it has faded, down to nothing where it ends, its water running on level ground the way
  it fades; `Frame.Stream` over a blended sprite shows only where it does. `water.Config.Plume`
  runs a course reaching the sea on out into it, a `water.Mouth` on each cell, wider and more
  faded (`Network.Fade`). `Way.Mix` (and `WayEntry.Mix`) is how far a way's look has turned into
  the kind its `landscape.Style.MixWith` names, glazed over it and blended along the band
  (`Frame.Glaze`); `network.Network.Along` is how far down its course a cell lies. `water.Drain` stops
  meandering near the sea, so a course runs straight for it instead of along the shore into
  another. The islands' running water is one fresh colour, brook to river, turning into the sea's
  down its course, all of it at the coast, and lays no plume.
- A top whose corners stand at heights of their own folds along the diagonal whose corners stand
  nearer in height (`Frame.Fold`), so a steep cell with one corner apart — a cliff along a
  stepped coast — bends towards it instead of standing up as a dark fin; what is laid over it folds
  with it.
- The board's grid is laid over all that lies on a tile (`Frame.OutlineOn`, the render's own
  `Outline` material), so coasts and grounds running in no longer hide it — only where a dressing
  covers the top (`Dressing.Covers`, `Tile.Covered`); elsewhere the tile outlines itself at no
  piece of its own, and the dressing lays it before the ways, so the frame stays in order.
- The water lies over a way: a way running out into water runs on to its middle under it, shown
  only where the land is, as the grounds round a coast are laid over the water; its look turns
  there too (`Frame.GlazeBlend`: a blended sprite glazed as far as an opacity).
- `plugins/landscape`: everything a board draws beyond its sprites leaves the board for a landscape
  (`landscape.NewPlugin(board, world)`), set as the board's `look.Dressing`
  (`board.Plugin.SetDressing`; `Tile.Base`, `Tile.Light`, `Tile.FaceLight` ask it, `Tile.Dress`
  lays what lies on a tile): the sun's light on the relief and the terrain's shadows
  (`landscape.Plugin.WithShadows`), grounds blending, coasts, water glinting and running
  (`landscape.Glint`, `Stream`, `Shore`, `Flow`), ways drawn across the cells, the clouds' shadows
  (`landscape.Overcast`) and less far off, with its materials (`water.kage`, `overcast.kage`). How a
  kind looks is its `landscape.Style{Shine, Flow, Spread, Under}`, set by name
  (`landscape.Plugin.Style`); `CellKind.Shine`, `Flow`, `Spread`, `Under` and
  `board.Plugin.WithShadows` are gone. A board alone draws its sprites in even light, and a game
  that never imports the landscape never compiles its shader. `look.NewRenderer`,
  `Board.Changes`, `Board.Shape`.
- Far off, the landscape dresses the tiles from a ground sheet: under 16 pixels a cell on a square
  grid a tile's blends and ways are painted once (`render.Paint`), 16 pixels a cell below a copy of
  the board's atlas, and drawn as one piece of it (`Frame.SpritePart`); a cell is painted anew when
  it or a cell round it changes. `look.Dressing.Sheet` hands the renderer the tiles' sheet. A
  way's water eases out between 24 and 16 pixels a cell, and from far its curves are cut in fewer
  pieces where no sheet is painted. The clouds' shadow is laid once over a tile's top, after all
  on it (`Frame.Last`, `Frame.OverlayOn`, `landscape.OvercastOn`), not once per piece. The islands
  zoomed out draw within a few percent of what they did before blends and ways.
- The composer's shader is put together: `render/compose.kage` (sprites, fades, outlines, blends)
  and every material a plugin registers with `render.RegisterMaterials` from its own Kage, compiled
  once (`render.Compile`, `render.ShaderSource`). `Frame.Overlay` lays an overlay for a material.
  The landscape brings the clouds' shadows and the water (`landscape.Overcast`, `Glint`, `Stream`,
  `Shore`, `Flow`); `Frame.Glint`, `Stream`,
  `Overcast` and `OvercastAt` are gone, and so are the alpha marks 2, 4 and 5: an overlay carries
  its material's number.
- Far off, less is drawn: a tile's detail (the landscape's) eases a tile's water glint and running out between 12
  and 6 pixels a cell and its shore below 16, and the shader leaves out waves finer than a pixel
  or two (`Glint.z`, world units a pixel spans) — the whole island far off composes in about 2 ms.
- Running water is a flow map: noise in the world carried down the current in two crossfaded
  phases, seamless from piece to piece; the faster, the rougher, more flecked and at last white.
- `Board.CellVersion` counts the changes to each cell alone; the board's renderer keeps what it
  read of a cell, a tile's blends and way and its light until they go stale, so composing the whole
  island takes half what it did (`Benchmark_Board_Island`: 3.0 ms from above, 4.5 ms isometric).
- `render.World`, where each corner of a piece lies in the world: `Frame.Stream` and the new
  `Frame.OvercastAt` lay over a quad of any shape.
- `plugins/board/water` drains a relief to the sea: `water.Drain(grid, heights, sea, Config)`
  floods it from the sea up over every neighbour of a square grid's cells, across the corners
  too, each level nudged a little (`Meander`) so courses wander; gathers the rain downstream and
  lays brooks, streams, rivers and fords across them. `Network.Links` and `Network.Width` (by the
  square root of the water, a cell at most) are a course's way; `Network.Carved` cuts their beds,
  falling all the way to the sea, into the heights.
- The islands' running water is ways over their ground, worked out by plugins/board/water: a
  brook is stepped over (1.3), a stream waded (2), a river crossed only at a ford (2.5), each the
  wider the more water it carries and running slantwise where the land does; water leaving over
  the northern cliffs falls into the sea. The lowland rises gently from the sea and swells, and
  the plateau is flat at 118.
- The islands' ground is earth, sand and rock, laid by the heights and the coast: rock where the
  ground is steep or high, sand on beaches and dunes behind them, earth elsewhere; sand (1.6) and
  rock (1.3) cost on top of the climb, and each has its snowy look. Stretches of sea cliff, most
  along the north coast, rise up to 78 straight from the sea, the high ground behind them sinking
  inland.

**Scenes and viewports**
- A Scene's `Layers()` are `render.Layer`s: a `render.Renderer` draws on the screen, a
  `render.WorldRenderer` (`DrawWorld(screen, cam)`) shows the world and is drawn once per
  `render.Viewport` — a camera and a rectangle of the screen — of a Scene that is a `game.Viewer`.
  No renderer keeps a camera: the board's, the world's, navigation's, vision's, selection's and
  players' take the viewport's at draw time; `render.Sorted`, `Submitter.Submit(sink, cam)`,
  `Overlayer.Overlay(screen, cam)`, `QuadBatch.Reset(cam)`. `plugin.Plugin.Renderer()` returns a
  `render.Layer`. The engine sizes each viewport's camera to its area and initialises a layer once
  however many scenes list it; a scene with world layers and no viewports is refused on entry.
- `players.Plugin.Viewports(screen)`: one viewport per camera the local players look through, in
  columns; `Renderers()` is gone, so a Scene lists the path and selection renderers itself and a
  command handler's renderer is never drawn twice. `world.Plugin.ViewFor(cam)` is the View of
  any camera.
- Split screen: `Player.OwnCamera()` gives a local player a camera of its own
  (`world.Plugin.NewCamera`), saved with the game; `players.Viewports` lays such players out
  (`Columns`, `WithLayout`) and each keeps its `Area`. Keys reach every local player, the mouse only
  the one whose part of the screen it is over, in that part's pixels. `control.KeyHeld` fires once a
  tick while its key is down, issued by players at the end of a tick for the next. `selection.Select.Camera` and `Follow{Camera}` carry the
  issuing player's camera; `NewSelectionSystem` and `NewFollowSystem` take none.
- `split-screen-demo`: red drives its block with WSAD, blue with the arrows, each through a camera
  of its own in its half of the screen; a minimap scene shows the whole arena through a camera of
  its own, drawn by the same board and world renderers.
- A steering profile without `V0` sets off from standing; it stood still for ever.
- The box of a selection being dragged is selection's: a `selection.Marquee` command, issued by a
  `ButtonHeld` of the left button (whose `Context.Start` is now where the button went down), shown
  per camera until the `Select` that ends it and drawn by the selection renderer. players draws
  nothing (`Player.DragBox` and `players.Renderer` are gone); its input layer is the
  `eventHandler`, which keeps each local player's keys and buttons apart from `Player`.
- The cameras live in `internal/camera` (`basic_camera.go`, `iso_camera.go`); the root package
  `camera` is the contract and the projections (`Isometric.WithDefaults`), and a game gets its
  cameras from the world (`world.Plugin.Camera`, `NewCamera`). `camera.NewFromSpace` is gone.
- Screen rectangles are `geom.AABB`: `render.Viewport.Area`, `render.Whole`,
  `game.Viewer.Viewports`, `players.Layout`, `players.Columns`, `Player.Area`.

**Composer**
- The world of a scene is one `render.Composer` over the plugins' renderers, which are
  `render.Source`s (`Compose(frame, cam)`): each hands its pieces to a `render.Frame` — `Sprite`,
  `SpriteRect`, `Line`, `Fan`, `Soft` — with a `render.Tier` (`Ground` 100, `Objects` 200,
  `Overlays` 300, `Marks` 400, a game's own between) and a depth. Tiers are drawn in order; through
  an isometric camera everything below `Marks` back to front by depth, so a hill hides the routes
  and the cones behind it and the selection stays on top. Gone: `render.Sorted`, `Submitter`,
  `Sink`, `Overlayer`, `QuadBatch`, `LineBatch`; a `Source` listed straight in a scene is refused,
  naming the composer.
- One Kage shader draws every piece; a plain colour samples its sheet's white texel
  (`AtlasSource.White`, baked by `Atlas.Close`), so a view is one call per sheet. Lines fade their
  sides over a pixel; the shadows of sight fade in at their ends and at an exposed side
  (`vision.Shadow`, `Plugin.WithShadow`, `DefaultShadow`).
- A square board's grid is the tiles outlined by the shader along their own edges
  (`Frame.Tile`, `Frame.TileRect`), not lines: no pieces of its own, a pixel wide at any zoom, on
  the raised tops of walls and hidden with them. CPU drawing with the grid on: island-isometric-demo
  2.5 ms → 1.9 ms, navigation-demo 0.67 ms → 0.13 ms. A hex grid keeps its lines.
- `vision.ConeStyle.Compose(frame, ring)` takes the view's ring of `ConePoint`s, draped over the
  ground with the cone's edges in steps of it, each point with its depth; `ConeShader` is gone.
  `selection.HighlightStyle.Compose(frame, cam, box, alt)` composes on `Marks`.
- The island demos' frames are 25–60% shorter; gathering 5,000 sprites
  costs about 18% more (BENCHMARKS.md). An isometric camera no longer allocates for `Projection`.

**The isometric view is a plugin**
- `plugins/isometry`: `NewPlugin(world, Config{Cell, TileW, TileH, HeightUnit, Headroom})` puts the
  world in the isometric view — its cameras (`world.Plugin.SetCameras`, `world.Cameras`) and how its
  entities lie on the screen (billboards) — and `WithBoard(board)` lays the cells as blocks with
  faces. Without it everything is drawn from above; heights stay the world's and work in both.
  `camera.Config.Projection` is gone and `camera.Isometric` and `render.Billboard` with it: the
  isometric projection, camera and billboard are private to the plugin. `camera.Projection.Sorts`
  tells the composer to sort by depth.
- How things lie on the screen is a swappable `Look`: `world.Look` (`Sprite`, `Drawn` for picking,
  `Footprint` for outlines; `Plugin.SetLook`, `Look`) and `look.Look` (`Cell`, handed a
  `look.Tile` with its box, sprite, `Top` and `Beside`; `Plugin.SetLook`, `Look`). The renderers
  keep their data and ask the Look for geometry only. `selection.HighlightStyle.Compose(frame,
  footprint)`; `NewSelectionSystem` and `NewRenderer` take the world's Look. Selection, navigation,
  the board and the world renderers no longer test for an isometric camera.

**Light**
- `world.Sun` (`Dir`, `Strength`, `Ambient`; `Sun.Light` for a surface's normal), `DefaultSun`,
  `world.Plugin.SetSun`/`Sun`. In a world with heights the board lights every tile per corner from
  the slope of the ground there and at its neighbours (`look.Tile.Light`, `Tile.FaceLight`), so
  slopes run on smoothly and a map drawn from above shows its relief; the isometric blocks take the
  same light, and `DefaultSun` keeps their old look. A flat world is drawn as its sprites are.
- `island-25-demo`: the island of island-isometric-demo, the same Quasi3D world, drawn from above —
  a map in relief under the sun, sight with heights; island-demo stays the flat 2D island.
- The terrain casts shadows: a tile corner the ground or what stands on it hides from the sun gets
  the ambient light alone (`Sun.Shaded`), a face as much sun as its top's edge. Worked out as cells
  come into sight — a walk towards the sun over the frame's tops, stopped above the highest top
  within 16 cells — and kept until the terrain or the sun changes: a 96x64 board anew in 2.2 ms,
  nothing on a frame after. `board.Plugin.WithShadows(false)` turns them off.
- Units cast shadows: in a world with heights the world's renderer lays a soft patch under each
  entity with a `Z`, away from the sun, stretched by its Height and pushed off by how far above the
  ground it stands, over the ground and under what stands. The renderer's Drawing accessor is bound
  once, so a frame allocates no method value per chunk.
- `plugins/sky`: a day going by. The time of day is a `sky.Day` on the sky's own entity, saved
  with the game; every tick it moves on at its pace, and at every step (`Config.Steps`, 96 a day by
  default) the world's sun becomes `sky.SunAt` the hour — rising in the east, over the south at
  noon, setting in the west, below the horizon at night, strength and ambient light rising and
  falling with it. `Pause` (P) stops the day where it is and lets it go on; `Forward` and `Back`
  (] and [) double and halve its pace while it goes by and move it half an hour on or back while
  it stands. island-25-demo and
  island-isometric-demo have days; a unit's shadow is capped at 6 units a unit of height, the sun
  on the horizon would cast it for ever.
- `CellKind.Shine`: a shiny kind glints where its surface faces halfway between the sun and the
  eye (`camera.Projection.Toward`). The glint is worked out per pixel in the composer's shader
  over small waves running across the surface as time goes by, so a sea twinkles under a high sun
  and hardly at all under a low one; within 3 cells of a shore — the nearest cell that does not
  shine — the waves turn to face it and roll in, arriving at different times along the coast, and
  break into foam the last cell before it: the surf shows on every shore whatever the sun, dimmed
  with the light at night. A look hands `Tile.Shine` and `Tile.Shore` to
  `render.Frame.Glint` after the tile, which lays a quad of light over it; the board hands the
  frame its sun (`Frame.Sun`). The islands with heights give their water 0.9. A save of an older
  Ground does not load.
- The isometric camera turns by any angle, the heading saved with it: `isometry.Turn` (Q and E
  held, 2° a tick). `isometry.Follow` (V, with `Plugin.WithSelection`) fastens the camera behind
  the selected unit: centred on it and turning, eased, until the way it walks runs up the screen,
  whatever else is selected, ordered, panned or turned, until V again — a game walked behind a
  character's back. `isometry.Tilt` (PageUp/PageDown) has it look down from 10° to 90°, the 2:1
  view at 30°; a fastened camera holds its unit lower on the screen the lower it looks.
  `isometry.Drive` (the arrows) steers the fastened unit through a new `world.Driven`, which
  navigation carries out: turning, walking on the way it faces, stopping dead before a cell its
  domain may not stand on or the occupancy keeps it from — no walking into the sea — ending any
  order it had, its Cell and occupancy kept with it. The commands carry the camera of whoever gave
  them, so the plugin — now a
  CommandHandler with a RunPlan — turns a player's camera without knowing players. selection's
  test of picking through a Look no longer imports isometry. The blocks show
  whichever faces look towards the eye; the depth is how far down the screen the middle of a cell
  lies, the same order as before unturned.
- `plugins/climate`: the climate of a world. Its `Zone` — `Latitude` and other `Factor`s
  (`SeaCurrent`, `DrySummer`; a game adds its own) — is its climate in numbers (`Zone.Profile`: the
  mean temperature, the year's and the day's swing, how wet each season is); `Equatorial`,
  `Tropical`, `Mediterranean`, `Temperate`, `Cold`, `Polar` are the world's zones.
  `climate.NewPlugin(world, sky, Config{Zone, …})` sets the sky's latitude (`sky.Plugin.SetLatitude`:
  the sun's path worked out for it, the days long in summer, polar day and night past the
  circle). Its weather (`climate.Weather`, saved, dice and all) goes from one kind of weather
  (`climate/weather`: `weather.State`, `weather.Default`: clear, cloudy, rain, storm) to the next
  by weights, how likely each comes in the season (`State.Often`, storms in summer) and, for a wet
  one, how wet the zone has the season; a fresh Stage begins in `Config.Start` or in a
  state thrown as the season has them, already at its clouds and fall; the wind, the clouds, what
  falls and the temperature (`world.Weather.Temperature`: the year, the hour, `State.Warmth`)
  blend into each state's, the wind's way wanders, the clouds drift on it, and what falls comes
  down as snow below 1°C. It goes by in the sky's time (the day's `Pace`, held while the day
  stands), and so do its behaviours (`Tick.Dt`). `Change` (W) and `Set{Name}` script it; `climate.Every` hosts a game's
  behaviours, told the weather and the season every tick; `Plugin.Renderer` draws the rain and
  snow falling (`render.Air`, tier 350); `Plugin.Reporter` adds a telemetry line. It sets
  `world.Weather` (`SetWeather`), which the renderers draw: the clouds' shadows drifting over the
  ground (`Frame.Overcast`), the sun's glint put out under a cloud, the waves turning with the
  wind and as steep as it blows, the sky and what water reflects of it greying under clouds
  (`render.Overcast`), and whatever sways leaning with the wind (`CellKind.Sway`,
  `world.Appearance.Sway`, `render.Sway`; `world.Look.Sprite` takes the sway).
- Snow, ice and trees swaying are effects (`plugins/effects`) a game casts as the weather says,
  as effect-demo's frost: both islands with heights define snowy kinds and ice and cast snow,
  ice and sway on the board's cells from a `climate.Every` behaviour (`climate.go`) — snow
  settling in drifts while it snows in the frost and melting away patch by patch once warm, ice
  growing from the shores in a hard frost, the forest swaying in a strong wind.
- `plugins/sky` keeps a year: `Day.Date`, `Day.Calendar` — `GameYear` (8 days, the moon round
  in 4, the default) or `EarthYear` (365 days in twelve months, the moon round in 29.5,
  `Day.Written` "20 March") — `Day.Season`, `Day.Moon`, and `Day.Length`; a fresh Stage begins
  in the middle of `Config.Season` (spring by default); the sun goes the way it goes at the
  latitude (30° without a climate): 23.44° higher at noon in summer and lower in winter, the days
  longer and shorter. `Config.Noon` and `Tilt` are gone. `Config.SunAt(ofYear, t)`.
  At night the moon lights the world (`Config.LightAt`): going the sun's way as far behind it as
  it is round, as bright as it is full and high, in a paler light — the terrain shaded and shadowed
  by it, the sea glinting. Units' shadows are as dark as the light is strong. The clock reports
  the season, the date and the moon.
- The weather goes by in the sky's time, worked out from how far the day has moved since it last
  looked (`Weather.SeenDate`, `SeenTime`, `Day.Length`): a day hurried on hurries it, a day moved
  on while it stands moves it with it.
- `world.Lamp` (`Sun.Lamp`): the sun worked out once for many surfaces; the board lights with it,
  which, with a corner's light taken as it is when a piece is not split, brings back most of what
  coloured light cost.
- Light has colour. `world.Sun` has `Color` (the sun's light) and `Sky` (the sky's colour and the
  light every surface gets from it, `Ambient` of it); zero is white, so `DefaultSun` looks as
  before. `render.Shade` is a `render.Light` (RGB) per corner (`render.Even`, `render.Lit`),
  `Sun.Light`/`Shaded` return one, and entities are drawn in the sun's light
  (`world.Look.Sprite` takes it). `plugins/sky` colours the day from a table by the sun's height:
  a blue sky by day, orange sunrises and sunsets, deep blue nights. `Frame.Sun` is
  `Frame.Daylight` (`Sun.Daylight`).
- Water reflects the sky, the more the flatter the eye looks at it; its glint is the sun's colour,
  its foam lit by the sky and the sun. `Frame.Glint` takes the kind's shine and the sun reaching
  each corner (`Tile.Shine`).
- `sky.Plugin.Renderer` is the backdrop: the screen in the sky's colour behind the world
  (`render.Backdrop`, tier 0), drawn only when the ground does not cover all of it. Both islands
  with heights use it.
- `sky.Config.NoonWay`: the way the sun stands at noon (`sky.Way`: `NorthWest`, the default, and the
  seven other ways), its whole path turned with it; north-west is beyond the sea as the isometric
  view looks, so the sea glints. `sky.SunAt(t, noon)` is `Config.SunAt(ofYear, t)`.
- A plugin can add lines to the telemetry: `render.Reporter`, handed to
  `TelemetryRenderer.With`; `sky.Plugin.Reporter` shows the time of day (and the pace when it is
  hurried or held) in both islands with heights.
- `render.Shade`, a brightness per corner, blended across a piece: `Frame.Sprite`, `Tile`,
  `SpriteRect`, `SpriteRectUV` and `TileRect` take one (`render.Even(1)` draws a sprite as it is).

**Terrain in the ECS**
- Every cell is an entity for good, made at Setup or found again after a load: `board.Plot` (its
  cell and its `Relief`, the heights of its four corners) and `Ground` (its kind). They carry no
  `world.Base`, so they are not in the world's space and do not count against `MaxCount`. The
  `Board` reads and writes them and keeps only which entity is which cell's; the terrain is saved
  with the ECS and `board.Resources` persists nothing. `Plugin.CellEntity(c)` returns the cell's
  entity and a bool, and `DropCellEntity` and the spawning on demand are gone.
- `Board.Version` counts every change to kinds and heights: a write through the board, or an effect
  altering a cell's `Ground` or `Plot`, the tick it lands and the tick it ends. The board reads
  that from `effects.Active.Altered`, set on every pass that rewrote a component through an
  `Alter`, and from `effects.Idle`, and never walks all the cells. `effects` takes `Idle` off entities
  without a `Base` too.
- `CellKind.Altitude` is gone. Heights are the ground's, not a kind's: `Layout.Heights` raises
  the ground when a Stage starts fresh, `Board.SetHeights`, `Relief`, `SetRelief`, and
  `board.MeanOfCells` builds heights from one number per cell. A hex cell is level. The demos'
  hills come from their layouts, and island-isometric's rise smoothly from the fields.
- Shaping as in Transport Tycoon: `board.Raise`, `Lower` and `Level` commands, `Shaping{Step,
  MaxStep}` with the ground round about following, `Plugin.WithShaping`, `Board.Lift` and
  `Flatten`. In a Quasi3D world the board is a `plugin.CommandHandler`: = and - under the cursor, a
  left drag with L held levels. island-isometric-demo shapes its island.
- Reading the terrain from the cell entities costs less than the map and the raster did: A* across
  a 128x128 board costs the same, the ground under a point about 42% less.
- Terrain is no longer an entity in the world's space: the board is the world's solid ground and
  cover (`world.Field`, `world.Cover`, `world.Plugin.SetField`/`SetCover`, on aabbworld v1.9.0's
  `collide.Config.Field` and `Cone.Cover`), read from the cells whenever collision or sight asks.
  A cell changed counts from the next tick and costs nothing to change; a tick of sight and
  collision over a quarter of a board rough costs about the same laid out in one block or
  scattered (3.5 ms and 4.3 ms, where the merged bodies cost 4.5 ms and 11.1 ms, and a whole
  rebuild with 330 KB of garbage on every change). `Solid` and `Veil` are independent: a solid kind
  cuts sight only with a `Veil` of 1 (the demos' walls have one), a thicket dims and is walked
  through, a forest may be both. A unit slides along a wall of many cells without catching on the
  seams. A contact with the ground is a `collision.Contact` with `Terrain` and `Cell` set; a
  `Meeting` is still between entities. Gone: `board.Plugin.WithCollision`, `Body`, `Collision`,
  `board.Family`, `MaxBodyCells`; the demos' `MaxEntCount` counts their units alone.

**Kinds**
- Package `kind/comp` holds what names one component of a Spec — `comp.Const`, `comp.Load`,
  `comp.Tagged`, `comp.Without` — and `kind` keeps the kinds: `Spec`, `Define`, `Of`, `Roster`.
- `world.Plugin.Roster()`: what the plugins in the game ask of a unit's kind, gathered as the
  plugins are made. `kind.Require[T](role, by, why)` names what the game must supply (world:
  `Position`; board: `Cell`, `Mover`; navigation: `Steering`), `Role.Default` what a plugin brings
  (world: `Velocity{}`; collision: `Collider{}`, `Physics{}`; `comp.Without[T]()` drops one).
  `Roster().Unit.Spec(own...)` builds the Spec and panics naming every requirement left unmet, by
  plugin and reason.
- `board.NewUnits[Row](brd, size, at)` and `Units.Define(name, domain, steering, extra...)`: a
  game's units over a board are defined by where a row says they stand, the domain they move in
  and their steering profile; `Position` and `Cell` come from the one point, `Mover` and `Layers`
  from the one domain, the roster is run and `kind.Define` called. The demos define their units
  through it.

**Board**
- Terrain kinds say whom they admit (`Allows`, a bitset of `Domain`s), whether they are `Solid`,
  how much they `Veil` sight (0 clear, 1 cutting; a forest 0.6), and what they cost per domain
  (`Costing`, `CostFor`); a unit's `Mover` says how it moves. `Passable` is gone.
- Solid terrain pushes units out and veiled terrain dims sight, read from the cells (see Terrain
  in the ECS); a hex is covered by `Grid.CellBoxes` — a middle band and capped strips.
- `Standing`, reported every tick to `board.Each` behaviors: the cell under an entity, its kind,
  its box; `Fell(domain)` says the entity is where it may not be.
- `Grid.CellsUnder`, `CellBounds`, `CellOutline`; hex cells drawn as hexagons; `TerrainMap.Version`.
- Cell entities (`CellEntity`, `Ground`) let an effect change terrain for a while.
- `CellKind.Name` is a `board.Name`, `MaxNameLen` bytes (`board.Named("grass")`, `String()`), so a
  `Ground` component is contiguous in memory; `CellKindDict.Get` and `Layout` keep taking strings.

**Plugins**
- Commands, the other direction of behaviors, as `control`'s vocabulary: a `plugin.CommandHandler`
  keeps a `control.Queue[C]` of each command type it defines, drains it in its own pass (`Issued`
  with the `PlayerID`, `Nobody` for none) and suggests `DefaultBindings` — a `control.Binding` is
  a `Trigger` (`KeyPress`, `ButtonPress`, `Drag`, `Wheel`, `ButtonHeld`, `CursorAtEdge`, exact
  `Mods`), the command `Command[C]` builds from a `Context` (camera, cursor, drag;
  `World`/`WorldBox`) and a label. `selection.Select` and `navigation.MoveTo` are such commands.
- `plugins/players`: who acts in the game, a carrier built over the command handlers
  (`players.NewPlugin(world, selection, nav)`): a `Local` player at the keyboard over the world's
  camera and `View`, `Add` one without (an AI, a client), `Defaults()` to bind, `Issue` for any
  command, `Pan`/`Zoom` with `CameraBindings`, the marquee of a drag drawn by its renderer,
  `Viewports(screen)` for the Scene to show the world through; two
  bindings on one trigger refused at `Bind`, a command nobody defines at Setup. Gone:
  `selection.Resources`/`DefaultEventHandler`, `navigation.Resources`/`MoveCommand`/
  `DefaultCommandEventHandler`, `world.WithCameraControls`.
- Tags are bits of families: `plugin.Tags[F]` is one component per family, `Kinds.DefineTag`
  names the bits (saved by name), `comp.Tagged` gives them to a kind, `Between(a, b, fn)` takes
  them as values; `Selectable` and `Selected` and the vision behaviors' tags are bits. `navigation.NewPlugin` takes the selection plugin.
- `plugins/effects`: temporary changes to entities — `Grant` and `Alter` in a `Spec`, `Lasts`
  or until `Dispel`, `Cast`/`CastFor`/`Dispel`/`Has` by entity id, `Active` saved with the entity.
- `plugins/world`: `Kinds.Reserve` and `Bodies` for kind-less entities; `Kinds.DefineTag`.
- `collision.Detector` is `CollisionSystem` (`NewCollisionSystem`), as every system is named.
- Leaving by an open edge is a component, `world.Outside`, not a set: whoever moves the box out
  marks it, `world.Each` behaviors of a `world.Leaving` registered on the world hear of it every
  tick it is out (despawned with none), and it is unmarked once back inside. `world.Plugin.OnExit`
  and `Tracked` are gone.
- Behaviors are built by the plugin that hosts them: `vision.Between`, `collision.Between`/`Each`/
  `Every`, `board.Each`/`Every`, `effects.Each`/`Every`, `world.Each`/`Every` (payload inferred
  from the function, one of `Moving`, `Leaving`, `Drawing`). `plugin.Between`/`Each`/`Every` and the
  hosts moved to `plugin/host`, a plugin author's package a game never imports; `plugin` keeps
  `Behavior`, `Tick`, `Tag`/`Tags`/`Any`, `Marks` (built by hosts with `MarksOf`).
- Two kinds of thing remain, behaviors and effects: `world.SpeedModifier`, `RegisterSpeedModifier`,
  `AppearanceModifier`, `AppearanceStrategy` and the renderer's `With*` are gone. Speed is a
  `world.Each`/`Every` of a `world.Moving` (board's terrain slows entities carrying `Mover`, and
  only those), drawing a `world.Each`/`Every` of a `world.Drawing` (`world.Draw.Overlay[T]`,
  `Draw.As[T]`, `Draw.With[T]`, `Draw.Facing`; `behavior.HitOverlay` is one), both registered on
  the world plugin. `Every` is `Each` without a state component.
- The end of an entity's last effect is a component, `effects.Idle`, on for one tick: `effects.Each`
  behaviors of an `effects.Idling` registered on the effects plugin hear of it once, and the board
  drops a cell entity it finds so. `effects.Plugin.OnIdle` and `board.Plugin.WithEffects` are gone.
- `vision`: sight through terrain — an entity carrying `Transparency` dims sight instead of
  cutting it (aabbworld v1.6.0: a ray spends its radius as a budget, a forest at 0.6 takes 2.5×
  its depth), `Sight.Clear` looks over the veils (a flyer), what cuts sight still cuts. A
  `Sight.Radius` above `MaxSightRadius` works; only the outline is coarser.
- Flying is a convention, not a feature: `Mover{Domain: Air}` on kinds that admit `Air`, a
  `Collider` without `Physics` so nothing pushes the flyer, `Costing(Air, 1)`, `Sight{Clear: true}`.
- `navigation`: route arrows every 15°, so hex steps draw true.
- `render`: `Hexagon`; `QuadBatch` draws in chunks under the 16-bit index limit.
- A tick running a `world.Moving` behavior allocates nothing any more (the per-chunk accessor was a
  fresh method value).
- The board's grid is drawn in one batch (now `render.Frame.Line`) instead of one
  `vector.StrokeLine` a line, and is left out where a cell spans fewer than 6 pixels. island-isometric-demo draws a frame in 4.2 ms of CPU instead of
  6.9 with the grid on, and 5.9 instead of 17.5 zoomed out to the whole island.
- A square grid's `CellsUnder` walks the rows and columns a box touches instead of sampling a
  lattice into a map, and counts the cells across a wrap seam, which the lattice missed; the board
  renderer finds the cells in view the same way (on a hex grid, by sampling marked in a slice).
  A frame's drawing costs 10–25% less CPU in the island demos.
- The board renderer reads each cell's heights, kind and sprite once a frame, not again for every
  neighbour's face: island-isometric-demo draws the whole island in 5.5 ms of CPU instead of 6.9.

**Demos**
- `navigation-hex-demo`, `navigation-vision-demo`, `navigation-vision-hex-demo`, `island-demo`,
  `effect-demo`. The two vision demos have a hawk that flies over the wall and the forest and sees
  through the forest, whose veil fades the other units' cones.

## v0.2.0 — 2026-09-22

Renamed to **gram**: the module is `github.com/kjkrol/gram`, the root package `gram` (`gram.Run`).
Plugin resource names (`gram.world`, `gram.collision`, ...) follow, so saves written by gokebiten
do not load. The API below is what settled since v0.1.1.

**Game**
- Stages and Scenes: a `game.Game` is a named set of `game.Stage` values, each with its own ECS
  built when entered, and each Stage a set of `game.Scene`s with a live `Composition` saying what
  is shown and which Scene takes input. `game.Runtime` is one interface for pause, quit, switching
  Stage, persistence and the camera.
- A launcher: `gram.Run(game)`.
- Persistence: resources matched by name; `PostLoader` and `Restorer` hooks.

**Plugins**
- `plugin.Plugin` is the one extension point; behaviors (`plugin.Between`, `plugin.Each`) are
  registered on the plugin that hosts them and refused elsewhere.
- `plugins/world`: config moved into the plugin (`ctx.UseWorld`); edge rules per axis; `OnExit`
  and `Tracked`; `Attach`, `Detach`, `Declare`; the entity renderer with appearance modifiers.
- `plugins/world/kind`: kinds defined from a `Spec` of `Const` and `Load` components; `Seed` and
  `Populate`.
- `plugins/collision`: `Collider` and `Physics`, `ShapeTest`, `Meeting` and `Struck` behaviors,
  ready-made `CountContacts`, `ShowHits`, `LogContacts`.
- `plugins/vision`: `Sight` cones scanned each tick into `Seen`, `Sighting` behaviors, drawn
  outlines; ready-made `Flee` and `Chase`.
- `plugins/board`: single-occupancy fix. `camera`: a root package with zoom limits.
- Clean architecture: `game`, `plugin` and `render` public; only `internal/engine` internal.
- On aabbworld v1.5.0: collisions through `collide.Engine`.

**Project**
- Every package has a `doc.go`; the root one carries the concepts, the tick lifecycle and the
  package graph. README rewritten, with `examples/minimal` as its example.
- All benchmarks in `bench/`; `Makefile` with `bench` and `bench-save`; results and method in
  `BENCHMARKS.md`.

## v0.1.1

Resources reorganised, camera improvements, internal logic hidden behind a public API.

## v0.1.0

First release: `Game`, `Plugin`, world, physics and camera plugins, the collision demo.
