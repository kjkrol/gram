# A level in files

A level is a folder: a manifest, the ground's heights as an image and what lies on the ground
as GeoJSON. It is the map a person or a tool writes; what a game derives from it (a ground's
points, a board's cells) is worked out as it loads, but for a board a map maker lays ahead and
keeps in the level's tiles ([A board in the tiles](#a-board-in-the-tiles)).

```
level/
  level.yaml          the manifest
  heights.png         the ground's heights
  features.geojson    what lies on the ground
```

`mapfile.Load(fsys, "level/level.yaml")` reads one; the files it names lie beside the manifest.
The package lays nothing: a board takes its geography from the `File`, a square or hex one by
its level's `geography:` (`board.Lay`, the board's `doc.go`), a mosaic's by the cells its tiles
keep (`grid.DefaultGrids`' `Mosaic`), laid and baked by a map maker from `mosaic.Load`. A level
that works is `testdata/level` here and `examples/look/ground/level`.

## Units and axes

A metre is a unit, everywhere. A place in the features is metres **east and north of the
level's south-west corner**, as a map is read. The world's y runs down, so a reader turns a
feature's `y` into `size.y - y`. The image's first row is the level's north edge: it needs no
turning.

## The manifest

```yaml
size: [1536, 1536]      # metres east to west and north to south
seed: 7                 # what the ground's points are scattered from
heights:
  file: heights.png
  pixel: 2              # metres between two pixels
  lowest: -60           # the height of the value 0
  step: 0.002           # metres a step of the value
features: features.geojson
sea:                    # how deep the sea lies under the level, told to the picture alone
  file: sea.png
  pixel: 128            # metres between two pixels
  step: 0.5             # metres a step of the value
corner: 8               # the radius the kerbs round a junction's corners at; 8 unset
roads:                  # how a road of each highway lies across
  residential:
    lanes: 2            # both ways
    lane: 3.5           # a lane's width
    walk: 2.5           # a pavement's
    kerb: 0.15          # how high the pavement stands
    verge: 1.5          # the verge's past it
    green: 2            # a strip of green between a kerb and its pavement; none unless set
    sidewalk: both      # where its pavements are when its tags say nothing; unset, both
```

A road's own tags adjust its highway's numbers, as `plugins/roads/site` reads them (`Across`):
`lanes` (one way and untagged, half the highway's), `width` or `est_width` (the carriageway's
metres, split among the lanes), `oneway`, a ring's `junction`, and the `sidewalk` family over
the table's `sidewalk` (`separate`: drawn as a line of its own, none by the kerb). A highway
without `walk` has no pavement whatever its tags say; a ring has none its tags do not give. A
pedestrian street (`pedestrian:`) is one strip as wide as its `lanes` of `lane` together, or
as its `width` says, with a verge either side; a track's (`track:`) way is its own.

A section may name a highway's kind as OpenStreetMap tells it, the highway and the value of
its tag named as the highway (a track's `tracktype`) after a slash; a road of that kind takes
it over its highway's:

```yaml
  service: {lanes: 1, lane: 3, verge: 1, sidewalk: no}
  service/driveway: {lanes: 1, lane: 2.5, verge: 0.5}
  track/grade1: {lanes: 1, lane: 3, verge: 1}
  footway: {lane: 2, kerb: 0.12, verge: 0.5}
```

A level whose table has a section for `footway` lays its pavement lines (`footway=sidewalk`)
as footways, each as wide as its `width` says or as the section's `lanes` of `lane`, standing
as high as its `kerb`, with its `verge` either side; a road's side has its pavement by the kerb
where such a line lies on the kerb, and none where one runs beside it farther off, the land
between a green strip. A section for `steps` lays the flights of steps alike, footways of their
own kind that never stand for a road's pavement, none meeting nothing to walk on at either end.

```yaml
  steps: {lane: 2, kerb: 0.12, verge: 0.5}
  crossing: {lane: 4}          # a crossing's width along the road, where the map gives none
  parking: {}                  # car parks laid
```

A level whose table has a section for `crossing` lays its crossings across its carriageways, as
wide along the road as the crossing way's `width` says or as the section's `lanes` of `lane`,
none where nothing walkable lies past a kerb or where it would cost more than two cells; one for
`parking` lays its car parks on the ground, a service road within one its ground, those the map
says lie under it, in a building of storeys, on a roof, along a carriageway's lane
(`parking=lane`) or beside it (`parking=street_side`) left out.

`size` is required. `heights`, `features` and `sea` are each optional: a level without the
first is flat at zero, without the second bare, without the third telling its sea as deep as
none says (the deep sea's colour).

Any other key at the top is a **part** of a reader's own, read by that reader alone and
skipped by the rest. The mosaic's:

```yaml
mosaic:
  apart: 2              # how far apart the ground's points lie at their finest; 2 unset
  rungs: 6              # over how many rungs they thin out where the heights let them; 6 unset
  coast: {least: 0.5}   # the least height of the land within the level's coasts, metres; a
                        # level with coasts names it
```

## Heights

A PNG of 16-bit grey. A pixel is a **corner**, not a square: the pixel `(i, j)` is the height
at `i × pixel` metres east and `j × pixel` metres south of the north-west corner, so an image
covering `size` has `size / pixel + 1` pixels a side. Its height is `lowest + value × step`,
exactly that on a pixel; between the pixels the ground is even (bilinear).

Refused: an image of another depth or colour, `pixel` or `step` unset, an image not reaching
`size`.

## The sea's depths

A PNG of 8-bit grey, its pixels corners as the heights' are: the pixel `(i, j)` is how deep the
sea lies at `i × pixel` metres east and `j × pixel` metres south of the north-west corner,
`value × step` metres, even between the pixels (bilinear), held at the image's edge. It is the
picture's alone (`File.Sea`): the ground keeps its heights, the sea's at zero, and a drawer
turns the sea to its shallows by it. A level cut into tiles keeps it whole beside its manifest.

Refused: an image of another depth or colour, `pixel` or `step` unset, fewer than two pixels a
side.

## Features

A GeoJSON `FeatureCollection`. A feature's properties are named as OpenStreetMap's tags are,
so a map drawn there, in QGIS or in JOSM is a level's features with its places turned to
metres. Every feature is read as it is, a `Point`, a `LineString` or a `Polygon`
(its first ring the outline, the rest holes) with its `id` and its properties as tags; another
geometry is refused.

### Kinds

What a feature is to a board's rules is its **kind** (`Feature.Kind`), told by its tags and
its shape as OpenStreetMap tells it:

| Kind | Tags | Geometry | What it is |
|---|---|---|---|
| `Roadway` | `highway=<class>`, any but the ways below | `LineString` | a road's middle line, of its class: OpenStreetMap's `motorway` to `residential`, `living_street`, `service` and `track`, a link (`secondary_link`) as it is, or a word of the level's own |
| `Pedestrian` | `highway=pedestrian` | `LineString` | a pedestrian street |
| `Pavement` | `highway=footway`, `footway=sidewalk` | `LineString` | a pavement the map draws as a line of its own, beside its road |
| `Crossing` | `highway=footway`, `footway=crossing` | `LineString` | a pedestrian crossing, from one side of the road to the other |
| `Crossing` | `highway=crossing` | `Point` | a pedestrian crossing on a road's line |
| `Steps` | `highway=steps` | `LineString` | a flight of steps |
| `Square` | `highway=pedestrian` | `Polygon` | a square (`area=yes` in OpenStreetMap) |
| `Parking` | `amenity=parking` | `Polygon` | a car park; `parking` says of what kind |
| `Coast` | `natural=coastline` | `Polygon` | the land within a coastline, an island's or an islet's; the sea lies outside every one |
| `Stream` | `waterway=stream` or `river` | `LineString` | water running down its own bed, a river a wider one; under the ground where `tunnel` is other than `no` or `location=underground` |
| `Channel` | `waterway=canal`, `drain` or `ditch` | `LineString` | water led along a bed dug for it: a canal, a ditch, an island's levadas |
| `Other` | anything else | any | land, a place, a ford: its reader's by its tags |

The roadways and the pedestrian streets are the level's **roads** (`File.Network`); a pavement,
a crossing and steps are ways to walk, roads of none. Of a feature of a kind but `Other` the
rules read these tags alone (`mapfile.Keys`), so a map maker writes it with these and no more:

| Tags | What they tell |
|---|---|
| `highway`, `footway`, `amenity` | the kind, and a road's class |
| `lanes`, `width`, `est_width` | how wide: lanes, metres, metres guessed |
| `oneway`, `junction` | one way; `junction=roundabout` or `circular`, a ring |
| `service`, `tracktype` | a service road's use (`driveway`, `parking_aisle`, `alley`), a track's grade |
| `area` | `yes`: an area, not a line |
| `sidewalk`, `sidewalk:both`, `sidewalk:left`, `sidewalk:right` | a pavement beside the road: `yes`, `both`, `left`, `right`, `no`, `none`, or `separate`, drawn as a line of its own |
| `bridge`, `tunnel`, `layer` | over or under: a bridge, a tunnel, and the layer it lies on |
| `location`, `indoor` | `location=underground` or `indoor`: under the ground or within, with no tunnel |
| `parking` | a car park's: `surface`, `street_side`, `lane`, `underground`, `multi-storey`, `rooftop` |
| `natural` | `coastline`: the area is the land within a coastline |

Of a stream and a channel the rules read these alone (`Kind.Keys`), and `mapfile.Keys` is every
kind's together:

| Tags | What they tell |
|---|---|
| `waterway` | the kind: `stream`, `river`, `canal`, `drain`, `ditch` |
| `name` | its name |
| `width` | metres |
| `intermittent` | `yes`: dry part of the year |
| `tunnel`, `layer`, `location` | under the ground: a culvert or a tunnel |

### Readers

What a feature becomes is its reader's:

| Feature | Geometry | Reader | What it becomes |
|---|---|---|---|
| a road, `highway=<kind>` | `LineString` | the mosaic | a road's middle line, laid across as `roads.<kind>` says |
| `highway=<kind>` | `LineString` | a square or hex board | a road of the kind the level's table names, over the cells the line's points lie in |
| `waterway=<kind>` | `LineString` | a square or hex board | a river, its last point where the water goes; `width`, metres, is how wide it runs: one number for the line, or one a point between semicolons (`"4;4.5;6"`), even from point to point; without it as wide as the level's table says |
| `highway` with `bridge`, `tunnel` or `ford` | `LineString` | a square or hex board | a bridge, a tunnel or fords of the kind the level's table names, from the cell before what it crosses to the cell after; the roads lead onto it |
| `ford=yes` | `Point` | a square or hex board | a ford of the river it lies on |
| a square, `highway=pedestrian` | `Polygon` | the mosaic | a square, a cell within its outline, where the table has a section for pedestrian streets |
| a pavement, `highway=footway`, `footway=sidewalk` | `LineString` | the mosaic | a footway along its line, where the table has a section for footways, or the pavement by the kerb of the road it lies on |
| a crossing, `footway=crossing` or `highway=crossing` | `LineString`, `Point` | the mosaic | one cell across the carriageway it crosses, between two lines across, where the table has a section for crossings; past a kerb the footway beyond a green strip goes on to it, and it goes on through the land between two carriageways |
| steps, `highway=steps` | `LineString` | the mosaic | a flight of steps along its line, where the table has a section for steps |
| a car park, `amenity=parking` | `Polygon` | the mosaic | a car park, a cell within its outline past the roads' land, where the table has a section for parking |
| any tag the level's table names | `Polygon` | a square or hex board | the kind of the cells whose middles it holds |

The mosaic refuses a road the manifest names no section for, never skips it: a road missing
from the picture is harder to find than a message. It lays a road of every section the table
has, by its tags as `roads/site` reads them. The pedestrian streets and the squares it lays
where the table has a section for pedestrian streets, and leaves aside where not; a piece of
pedestrian street lying for half its length or more in a square, its whole width within, is
the square's, and a service road so in a car park the car park's. The pavement lines, the
crossings, the flights of steps and the car parks it lays where the table has a section for
each, and leaves aside where not. A level whose tiles carry a board it lays from them, working
out nothing of its roads.

### Where roads meet

Junctions are never written. The roads' lines that share a point (to a centimetre) meet
there; a way to walk meets none and cuts none:

- a line passing through a point another line has is **cut** there;
- where exactly two ends of one highway and the same tags meet, they are **joined** into one
  road, so a road may be drawn in as many lines as is handy; a road's `Tags` are its lines'
  of the list above;
- where three or more meet, there is a **meeting**: a junction, its corners rounded at
  `corner`.

A point twice in a row is one point. The mosaic lays every junction as `roads/site` shapes
it, a roundabout's ring in its sectors round its island; one it cannot shape is laid as its
ground alone.

## A level in tiles

A level of an island's size is cut into tiles by `mapfile.Cut(fsys, "level/level.yaml", out,
mapfile.Cutting{...})` (`mosaic.Cut` with the mosaic's defaults). The folder above stays what a
person edits; the tiles are cut anew from it and never edited by hand. `Load` reads either.

```
out/
  level.yaml                      the manifest, the files it named taken out, its tiles said
  0/<column>_<row>/heights.png    the level as it is
  0/<column>_<row>/features.geojson
  3/<column>_<row>/...            the overview
```

```yaml
tiles: {side: 1024, margin: 32, tiers: [0, 3]}
```

- A tile's side is a power of two metres and a whole number of the heights' pixels; a game
  picks a multiple of its world's sector side. Tiles count from the north-west corner, as an
  image's rows do; one at the level's edge is as small as the level leaves it.
- Two tiers. `0` is the level as it is. `3`, the overview, has tiles eight times the side,
  heights every eighth pixel (taken, not averaged), the roads, the squares and the coasts, never
  a way to walk nor a water's line, and of the rest only what the cutter is told is drawn from
  far off (`Cutting.Overview`; the mosaic's, unset: whatever is 64 m or more across). A line is
  never simplified, in either.
- A tile with no height over zero and nothing on it is not written, and a tile absent is the
  sea: level zero, nothing on it.
- A tile's heights reach one pixel into the next tile, the edge both share, and every tile is
  of the manifest's one `lowest` and `step`: no seam shows.
- A point, a line and an area no wider than a tile lie whole in every tile whose box grown by
  the margin they touch, and are read once, by their `id`. Give the features ids: one without
  is named by its place in the file, which the next cut may change.
- An area wider than a tile is cut to each tile and its margin, the piece tagged
  `clipped=true` and keeping the area's id.
- Places stay the level's, metres east and north of its south-west corner, in every tile.

A reader takes a level in tiles as it needs it: `File.Tiled`, `File.Tier` and `File.Margin` say
what there is (`Margin`: how far past its tile what a tile holds may lie, an area wider than a
tile cut to the tile grown by it), `Within` and `HeightAtTier` read the tiles a place asks for,
`NetworkAt` the roads of a tier, `BoardWithin` the board, and `File.Hold` bounds how many
tiles' heights stay read. The mosaic's census and bake lay its ground so, a tile at a time.

## A board in the tiles

A board is worked out of a level by rules that take long (the mosaic's: `roads/site` and
`mosaic/site`), so a map maker lays it once and keeps it in the level's tiles, where its census
and its bake read it a tile at a time and work none of it out. What is kept is the board's
points, never its cells' shapes: a reader puts the points on its plane and the plane makes the
same cells of the same points. `mapfile.CutBoard(dir, "level.yaml", board)` writes one into a level in tiles,
`File.Boarded(rules)` says whether a level has one, `File.BoardWithin(box, rules)` reads it.
`mapfile.KeepBoardHeights(dir, col, row, rules, points, plain)` writes a tile's points their
heights and steps anew where a map maker lays an area of the board again, and refuses points
that are not the tile's own in place, kind and order.

```
out/
  level.yaml                      tiles: {..., board: {rules: 1}}
  0/<column>_<row>/board.bin      the board's points lying in the tile
```

- `board.rules` is the version of the rules that laid the board. A reader names the version of
  its own and refuses a board of another, plainly: a board laid by older rules is laid anew,
  never used as it is.
- Only the finest tier carries a board. A point lies in the one tile its place falls in (a
  place on a seam in the tile past it, one past the level's edges in the nearest); a mask in
  every tile its box reaches, edges counted; each tile holds what the groups of its points are.
- A **group** is a cell: its number is the level's, the same in every tile the cell's points
  lie in, so a cell spread over several tiles is one. Group 0 is none.
- A tile with nothing of the board has no file. `BoardWithin` reads the tiles whose squares a
  box overlaps (not those it only touches along an edge, so a tile's square reads that tile
  alone), each point once, each mask and each group once.

`board.bin`, little-endian:

| bytes | what |
|---|---|
| 4 | `GRBD` |
| 4 | the format's version, `2`; a reader refuses another |
| 4 | the rules' version, the manifest's |
| the rest | a zlib stream of the body below |

The body: four counts (`uint32`): points, points told plainly, masks, cells; then the points,
then the points told plainly, each as columns of their count, then the masks, then the cells.

| column | what |
|---|---|
| x, y | the place, metres east and south of the north-west corner, as the world has them (`float32`) |
| height | metres (`float32`) |
| keep, from | the coarsest tolerance the point still stands at and the finest it stands from (`float32`; keep may be infinite) |
| step | what sets its cell apart in height from neighbours of another step (`uint32`) |
| group | its cell, 0 none (`uint32`) |
| flags | its kind in the low seven bits, the rules' number; the high bit set where the game's diagram leaves it out and the picture alone shows it (`uint8`) |

A column of 32-bit values (a float by its bits) is written as differences: the first value as
it is, each next as its difference from the one before, modulo 2³². A mask is its number in the
level's board and its outline's count (`uint32` each), then its corners' x and its corners' y as
two such columns. A cell is its group (`uint32`), its kind (`uint8`), the stretch, strip,
junction and piece of the level's roads it is of (`int32` each, -1 none), as the rules number
them, and its line's count (`uint32`), then its places' x and y as two such columns: the line
through the middle of the strip the cell is, from its start to its end, as the rules laid its
rows along a path, none for a cell of no such strip. A reader refuses the format before, whose
cells kept no line.

The kinds of the mosaic's rules (`mosaic/site`, rules 14): `0` a lane, `1` a pavement, `2` a
verge, `3` a junction's middle, `4` a roundabout's sector, `5` an island, `6` the bank beside a
verge, drawn alone, `7` a separator, `8` an islet, `9` a square, `10` a pedestrian street, `11`
a footway, `12` a green strip, `13` a track's way, `14` a crossing, `15` steps, `16` a car park.
A lane, a pavement, a verge, a separator, a pedestrian street, a footway, a green strip, a
track's way and steps have a line: at every station of the path their rows are laid along,
the place amid the cell's rows there; of a cell laid along several paths, the one it has the
most stations on, with those going on past either end of it; of a cell standing at one station
alone, from the start of the stretch of path its rows are laid along to its end, through it.
A cell of land no road's, a separator's, an islet's, a square's, a footway's, steps' or a
footway's verge's, a green strip's, a car park's or the verge of a small block or of a square,
is of no stretch, strip or junction: its piece is its number among its kind's. A crossing's is
of its stretch, its piece the crossing's number in the network.

## The ground and the cells in the tiles

A board's ground is drawn and played by cells worked out of its points by a plane (the
mosaic's), which takes long, so a map maker bakes them once (`mosaic.Bake`) and keeps them in the
level's tiles beside the board: a reader draws the meshes as they are and plays the cells as they
are, working none of it out.

```
out/
  level.yaml                      tiles: {..., board: {rules: 14}, ground: {format: 4, tolerances: {...}, afar: {1: 2, 2: 4, …}}}
  0/<column>_<row>/cells.bin      the cells of the game's anchored in the tile
  0/<column>_<row>/ground.bin     the tile's ground, a mesh a sector and level
  1/<column>_<row>/ground.bin     the ground told from afar, its finest step
  …
  5/<column>_<row>/ground.bin     the ground told from afar, its coarsest step
  3/<column>_<row>/lines.bin      the lines of the roads and the open water drawn from afar
  3/<column>_<row>/storeys.bin    the storeys of the cells under the roads off the ground
```

- `ground.tolerances` says, by a level's name (`L2`…`L5`), how far the meshes drawn at it may lie
  from the map's ground; `ground.afar` the tiers whose tiles keep the ground told from afar, a
  step each, the finer the lower, each step's points twice as far apart as the one's before,
  and how far from the map's ground each may lie;
  `ground.format` is the version of what the tiles keep of the ground, `4`, a reader refusing
  another: a level of format `3` keeps a single ground from afar in the overview, and has its
  grounds from afar written anew (`mosaic.KeepAfar`). A level whose tiles keep no ground has no
  `ground:`.
- Every tile of the finest tier has both files, a tile of the sea's too: its folder holds them
  alone, no heights and no features, and is still the sea.
- `KeepGround` and `KeepCells` write a tile's, `KeepGrounded` the manifest's part;
  `File.GroundKept`, `File.AfarTiers`, `File.AfarTolerances`, `File.GroundOf` and
  `File.CellsOf` read them. A tier of
  the ground from afar past the tiles' own (`tiles.tiers`) has folders holding `ground.bin`
  alone.
- A tile of the overview keeping a piece of a line has `lines.bin`, and the manifest says
  `tiles: {..., lines: {format: 1}}`; `KeepLines` and `KeepLined` write them, `File.LinesKept`
  and `File.LinesOf` read them. A level without has no `lines:`.
- A tile of the overview holding the middle of a cell with a storey has `storeys.bin`, and the
  manifest says `tiles: {..., storeys: {format: 1, told: {...}}}`, `told` counting by name what
  the map maker found of them, the counts that are not zero alone (a way stepped through a
  corner, a storey left out of a cell of more than three, a tube with less ground over its floor
  than its room...); `KeepStoreys` and `KeepStoreyed` write them, `File.StoreysKept` and
  `File.StoreysOf` read them. A level without has no `storeys:`, and its cells no storeys.

`cells.bin`, little-endian: `GRCL`, the format's version `3` and the rules' version (`uint32`
each), then a zlib stream of the body: five counts (`uint32`): cells, rings, corners,
neighbours, places along the cells' lines; then the cells, each a column of their count, the
32-bit ones as differences as `board.bin`'s:

| column | what |
|---|---|
| id | the cell's number in the level, `0` to the count of the level's cells less one: the board's by their groups' order, the ground's own after them tile by tile |
| stretch, strip, junction, piece | of the level's roads, as `board.bin`'s cells (`int32`, -1 none); the ground's own all -1 |
| anchor x, y | the least of its points of the game's, by x and then y (`float32`): the cell's identity, which tile keeps it and the order of the numbers |
| middle x, y, height | where one stands in it and what one aims at, within its outline: halfway along its line, else the place of its outline deepest within it; and the ground's height there (`float32`) |
| box | its outline's least x, least y, greatest x, greatest y (`float32`) |
| rings, neighbours, line | how many of each it has, the line's its places (`uint32`) |
| kind | the rules' kind (`uint8`, a column of bytes); past the rules' own the ground's own and the sea's (the mosaic's: `17` and `18`), then from `19` the ground's own under each of the covers the map maker tells it by, in the map maker's order |

then a column of each ring's corners' count; then the corners, x, y and the ground's height at
the corner on the cell's side (`float32` columns), ring after ring, cell after cell: round each
piece the way round that turns left, round each hole the other way; then the neighbours, cell
after cell, as columns: the neighbour's id (`uint32`); the ends of the longest stretch of edge the
two outlines share, each a corner of one lying on the other (x, y of one, x, y of the other,
`float32`), in the order the cell's outline runs; how much higher the ground lies on the
neighbour's side of it (the kerb, metres, `float32`); how long the stretch is along the edge
(the width, whole centimetres down, `uint32`); and how far along the cell's line from its start
the stretch lies beside it, the least and the greatest of the places of the line nearest its
corners, never past the line's length as its places summed in `float32` make it (the feet,
whole centimetres down, `uint32` each, 0 where the cell has no line); then
the places along the cells' lines, x and y (`float32` columns), cell after cell.

A pair of neighbours tells one portal, worked out once for the pair: each tells the same two
ends, its own the other way round from the other's, the same width and its kerb the other way
up. A neighbour met at points alone has its portal's ends both at the least of them, its kerb
and its width 0, and so has one sharing a stretch of two centimetres at the most whose ends are
pulled to one corner; one all round a ring, or round it but for a gap its ends are pulled
across to one corner, the ring from its least corner, by x and then y, to the corner farthest
from it, as wide as the stretch is long. A cell's line is its strip's line in the
board (`board.bin`) as far as it lies within the cell, thinned to the standard scale's
tolerance with no stretch of it crossing the outline, turning back by more than a right angle
within a metre nowhere but where going straight on would leave the cell; a cell of fewer than
two places of it within has none. A reader refuses the format before, whose pairs could tell two portals and
whose cells kept no middle, line or width.

`ground.bin`, little-endian:

| bytes | what |
|---|---|
| 4 | `GRGD` |
| 4 | the format's version, `3`; a reader refuses another |
| 4 | the meshes' count |
| 8 | the tile's origin, its north-west corner, x and y (`float32`, the level's metres) |
| 4 | the metres a step of a height (`float32`) |
| 36 a mesh | its square (least x, least y, greatest x, greatest y, `float32`), the finest and the coarsest level it is drawn at (`uint8` each), two bytes of zero, its base, a height in steps (`int32`), its vertices', indices' and stream's counts (`uint32` each) |
| the rest | each mesh's stream, one after another |

A mesh is the triangles of the ground drawn at its levels that touch its square grown by 16 m:
neighbouring squares overlap in that band, the depth deciding where they meet at levels apart.
A tile of the finest tier keeps for each world sector of it the strategic scale's (L4) and,
where its triangles draw some of the board (a surface of the board's kinds: neither the
ground's own, its sea, its water nor a cover of it), the standard scale's (L2 to L3); elsewhere the strategic one's
serves every level from L2. One of a tier of the ground from afar keeps one, the whole tile from
afar (L5) in that tier's step.
Read, a mesh is the GPU's: its vertices, three 32-bit words each, and its triangles, three
vertex numbers each (`uint32`), to be uploaded as they are:

| word | bits | what |
|---|---|---|
| 0 | 0–23, 24–31 | x from the origin in 1/128 m, signed; the surface's kind, a number of the map maker's (the mosaic's `Kind`: `0` to `13` its own, `14` the sea, a triangle of the ground's own all of whose corners stand at zero or below, `15` a stream's water and `16` a channel's, then from `17` the ground's own under the covers in the order of the cells' kinds from `19`, a triangle of the ground's own drawn as the cover of the cell its own point lies in, a bank's as the land's beside it) |
| 1 | 0–23, 24–31 | y from the origin in 1/128 m, signed; the shade it takes (`render.Taking`, zero every one) |
| 2 | 0–15, 16–23, 24–31 | the height in steps over the mesh's base; the way up off the ground, z no less than zero, on an octahedron unfolded over a square turned by an eighth, a byte a side: (x + y, x − y) for (x, y) over \|x\| + \|y\| + z, from −1 at 0 to 1 at 255 |

A mesh's corners are welded: one vertex a place and height of the ground, its way up of every
face meeting there by the ground each covers, no two places nearer than two units; a step's face
has vertices of its own, upright, facing its lower side. A triangle's surface's kind and the
shade it takes are its first vertex's: a vertex several triangles share may tell another's.

A mesh's stream is zlib of its words as columns: each of a vertex's three words a column, then
the indices one, each value as its difference from the one before, zigzagged (a difference d as
`d << 1 ^ d >> 31`), a column's lowest bytes first and its highest last.

`lines.bin`, little-endian: `GRLN`, the format's version `1` and the pieces' count (`uint32`
each), then a zlib stream of the pieces as columns, each value a 32-bit word as a mesh's
stream keeps its words (differences, zigzagged, a column's lowest bytes first):

| column | what |
|---|---|
| from x, from y, to x, to y | the piece's ends, the level's metres in 1/128 m (`int32`) |
| from height, to height | the ground's heights at them as the tile's ground told from afar tells them, in 1/128 m (`int32`) |
| half | half the line's width, in 1/128 m |
| look | its rank in bits 0–1 (1 to 3, the higher the more it matters), 1 in bit 2 where it is water, 1 in bit 3 where it runs under the ground, in bits 16–31 how far along its line it starts, in quarter metres modulo 16 384 m (what a broken line's dashes are counted from; told of a road under the ground alone), and in bits 8–15 the kind of surface whose colour it is drawn in (as a mesh's vertex tells its surface's) |

`storeys.bin`, little-endian: `GRST`, the format's version `1`, the rules' version and the
counts of its seven tables (`uint32` each), then a zlib stream of the tables one after the
other, each as columns as `lines.bin`'s; places, heights, widths, thicknesses and rooms in
1/128 m (`int32`):

| table | a record's columns |
|---|---|
| storeys | the cell's number; its level, 1 to 3; its complex's number; its decks' thickness; its tubes' room; how many nodes, ways and hubs it has |
| nodes | x, y, height; which of the cell's neighbours, as `cells.bin` lists them, a crossing leads into (`int32`, -1 none); the level it arrives at there in bits 0–7, the ground's 0 at a head, and in bits 8–15 what the node is: 0 a joint of its ways, 1 a crossing into the neighbour, 2 a landing onto the ground within its own cell where there is no cell to cross from, 3 a dead end |
| ways | the nodes it runs from and to, by their order in the storey; half its width walked; 1 where it runs under the ground (a tube's); how many stations it has |
| stations | x, y, the carriageway's height; how much it rises across a metre to the way's left, in 1/65536 (`int32`) |
| hubs | how many corners its outline and how many end lines it has |
| hubs' corners | x, y |
| hubs' lines | the end line's ends, x, y and x, y, and the arm's height there |

each storey's nodes, ways and hubs following its own, each way's stations its own and each
hub's corners and lines its own. A storey is a connected piece of the roads off the ground
within one cell: the lines of the decks and tubes and the legs of the hubs (from each arm's end
to the junction's middle) cut by the cells, the pieces within a cell joined where they meet one
storey, two side by side or a line coming back two. A way's height and tilt run straight
between its stations, as the decks' do; a place within a hub stands at its lines' heights, each
the more the nearer. A storey ends where its road crosses into a neighbour, at the same place
and height as the neighbour's storey it leads to; at a head, where its road meets the ground,
into the ground of the cell the head lies in, the way from the head on a storey of the cell
beyond. It lands on the ground within its own cell only where there is no cell to cross from (a
tube's dead-end mouth, the far head of a short bridge). A way is its cell's while it leaves it
and comes back no farther off than half its width, 3 m at the least, and past a head over the
head's cell: a storey is found by its ways, not by the cell under a place.

A piece is a stretch of a road's or an open stream's line as far as it lies in the tile, its
line thinned to 2 m and cut no longer than 128 m and where the ground told from afar between its
ends strays more than a metre from the straight line between their heights. A road's in a tunnel
is kept as running under the ground, at the heights of the ground over it.
