# ⏱️ gram Benchmarks

[← Back to README](./README.md)

> What each benchmark measures, the numbers at v0.6.0, and what they say about a tick and a frame.

## Environment

- **CPU:** Intel(R) Core(TM) i5-8265U CPU @ 1.60GHz (4 cores, 8 threads)
- **GPU:** Intel UHD Graphics 620 over Vulkan; the screen 1920×1080 (the demos)
- **Go:** 1.27.1 with `GOEXPERIMENT=simd` (the Makefile's and CI's build), Linux

Every number below is the **median of 5 runs** (`make bench-save`: `-count=5 -benchmem`) at
`c1f2d419` (v0.6.0), 2026-10-27, one benchmark after another on an idle machine (the load 0.4 as
it began, 1.3 as it ended, the desktop up); the navigation's, the routing's and the standing
sections were measured anew the same way at `feat/pace` (astar v1.2.0) on 2026-10-28, and say
so. Within a set the runs lie within 1–5% of the median
for most benchmarks; a scene whose first ticks vary or a frame the GPU schedules spreads 10–25%,
said where it does. A long run warms the machine and its later benchmarks come out slower:
`Vision_Relief`, `Text_Panel` and `Frame_UI`, late in the suite's order, had come out 25–150%
higher than ever before, so they were measured again apart, 5 runs each on a cool machine, and
are given so (the ticks measured again beside them agreed with the suite within 5%, the island's
frames were 6–7% quicker). This machine drifts by up to ~10% between runs, so a change is judged by
running the old and the new tree **alternately**, never one run each
([How to benchmark](#how-to-benchmark)). The numbers of the stages of `doc/plans-perf.md` as
each measured them, with their methods and dates, are kept in
[`doc/benchmarks-history.md`](doc/benchmarks-history.md).

All benchmarks live in [`bench/`](bench/) and build their Stage the way a game does — plugins
installed through a headless `game.Initializer`, entities spawned from kinds — then tick the ECS
directly, with no window; the frames draw on a headless GPU device. "0 allocs/op" means a steady
tick allocates nothing; a small B/op on the larger scenes is the amortised growth of buffers kept
between ticks. A scene that evolves over its ticks (the navigation's crowd, the expanse) measures
a mean over the ticks it ran, so only runs of one `-benchtime` compare (the default's here). A few
benchmarks live beside what they measure (`plugins/vision`, `plugins/navigation`, the painter, the
composer, the grids); their sections say where.

## World tick — `Benchmark_World_Tick`, `Benchmark_World_PositionScan`

`Benchmark_World_Tick` is one tick of the world and motion plugins: the velocities folded into
each entity's step, every box moved under the edge rules (a chunk's boxes in one call, aabbworld's
`TranslateRun`), the space reading every `Base` where goke keeps it. `Benchmark_World_PositionScan`
is the floor under it: every entity's `Base` read through a goke query, chunk by chunk. The boxes
are 20×20 on a lattice over a 4000×4000 torus.

| Scene | Tick | Position scan |
|:---|---:|---:|
| 1,000 boxes | 8.7 µs | 2.4 µs |
| 5,000 boxes | 35.6 µs | 11.9 µs |

0 allocs/op. The tick is the moving itself: of the 5,000 (the profile below) aabbworld's
`TranslateRun` 37%, `clampStep` 13%, `inside` 11%, `MaxStep` 9%; the walk of the chunks under 10%.

### Drawing, publishing and both — `Benchmark_World_Draw`, `_Publish`, `_Frame`

The entities are published once a frame, after its ticks, and drawn from what was published:
`Benchmark_World_Publish` is the publishing alone (the entity renderer's record of every entity in
some camera's view: the box, heading, speed and `Z`), `Benchmark_World_Draw` composes the frame
from the records (the look's sprite laid for every box in view), `Benchmark_World_Frame` both.
Worlds of 5,000 boxes 20×20 on a 4000×4000 torus (and of 50,000) spaced on a grid, drawn through a
camera viewing all of it, a quarter, a twentieth or a hundredth, through two cameras a quarter
each, or a twentieth and a hundredth of 50,000; the cases are named by the boxes in view.

| In view | Publishing | Drawing | Both |
|:---|---:|---:|---:|
| 5,000 of 5,000 | 57.6 µs | 431 µs | 480 µs |
| 1,296 of 5,000 | 22.2 µs | 112 µs | 135 µs |
| 256 of 5,000 | 10.8 µs | 22.2 µs | 33.3 µs |
| 49 of 5,000 | 8.4 µs | 4.6 µs | 13.0 µs |
| 1,296 and 1,190 of 5,000, two cameras | 39.2 µs | 220 µs | 262 µs |
| 2,809 of 50,000 | 110 µs | 242 µs | 353 µs |
| 529 of 50,000 | 82.2 µs | 45.5 µs | 128 µs |
| 5,000 of 5,000 at L4 (points, v0.19) | 65.3 µs | 199 µs | |
| 49 of 5,000 at L4 | 9.0 µs | 2.3 µs | |
| 5,000 of 5,000 at L4, a quarter kept (`Keep`) | 99 µs | | |
| 5,000 of 5,000 at L5 (points, as L4; v0.20) | as L4 | as L4 | |
| 49 of 5,000 at L5 | as L4 | as L4 | |

The sheets (v0.20, `Benchmark_World_Sheet`): a world of 64 standing things (`world.Fixed`) in one
sector seen at L4, photographed into the sheets and waited for (a 1×1 copy read back), and a
frame of 8 sectors so; each op is a publish, a compose, the photographs and the wait, of which
the publish, compose, copy and readback alone are ~0.45 ms and 436 allocations (wgpu's, a Vulkan
call each).

| Photographed | Time | Allocations |
|:---|---:|---:|
| one sector of 64 things | 1.27 ms | 1,131 |
| a frame of 8 sectors | 1.96 ms | 1,131 |

The preview (v0.20, `Benchmark_World_Preview`): a field never unfolded is told its `Unfold` as
though its sector came down, and the 256 parts its rules would spawn are recorded as shots for
the sheet instead; each op is the preview and a publish.

| Previewed | Time | Allocations |
|:---|---:|---:|
| a field of 256 parts, no look of its own at L4 | 104–117 µs | 1 (the shots, 12 KB) |
| a field declaring an L4 look (no preview) | 18–20 µs | 0 |

The sheet files (v0.20, `Benchmark_World_SheetFiles` in `plugins/world`, since it needs the
store): one tile of 512×512 texels, the albedo and the relief, read from PNG into the sheets'
bytes and written back (`png.BestSpeed`, in a goroutine in the game, at most a tile a second).

| Tile | Time | Allocations |
|:---|---:|---:|
| load | 2.5 ms | 822 (2.1 MB) |
| save | 29.4 ms | 528 (1.7 MB) |

Madeira with its forests and settlements as fields (v0.20, the topography demo, a probe at
1024×768, both builds without SIMD, Intel UHD 620): at the start view, the whole island at L4
(736 sectors), the steady tick is 8.7 ms (11–18 ms for the first ~6 s: the previews and the
hierarchy), the publishing 0.75 ms, the drawing 2.3 ms and the presenting 22 ms (the island in
the sheets, 173 sectors with the photo mesh), 40 FPS; the tiles of the view are 0.9 MB. Over the
forest at L2 the orthographic camera unfolds every field within the Sight: 24,000 trees, a tick
of 20–30 ms (the publishing 5 ms), the drawing 5 ms, 40–50 FPS. Both are open items in the
roadmap.

0 allocs/op. The publishing walks the world and writes a record an entity in view: under 2 ns an
entity walked and some 10 ns a record. The drawing costs the boxes in view, about 85 ns a box
(+2–4% with the version a level picked for every layer and the level read at the middle held in
the view's bounds, v0.18),
three fifths of it the look laying the sprite (`Flat.Sprite`, `VisitWrapImages` for a torus's
copies), the rest the frame's placing (`Frame.At`, `Lifted`) and the atlas's lookups.

The levels' rungs (v0.19; the first world cut into sectors of 1024, the camera's pixel a unit set
so every sector is at L4 or L5): at L4 a figure is a point without a look, ~40 ns a box drawn, the
record the same; keeping a quarter (`Ladder.Keep`) costs the hash of every entity in view at the
publishing (~7 ns each) and spares three quarters of the points drawn (~150 µs here), a gain where
the drawing outweighs it. At L5 with a ground reading the sum (`world.Plugin.Aggregates`) the
publishing summed a box's colour into the texels it covers instead of a record (v0.19, ~90 ns a
box); since v0.20 the sum is gone: what stands is photographed into the sheets (above) and a unit
at L5 is a point as at L4, so the L5 rungs equal L4's (the publishing of 5,000 at L5 657 → 83 µs).
Against v0.18 the plain rungs publish +4–6% (the level and the hash read for every entity) and
draw −5%. At v0.20.0 (the field aggregates' records, a piece a sector) the plain rungs stand: 49
in view −3.8%, 5,000 +0.9% against v0.19.1, once the fields' checks left the plain path (a
`seenAny` that stopped inlining had cost the 49 rung 40%); with the sheets and the banners the
plain publish is −3…−10% against that, once its walk was kept apart from the stand-ins' (one loop
with the sheets' state had cost +20…28% on every rung: eight spilled stores an entity, and
`seenAny` inlined sharing registers with the new locals; `seenAny` is `//go:noinline` now, the
record's zero stores merged in field order, `progress`'s guard inlined).

## Collision tick — `Benchmark_Collision_Tick`, `Benchmark_Collision_Swept`

One tick of world, motion and collision at the collision demo's scales: movement, the pairs
swept, every overlapping pair tested, bounced and pushed apart, with a `CountContacts` trigger
counting. The scene is a 1024×1024 torus covered to a share of its area with square boxes of one
side, each heading somewhere at random, after 120 ticks so the boxes have spread; "covering 20%"
means the boxes' total area is 20% of the world's. `Benchmark_Collision_Swept` is the 10×10 scene
at 20% with swept shots (`collision.Sweep`) crossing it.

| Scene | Entities | Tick | Contacts a tick |
|:---|---:|---:|---:|
| boxes 20×20, covering 20% | 524 | 124 µs | 16 |
| boxes 20×20, covering 40% | 1,048 | 371 µs | 91 |
| boxes 10×10, covering 20% | 2,097 | 523 µs | 122 |
| boxes 10×10, covering 40% | 4,194 | 2.06 ms | 696 |
| boxes 8×8, covering 20% | 3,276 | 890 µs | 233 |
| boxes 5×5, covering 20% | 8,388 | 2.72 ms | 914 |

| Swept shots crossing the 10×10 scene | Tick | Contacts a tick |
|:---|---:|---:|
| none | 532 µs | 122 |
| 1 | 540 µs | 123 |
| 16 | 559 µs | 137 |
| 64 | 614 µs | 182 |

0 allocs/op. The cost follows the population more than the contacts: at one coverage, halving the
box side quadruples the population and roughly quadruples the tick; doubling the coverage at one
size quadruples the contacts and the tick alike. Of the 5×5 tick (the profile): aabbworld's pair
sweep 27% (`visit`, `listItems`, `sort`, `add`) and its solver 34% (`Solve`, `penetration`), gram's
resting pairs (`rest`) 7%, its contacts and resolving 9%.

### Across the seams — `Benchmark_World_Seams`

A world 4096 a side in 16×16 sectors of 256, a camera seeing the west half at L3 and the east
half at L4; 1000 fixed things stand on the seams, 200 of them pieces of 50 handles, the rest 40 a
side (`small`) or every other one 120×20 (`long`); one publish an op, the photographs never
developed, so every publish re-photographs 8 sectors. `-cpu=1`.

| Scene | Time | Allocations |
|:---|---:|---:|
| small | 164 µs | 0 |
| long | 182 µs | 0 |

Against the same scene before the tiers (v0.20, `dcabebe8`): small +5%, long +8%, the cost of
`sector.Grid.Fit` for every long thing and piece (a few integer divisions a tier tried, ~27% of
the long publish); an O(1) `Fit` would take it back.

## Levels — `Benchmark_Sectors_Expanse`

One tick of world, motion and collision at the expanse demo's scale: a 16384×16384 torus, a
hundred thousand boxes 5 a side spread evenly, the world in sectors of 512 at the demo's ladder
(`Scales {0, 0, 0.5, 0, 0, 0}`, a sight of 1000 round a real camera of 1024×768 over the middle: the
16 sectors within the sight at L2, the rest asleep at L6); then the same with the levels switched
off (`SwitchBands`), every box moving and colliding, the camera's view still refreshed.

| Levels | Entities | Tick |
|:---|---:|---:|
| on | 100,000 | 1.52 ms |
| off | 100,000 | 16.0 ms |

With the levels on about 1,500 boxes go every step; the rest lie out of the space at no cost but
the supervisor's pass over the sectors (the observer's level a sector, its hysteresis and
grading, the keen walk); unchanged by v0.19 (−1 to −3%).
Before the ladder (v0.17, bands 750 full and 2000 at a step in four,
anchors as points and no camera view in the bench): 1.86 ms on, 13.6 ms off; the tick with the
levels off carries the camera's view over every awake box now, which the old bench left out:
of the tree's 16 ms the space's index built for the view's query (aabbworld's `Grid.index` and
`Grid.add`) is 31%, absent from the base's profile, and the one allocation a tick is its; the
demo always paid it (its tick fell 285 → 210 µs at the default view, `GRAM_FPS_LOG`).

## Sockets — `Benchmark_Outlines_Sockets`

A step of a world 8192 a side in 64 sectors with 4096 houses standing, each with its outline
and a door (`world.Socket`), a lane before every other; each step one lane is laid before a
door and the lane of the step before lifted.

| Sockets | Step |
|:---|---:|
| 4,096 | 0.25 ms |

The pass walks every socket for the count of its sectors and asks the 128 of the two sectors
changed. Before (2026-12-12, base `2f1c0b0c`: every socket asked as any outline changed, a
kind a name looked up in a map): 4.8 ms.

## Sight — `Benchmark_Vision_Scan`, `Benchmark_Vision_ScanWithOutlines`

One tick of the vision plugin alone over a 4000×4000 world: every observer, on a 120-unit lattice
with a 60° cone of radius 200 facing right, scans the shared space and fills its `Seen`; with
outlines every observer also carries a `SightOutline`, so its view's shape is computed for
drawing. The scan is shared out on the game's pool, every CPU; `serial` is one goroutine. The
benchmarks scan every observer (`WithScanAll()`); a game scans only the observers something reads
(`vision.Watched`), so a scan's share in a game is smaller than its benchmark says.

| Observers | Scan | Scan, serial | With outlines | With outlines, serial |
|---:|---:|---:|---:|---:|
| 100 | 70.1 µs | 89.3 µs | 125 µs | 246 µs |
| 500 | 232 µs | 450 µs | 535 µs | 1.24 ms |

0 allocs/op. On one goroutine about 0.9 µs an observer to know what it sees, 2.5 µs to know the
shape of its view too, both linear in the observers; on eight threads a half. Of the scan (the
profile, 500 observers): aabbworld's walk of the rays 52% — the slabs laid 29%, the cone query
15% — the depths gathered 32% cumulative, and `math.Sincos` 18%, the rays aimed.

### Over a relief — `Benchmark_Vision_Relief`

37 observers on a 192×96 board of rolling hills in relief, a cell 333 m (32 units), each looking
30 cells ahead in a cone of 72° from 9 units up, scanned every step or 15 times a second
(`vision.Plugin.WithFrequency`). The ground reaches the scan three ways: sampled every 50 m or
every cell through a callback a point (`step`), read off the relief's corners inside the scan
(`profile`: the lattice handed to aabbworld's `Cone.Heights`, four rays at a time in the SIMD
build), or handed over ray by ray through the relief's profile (`along`, the path before the
lattice, kept to compare).

| Ground | A tick |
|:--|---:|
| sampled every 50 m | 6.88 ms |
| sampled every cell | 1.39 ms |
| profile | 1.13 ms |
| profile, 15 a second | 441 µs |
| along | 1.71 ms |

0 allocs/op. The profile reads two or three points a cell where a cell's step reads one, and is
exact where a step of a cell misses a crest between its samples. Of the sampled scan (the profile
below): the relief's `GroundAt` 61% under the scanner's `sunkGround`; of the lattice's: aabbworld's
walk (`profileBlock.walkWide` 25%, `lattice.walk` 14%) and the board's cover walked beside it
(`Field.walkSquare` 23%, `covers` 6%). In board/topography nothing reads the walkers' sight, so
they are not scanned at all.

### The views' copy — `Benchmark_Views_Copy` (`plugins/vision`)

One frame's copy of the ground and the cover for the views of the observers (the sight overlay
drawn for a selected unit), published and drawn, over a 192×96 board of 32-px cells
(`go test ./plugins/vision -bench Views_Copy`): warm, a frame in which nothing changed, and with
a cell changed every frame.

| Ground | Warm | A cell changed |
|:---|---:|---:|
| flat | 27 ns | 517 µs |
| relief | 33 ns | 1.07 ms |

The copy is kept until a cell or the relief changes (the `Field`'s `Version` and `Changes`); a
change costs the whole copy, 3 allocations.

## Ground — `Benchmark_Board_GroundAt`

The ground under 64 points a quarter cell apart along a diagonal of a 256×256 board of hills, as
sight samples it along one ray: 2.2 µs the 64 reads, 34 ns a read, 0 allocs/op.

## A sector's ground from its tile — `Benchmark_Ground_Sector`

The densest sector's mesh of the standard scale read from its tile's `ground.bin` (the file read,
its table and the mesh's stream inflated, its columns of differences undone) into the words the
GPU takes: the stretch of Funchal in `roads/site`'s testdata baked by `mosaic.Bake`, 23 584
triangles: 2.9–3.1 ms, 1.8 MB and 329 allocations a read (2026-11-26, idle machine). On the
island's level, baked whole, every sector of every fourth tile read so: half of them in 26 µs (the
sea's, 90 triangles), 90 % in 1.4 ms (10 325 triangles), 99 % in 4.5 ms (36 019), the densest
(111 280 triangles, Funchal) in 13.0 ms; the inflating is most of it.

## Standing — `Benchmark_Board_Altitude`, `Benchmark_Gravity_Standing`

A tick of a 64×64 board of hills with a deck over one row, with walkers standing still at their
heights: the topography's altitude system standing them on the surface under them (altitude), or
gravity standing them as bodies (`gravity.Body`), the board's standing pass and the world's around
them; the `Bands` variants make the deck a railed bridge, a band half a cell wide.

| Walkers | altitude | altitude, over a bridge | under gravity | gravity, over a bridge |
|--:|---:|---:|---:|---:|
| 100 | 43.4 µs | 45.6 µs | 45.6 µs | 47.6 µs |
| 1,000 | 412 µs | 419 µs | 415 µs | 418 µs |

Measured anew at `feat/pace` (2026-10-28, the median of 6). 0 allocs/op (2 B/op the buffers'
growth). A band costs nothing a step: the decks over a point are read only in a cell a band lies
over or reaches into. Gravity's own pass costs what the altitude system's does — one surface read
a body — and a body standing still skips the rest. Since v0.6.0 a walker's share of its top
speed is the game's mobility over the rise to the cell ahead (`cell.Mobility`, the default
hiking function's `exp`; `Map.Rise` between the two cells' middles) where it was a slope read at
a point under a factor of 1: against v0.6.0 alternately (the lower of 6 at the default
benchtime) the four scenes cost +9…+10% at 1,000 walkers (altitude 367 → 404 µs), within
noise at 100 — the strategy's price, 40 ns a walker a step. At `fix/stall-pace` (v0.7.1,
2026-10-28) the pass reads `unit.At.Next` to price the slope of the step the unit is led into
(`At` 8 → 16 B): against v0.7.0 alternately (the lower of 6 at `BENCHTIME=200x`, plain and
`-cpu=1` alike) +1.5…+2.3% at 1,000 walkers standing, within noise at 100.

`Benchmark_Board_AltitudeHex` is the same over a 64×64 hex board, cells 16 from middle to
corner: 53 µs at 100 walkers, 468 µs at 1,000, 0 allocs/op. Its ground at the cells' corners
(v0.15.0, six triangles a cell) costs what the level a cell before it did: within ±1.5% of
v0.14.0 alternately (`feat/hex-corners`, 2026-10-31, two rounds a side), the square board's
within ±1.7%.

## Terrain — `Benchmark_Board_Terrain`

One tick of world, collision, board and vision over an 80×80 board of 16-unit cells, a quarter of
it rough — forest veiling sight by 0.6 and solid, opaque rock, cell by cell in turn — laid out as
one square block or scattered at random; 200 walkers bounce about, each looking ahead with a 60°
cone of radius 200, every one scanned (`WithScanAll()`). With felling, one forest cell a tick is
cut down, as a woodcutter would.

| Rough ground | Tick |
|:--|---:|
| one block | 3.74 ms |
| scattered | 3.73 ms |
| scattered, one cell felled a tick | 3.74 ms |

0 allocs/op. Almost all of the tick is the sight, and a scattered layout costs what a compact one
does: collision and sight read the cells in place, and cutting a tree costs a write.

## Behaviour — `Benchmark_Plans_Tick`, `Benchmark_Rules_Moving`, `Benchmark_Effects_Tick`

One tick of the world with its units behaving, through ceremony and its goke binding. The units
stand still on a lattice; a sixteenth of them are told a pulse (a fact) every tick and carry it
eight, so plans begin and end as facts come and go. `Benchmark_Plans_Tick`: every unit on a plan
of two loops, one idling until a pulse comes afresh, one begun by the pulse when a word of it
holds, putting an effect on and waiting a step. `Benchmark_Rules_Moving`: every unit playing a
role of two rules of `motion.Moving`, one holding an effect while a word of the moment holds, one
putting another on by chance while under it. `Benchmark_Effects_Tick`: every unit under an
effect lasting three steps with a `Grant` and an `Alter`, cast again by a plan as it ends, so a
third of them begin or end a step.

| Scene | Tick | Allocations |
|:---|---:|---:|
| Plans, 1,000 units | 200 µs (±25%) | 480 |
| Plans, 5,000 units | 877 µs | 2,048 |
| Rules, 1,000 units | 245 µs | 0 |
| Rules, 5,000 units | 1.15 ms | 0 |
| Effects, 1,000 units | 346 µs | 500 |
| Effects, 5,000 units | 2.02 ms | 2,500 |

The allocations are the pulse driver's: adding and removing a component moves the entity between
archetypes (see Markers). A rule's tick allocates nothing of its own; the engine's reads go
through the arrays goke's cursor hands out per chunk, and a fact written is staged once in goke's
command buffer. Of the effects' tick (the profile): the effect system's step 54% cumulative (its
`begin` 11%, `end` 6%), the plans' tick 22%, map lookups 12%.

## Markers — `Benchmark_Marker_*`

What it costs to mark an entity for a while — put a state on it, take it off — three ways, on
10,000 entities of a collider's row (`Base`, `Appearance`, `Collider`, `Physics`, a tag family):

- **one** — a marker component put on and taken off entity by entity (`AddOne`, `RemoveCompOne`):
  the entity moves to another archetype, its whole row copied, both ways;
- **batch** — the same, chunk by chunk through goke's editors;
- **flag** — a bit of a tag family the entity carries for good, set and cleared: a write in place.

`Benchmark_Marker_Toggle` marks a share of the entities on one tick and unmarks them on the next;
the op is the two ticks. `Benchmark_Marker_Tick` is those two ticks with nothing marked — the
system still walking every entity — and `Benchmark_Marker_Find` counts the marked: by the
archetype, visiting the marked alone, or by the bit, visiting every entity of the family.

| Marked | one | batch | flag |
|---:|---:|---:|---:|
| 1% (100) | 43.3 µs | 54.7 µs | 19.5 µs |
| 10% (1,000) | 279 µs | 339 µs | 21.9 µs |
| 100% (10,000) | 4.48 ms | 2.15 ms | 43.9 µs |
| none (`Tick`) | 13.8 µs | | |

| Finding the marked | by the archetype | by the bit |
|---:|---:|---:|
| 1% | 39 ns | 7.1 µs |
| 10% | 181 ns | 7.8 µs |
| 100% | 1.6 µs | 14.7 µs |

A marker put on and taken off costs about 110–270 ns an entity; a bit, a nanosecond or two once
the walk over the family (the two ticks' 14 µs) is paid. Finding the marked by the bit costs
about a nanosecond for every entity of the family, where the archetype visits the marked alone. So
a state that comes and goes often — more than about 50 entities a tick in 10,000, or read by a
pass that walks those entities anyway — is cheaper as a bit of a family carried for good; a state
that lasts, on few entities, which a pass wants alone, is cheaper as a component of its own. That
is the rule of gram's markers (`comp.Marks`, described in `entity/tag`): effects' `Idle`,
navigation's `Entered`, collision's hit.

## Navigation — `Benchmark_Navigation_Tick`, `Benchmark_Navigation_Path`

One tick of the world, motion, board and navigation with N walkers under orders on a 64×64 board
of 16-px cells. The walkers stand on the left half; "open" sends each to the cell mirroring its
own on the right half, nothing in the way but each other; "crowded" sends them all through a
wall's one-cell gap to one cell behind it, where they press, step aside and plan again. Every 300
ticks the orders turn them round, so the tick measured holds the orders' routing amortised; the
crowd replans every tick it is blocked.

| Scene | Walkers | Tick | Allocations |
|:---|---:|---:|---:|
| open | 100 | 357 µs | 1 |
| open | 1,000 | 2.81 ms | 15 / 20 KB |
| crowded | 100 | 503 µs | 1 |
| crowded | 1,000 | 7.66 ms | 2 / 28 KB |
| grouped | 1,000 | 9.7 ms (`-cpu=1`) | 2 |
| column | 1,000 | 2.8 ms (`-cpu=1`) | 0 |
| abstract | 1,000 | 0.63 ms | 12 |

`abstract` (v0.20.0) is the open scene in a world cut into sectors and observed by no camera, so
it ticks at L4 (`Unobserved`, at full pace: the paces count from the finest level seen): every
walker walks its refined route of cells in the far mode, out of the occupancy, the queue, the
field and the collision, at the pace the planner's prices give each step. Against v0.19.1
alternately (2 rounds × `-count=1`, `BENCHTIME=1s`): the older rungs within +2% (open 1,000
+1.9%, crowded 100 +2.1% of the median: the level read a chunk, the aim and the inherit checks a
unit), `Collision_Tick` within +1.7%, `Board_Altitude` within +1.6%, `World_Tick` +2.5%,
`Effects_Tick` within noise. The straight legs from entrance to entrance (hpastar's
`Search.Abstract`) measured 0.93 ms on this rung before the user had the unit walk the road
instead; the far mode along the refined route is cheaper still, the routing expanding a third of
the nodes (the answers kept).

`column` (v0.10.0) is the grouped scene sent by one `March` in a closed column (`ColumnOf(1,
true, 1)`): the formation laid out every tick off the party's field, every walker paced behind
the one ahead, the head waiting on the widest gap. At `feat/column` against v0.9.0 alternately
(the lower of 6 at `BENCHTIME=200x`, plain and `-cpu=1`; the base with its own bench file, four
rungs): the column's tick 2.84 ms plain and 2.77 ms at `-cpu=1`, 0 allocations an op, against
the same tree's `grouped` 4.78 and 8.17 ms: the crowd paced behind its head presses the wall's
gap less than a free crowd, so it searches round its learned cells less (not profiled); the
older rungs within noise (−1.0…+3.4% min, the +3.4% of open 1,000 plain reading −1.0% at
`-cpu=1`; the lay-out costs a formation member a seek, a key, a level, a few field lookups and
one sort a formation, and an order without a formation one byte compare). `Routing_Group`
unchanged (+0.0% and −1.1% min, `-cpu=1`, the lower of 6 at `-benchtime=10x`).

At `feat/passage` (v0.11.0, 2026-10-29: the board's passage counters, navigation's caches keyed
by them, the counters) against v0.10.0 alternately (`GOWORK=off`, 200x, 3 rounds × 2, plain and
`-cpu=1`; the routing and pathfind benchmarks by hand at 10x): nothing the stage does moves a
rung by 3% of its median; the hashing of a cell's passage shows in the profiles only while a
benchmark lays its board (10–30 ms), never in a timed path; `Routing_Path` +2.1% of the median
over 30 samples a side (on the tree's side in every run, under the bar), `Routing_Group`,
`PathFinder_*` and the 1,000-walker rungs within noise. Three traps the measurement found, now
in the gram-perf skill: a rung of 2–60 µs at 200x lasts ~10 ms and says only noise (at
`BENCHTIME=1s` every one within −3.5…+1%); the base runs first and its first round falls in
the CPU's boost window, 10–20% faster than any later sample (swapping the sides flips the
sign); transparent huge pages (`[always]` here) lay the memory out bimodally
(`Routing_Routes/workers=1` 230–245 against 257–277 ms on both sides; `crowded,100` at 2000x
+28% with them, −0.2% with `GODEBUG=disablethp=1`).

`grouped` (v0.9.0) is the crowded scene with every walker selected and sent by one MoveTo: a
party, so its routes come off one field; on v0.8.0 the same bench is a search a route. Against
v0.8.0 alternately at `feat/field` (`-cpu=1`, the lower of 6 at `BENCHTIME=200x`, the base with
the branch's bench files): `grouped` +3.9% (the fields' bookkeeping and the walks' last legs,
where the jam itself searches round the cells its units learned by striking as before: over 200
ticks 3,615 such searches against the base's 3,613, 15 walks), the four older rungs within
noise (+0.2…+1.7% min; a party counted every Update by a map over the living orders had cost
them +2% before `MoveOrder.Party`), `Navigation_Path` within noise.

Measured anew at `feat/pace` (2026-10-28, astar v1.2.0, the median of 5). Against v0.6.0 with
astar v1.1.3, alternately at `BENCHTIME=200x` (the lower of three rounds): crowded 1,000 8.83 →
7.93 ms (−10%), crowded 100 −11%, open 100 −8%, open 1,000 within noise — astar's states in
arrays by an integer id and the planner's share of a cell on the level kept across searches
(`flatStep`, by the board's version), where the open tick of a thousand is the traffic along the
routes. Of the crowded tick (the profile at v0.6.0): the routing's A* three quarters (astar's
solver, the finder's `leveledFrom` 53%, its `price` 13%) and the board's cell lookups under it
(`dxdy` 9%, `NeighborCost` 7%, `Distance` 7%); in the open the A* two fifths, the traffic moving
the units along their routes the rest. At `fix/stall-pace` (v0.7.1, 2026-10-28) the traffic
reads an optional `steering.Pace` column for the keepings' lawful headway and writes
`unit.At.Next` a tick: against v0.7.0 alternately (the lower of 6 at `BENCHTIME=200x`, plain and
`-cpu=1`) every rung within ±1.5%, `Benchmark_Navigation_Path` too. At `feat/trail` (v0.8.0,
2026-10-28) the traffic gathers two more columns a body, copies the order's `Way`, bears every
touch and renews the trails: against v0.7.1 alternately (the lower of 6 at `BENCHTIME=200x`,
`-cpu=1` and plain) every rung within ±2% (open 1,000 +0.7…+1.9% min); the bench's walkers
trail nobody (each its own MoveTo), so the trailing's cost is the plateau probe's to show. On
the way there a `Way` worked out a body a tick (CellCenter, unwrap, hypot) cost open 1,000 +3%
and was replaced by the order's, written as the traffic drives; `InTheWay` asking `Ahead` of
strangers cost the crowded tick +28% through the jam's dynamics (strangers no longer veering),
not code, and was kept to groupmates.

`Benchmark_Navigation_Path` is one route across a 200×200 board of rocks and walls planned a
tick: the walker sent to the far corner and the next tick to the other. The routing keeps its
answers, so after the first two ticks every route is a kept answer: 564 µs a tick, 4 allocations.
The A* itself is `Benchmark_Routing_Path`.

### The routing alone — `Benchmark_Routing_Path`, `Benchmark_Routing_Routes` (`plugins/navigation`)

The same board laid through the board and navigation plugins: every iteration each unit asks for
its route anew, nothing kept between two, and only the routing's work is timed
(`go test ./plugins/navigation -bench Routing`). `Routing_Path` is the A* of one route across the
board, a unit in the north-west corner to the far corner and then to the south-west one;
`Routing_Routes` is 32 routes at once, units on the west edge each to the east edge, answered by
the plugin's routers on one goroutine or on the pool of every CPU, 4 routers; `Routing_Group`
(v0.9.0) the same 32 units sent to one goal by one MoveTo: a party, so one field of the way to
the goal filled by the first router and 32 routes walked off it (on `main` before v0.9.0 the
same bench is 32 searches).

| Benchmark | Routes | A tick | Allocations |
|:---|---:|---:|---:|
| `Routing_Path` | 1 | 13.2 ms | 0 |
| `Routing_Routes/workers=1` | 32 | 189 ms | 10 |
| `Routing_Routes/workers=all` | 32 | 64.7 ms | 0 |
| `Routing_Group/workers=1` | 32, one goal | 57.7 ms | 6 |
| `Routing_Group/workers=all` | 32, one goal | 57.1 ms | 6 |

At `feat/hpa` (v0.12.0, 2026-10-29: long routes climbed over astar v1.3.0's hierarchy; one run a
side against v0.11.0, `-cpu=1`, `-benchtime=5x`, the user's rule since then): `Routing_Path`
12.25 → 3.88 ms (−68%), the new `Routing_Long` (one unit asking chunk by chunk to its goal across
the board) 27.5 → 6.0 ms (−78%; 3.4 climbs and 1 search an op against 4.4 searches),
`Routing_Group` +0.2% (one thread) and −1.7% (the pool) once the field's fill had its own loop
again (`stepsInto` a neighbour had cost the fill +5–17%); each op's `Touch(0)` rebuilds two
clusters and scans the cells' passage. `PathFinder_Hierarchy/rebuild/relief`: 3.0 ms for two
clusters, one build tick. On astar v1.3.0's one `Solver` API (`h/api`, one run a side against
`feat/hpa`) every regime within noise (−2.5…+2.5%); `Routing_Long` at 5x shows +184 KB an op,
the routers' A* dictionaries astar now makes at a `Search`'s first search rather than as it is
made, and none an op once warm on either side (40x, 400x).

`Routing_Group` at `feat/field` (2026-10-28, `-cpu=1`, the lower of 6 at `-benchtime=10x`)
against v0.8.0 alternately: 347 → 57.7 ms on one goroutine (−83%) and 356 → 57.1 on the pool
(−84%; the fill is one router's work, the walks are microseconds, so the pool gains nothing
here where it gave 32 searches 3×; 6 allocations an op as `Routing_Routes`, a field filled
again taking the place the last one held); `Routing_Path` +0.1% and `Routing_Routes` +1…+2.5% (min;
within noise, the medians of that run drifted up to +13% under a rising load). Under the
field: `BenchmarkPathFinder_Field/{map,relief}`, one fill of the 128×128 board from its far
corner (every cell settled), 19.6 ms over the seed and 31.2 ms over the rolling hills (the
medians of 6), about three times one `PathFinder_Terrain` search of the same board (6.5 and
11.5 ms), as a Dijkstra with no heuristic over the whole board should; `PathFinder_Terrain`
itself within noise after the `step` factoring (−2.3…+1.8%).

Measured anew at `feat/pace` (2026-10-28, astar v1.2.0, the median of 5); against v0.6.0 with
astar v1.1.3, alternately (the lower of three rounds), `Routing_Path` −4%, `Routing_Routes` −17%
on one goroutine and −14% on the pool. On the pool the 4 routers plan 32 routes 2.9 times as fast
as one goroutine. Under the A*: `BenchmarkPathFinder_Terrain` (`plugins/navigation/internal/
pathfind`), one route corner to corner over a 128×128 board with a quarter of its cells walls,
4.6–4.9 ms reading the cells with 0 allocations (4.8–5.0 ms and 4,392 allocations through a
map; −20…−22% against v0.6.0, `-cpu=1` the same); its `relief` rung, the same board over rolling
hills with the default hiking function asked for every step (the heights by ordinal, as a relief
keeps them; 2026-10-28, new), about 9 ms (two sets of 5: medians 9.03 and 9.37 ms; 5,080
allocations, the map's reads): the strategy's price a step, nearly as much again as the search
itself. `BenchmarkGrids_Neighbours`
(`plugins/board/internal/grids`), every cell's neighbours on a 200×200 grid, the walk over the
directions (`Toward`) 1.64 ms on a square grid, 1.66 ms on a torus and 1.28 ms on a hex grid with
0 allocations, against a list 2.33, 2.41 and 2.17 ms with 40,000.

## Shots — `Benchmark_Bullet_Flight`

One tick of the bullet, world, motion and collision plugins on a 1024-px square with shots fired
every tick from the left edge, each a second in the air (400 units at 400 a second), straight or
thrown and coming down at its range, where it is despawned; "in flight" is how many are in the
air at the end.

| Shots a tick | In flight | Tick, straight | Tick, thrown | Allocations |
|---:|---:|---:|---:|---:|
| 1 | 61 | 16.6 µs (±26%) | 15.7 µs | 2 |
| 5 | 305 | 54.0 µs | 54.4 µs | 6 |
| 20 | 1,220 | 277 µs | 279 µs | 21 |

About 0.2 µs a shot a tick, thrown as cheap as straight; the allocations grow with the spawns a
tick, not with the shots in the air.

## Climate — `Benchmark_Climate_Step`

One step of the climate over a world as big as Madeira's (6528×3392) with heights, its sky's air
masses out to the horizon: carried by the wind; patchy, the horizon's lanes each their own;
settling over the world as a weather set now is forced; settling all over without wind (still).

| Regime | Step | Allocations |
|:---|---:|---:|
| wind | 5.1 µs | 4 / 1.0 KB |
| patchy | 5.3 µs | 4 / 1.0 KB |
| forced | 77.5 µs (±14%) | 5 / 1.2 KB |
| still | 121 µs | 6 / 1.1 KB |

## Text and a frame with UI — `Benchmark_Text_Panel`, `Benchmark_Frame_UI`

Frames drawn into a 1280×720 screen on a headless GPU (`gputest.Need`; skipped without one,
`GRAM_GPU=software` for the rasteriser), submitted and not waited for: the CPU's side of a frame.
`Benchmark_Text_Panel` is a panel of 20 lines of text changing every frame, as a telemetry
panel's; `Benchmark_Frame_UI` the world of 5,000 boxes shown through a `ui.Image` of a feed over
the whole screen, the same panel and a button over it.

| Frame | Time | Allocations |
|:---|---:|---:|
| the text panel | 244 µs (±11%) | 371 / 16 KB |
| the world, the panel and a button | 477 µs | 567 / 25 KB |

Of the panel (the profile): the glyph pieces (`DrawPieces`, the device's `gather`) 37%, the calls
into Vulkan (`runtime.cgocall` under goffi) 29%, the font's glyph index 6%; of the frame with UI
the entity renderer's compose 28% beside them. The allocations are the `fmt` of the 20 lines and
gogpu's: its Vulkan HAL boxes every `vkCmd*` argument for the FFI call, about 36 a draw.

## The island's frame — `Benchmark_Frame_Topography`

The island (96×64 cells of 32: a sea lying `Under` it, earth, sand and rock blending, and the
brooks, streams and rivers `water.Drain` works out of its heights laid across it as curving ways)
drawn through the composer on a headless GPU into a 2560×1440 screen and read back every frame,
so the GPU is waited for; "readback" alone is the wait's cost, taken off in the last column. In
isometry and perspective; under a distant sun with the ground's shade baked (lit); without the
water's shine (no water layer); at 0.7 of the pixels straight into a screen of that size (its
readback smaller too); cut into sectors of 256 every one drawn at one level of detail, L2 to L5
(`lod`, v0.18); in layers (the whole frame at 0.5 of the pixels, the central
60% at 0.75, the central 35% at all of them) inset or footed; and through a feed at 0.7 of the
pixels scaled up to the screen; in layers and through the feed the figures at the ground's
resolution or at every pixel (sharp).

The sheet's photo mesh (`iso,level=4,sheet`) since `f/photos` (2026-11-07) lays quads of at most
8 texels a side and reads a cached top a corner: +0.34 ms here (12.9 → 13.2 ms; the bench stands
four lone lanterns in every other sector, each raising a quad's margin round it) while Madeira's
start view, forests in nearly every sector, goes from 38 to 123–135 FPS (`main` 106–111;
windowed, `GRAM_VSYNC=off`).

| Frame | Time | Less the readback |
|:---|---:|---:|
| readback alone | 9.25 ms | |
| isometric | 16.5 ms | 7.3 ms |
| perspective | 20.6 ms | 11.3 ms |
| isometric, lit | 17.7 ms | 8.4 ms |
| isometric, no water layer | 16.0 ms | 6.7 ms |
| isometric at 0.7 of the pixels (1792×1008) | 8.4 ms | ~3.8 ms |
| isometric, every sector at L2 (full) | 15.3 ms | 6.1 ms |
| isometric, every sector at L3 (no shore nor running water) | 13.5 ms | 4.2 ms |
| isometric, every sector at L4 (coarse lattice, still water, the albedo at half; v0.20) | 12.0 ms | 2.7 ms |
| isometric, every sector at L4, the sheets of what stands in half of the sectors (v0.20) | +1.3–1.9 ms over L4 | |
| isometric, every sector at L5 (every fourth corner, the albedo at a quarter; v0.20) | 9.0 ms, −5% against v0.19 | ~0 |
| isometric in layers | 13.9 ms | 4.7 ms |
| perspective in layers, inset | 15.0 ms | 5.7 ms |
| perspective in layers, footed | 14.5 ms | 5.3 ms |
| isometric in layers, the figures sharp | 16.2 ms | 7.0 ms |
| perspective in layers, footed, the figures sharp | 17.2 ms | 7.9 ms |
| isometric at 0.7 through a feed | 12.9 ms | 3.7 ms |
| isometric at 0.7 through a feed, the figures sharp | 15.2 ms | 5.9 ms |
| perspective at 0.7 through a feed | 15.3 ms | 6.1 ms |
| perspective at 0.7 through a feed, the figures sharp | 17.4 ms | 8.2 ms |

What it says: the frame is bound by the pixels — 0.7 of them costs half, the layers (0.52 of the
pixels drawn) a third less than the whole; the figures at every pixel over a coarse ground cost
2–2.3 ms, the pass over the ground at the screen's size; each level of the ground saves 1.5–2.7
ms of the frame, the sheet at L5 nearly the whole ground's pass (v0.18); the figures' colour
summed into the ground (v0.19) cost the sheet ~0.3 ms and went with v0.20; the albedo at half at
L4 and the lattice of every fourth corner with the albedo at a quarter at L5 take −1.7% and
−4.9% off those rungs; the sheets of what stands drawn as relief over half the sectors cost
1.3–1.9 ms a frame, nearly all of it the raised domes' walls rasterised (a quarter of the 1440p
screen for a few thousand pixels of lanterns; a fragment shader that only discards costs the
same), the photographs themselves settled after setup; the baked shade costs nothing measurable
here. The CPU is busy a fifth of the frame (the profile), the
readback's copy and the Vulkan calls, and waits the rest.

**The water alive at every level short of the sheet** (2026-11-16; the base and the tree
alternately, two rounds of two): the sea's waves, the surf and the rivers running drawn at L3
and L4 too, where L3 dropped the shore and the running water and L4 showed a level mirror, and
the sea over ground lower than its level a surface of its own.

| Rung | `main` | The tree | Change |
|:---|---:|---:|---:|
| readback alone | 7.86 ms | 8.01 ms | +1.9% |
| isometric | 17.2 ms | 17.4 ms | +1.3% |
| isometric, no water layer | 16.2 ms | 16.5 ms | +1.9% |
| isometric, every sector at L2 | 17.1 ms | 17.4 ms | +2.1% |
| isometric, every sector at L3 | 15.1 ms | 16.6 ms | +10.0% |
| isometric, every sector at L4 | 13.7 ms | 15.0 ms | +9.3% |
| isometric, every sector at L4, the sheets | 15.2 ms | 16.4 ms | +7.7% |
| isometric, every sector at L5 | 10.8 ms | 11.1 ms | +1.9% |
| isometric in layers | 13.7 ms | 14.0 ms | +2.5% |
| perspective | 20.3 ms | 21.0 ms | +3.4% |

What it says: the far levels pay for the water they now show, 1.3–1.5 ms a frame of a screen
half sea, a river-rich island's running water more than half of it at L4; the rest moved with
the round (the readback's +1.9%). The rung without water is the detector of the shader's shape:
the same tree with the shore read for every pixel of water, not under a condition of its own,
drew `isometric` and `no water layer` 24% slower, on every pixel of the ground, and a read of
the flow and the mouths for every pixel of the sea took L4 to +11.5%.

## The flat board's frame — `Benchmark_Frame_Flat`

A flat board of 96×64 cells 32 wide (grass, sand round lakes of water, roads every 12 cells both
ways, the grid over them) drawn through the board's own renderer on a headless GPU into a
2560×1440 screen and read back every frame, after a first frame that builds the shaders: from
above, from above with a cell changed every frame, and isometric.

| Frame | Time | Allocations |
|:---|---:|---:|
| from above | 13.9 ms | 542 |
| from above, a cell changed every frame | 14.2 ms | 906 / 81 KB |
| isometric | 13.9 ms | 553 |

With the readback (~9.3 ms) taken off a frame is 4.6–4.9 ms; a changed cell writes its block of
the tiles' map and its neighbours', not the board.

### The painter's bake — `Benchmark_Painter_Bake` (`plugins/topography/internal/painter`)

The island painted anew on the GPU and waited for: whole, a Style changed every time, and round a
cell changed every time.

| Bake | Time | Allocations |
|:---|---:|---:|
| whole | 18.1 ms | 3,272 |
| round a cell | 4.5 ms | 4,671 |

Since v0.20 every bake also shrinks the albedo to a half and a quarter (`DrawImage` at 0.5, the
changed cells' rectangles after a partial one): whole +0.1…2%, round a cell +4…6% of the median.

### The shade's tiles — `Benchmark_Bake_Tile`, `Benchmark_Light_Publish`

The ground's shade baked anew in one tile of 256 pixels a side as the set of 2000 posts standing
within it changes, over level ground 1024 a side under a sun 45° high, waited for; and the light
published over a world of 800 sectors where 30 000 entities stand with their shadows Baked and
nothing changed since the last publish (the blocks gathered into their sectors' sets and summed).

| Benchmark | Time | Allocations |
|:---|---:|---:|
| Bake_Tile | 4.3–4.8 ms | 613 / 27 KB |
| Light_Publish | 0.61 ms | 0 |

The tile is the GPU's: the CPU is busy ~15% of it, a frame baking nothing costs 0.20 ms, and the
blocks' shader stretches every post's quad down to the lowest ground. The publish is the walk
(~0.25 ms), the sector of each block (~0.18 ms, two divisions) and the hash (~0.15 ms).

### The composer's share — `Benchmark_Composer_Render` (`render/internal/compose`)

The composer's own share of handing a frame the size of the island's to the GPU, the draw
stubbed: each run of pieces copied into the call's buffer and indexed.

| Pieces | Time | Calls |
|---:|---:|---:|
| 18,120 | 353 µs | 241 |
| 72,480 | 1.82 ms | 961 |

0 allocs/op.

## Where the time goes — CPU profiles

`go test -c -o bench.test ./bench`, then `bench.test -test.run xxx -test.bench <name>
-test.benchtime=3s -test.cpuprofile p.out` and `go tool pprof -top bench.test p.out`, one run each
at `c1f2d419`, 2026-10-27; the share is of the samples, "cum" where a function's callees count
with it. A scene that evolves (the crowd, the expanse) measures lower here than at the default
`-benchtime`.

- `World_Tick/entities=5000` (38 µs): `moveSystem.Update` 86% cum — aabbworld's `TranslateRun`
  37% cum (26% flat), `clampStep` 13%, `plane.inside` 11%, `Position.MaxStep` 9%,
  `Velocity.Delta` 3%; goke's chunk walk under 10%.
- `Collision_Tick/rect=5,fill=20%` (2.8 ms): the pair sweep's `visit` 27% cum (16% flat;
  `listItems` 10%, `sort` 5%, `add` 4%), the solver's `Solve` 34% cum (`penetration` 10%,
  `AABB.Penetration` 4%), gram's `rest` 7% cum, `contact` 5%, `resolve` 4%.
- `Sectors_Expanse/banded` (1.5 ms): the collision's `still` 32% flat (the boxes at rest walked),
  its `mark` 41% cum; the pair sweep (`visit`, `listItems`, `sort`, `add`) 26%; the sectors'
  update 8%; motion's `Update` 6%.
- `Vision_Scan/observers=500` (226 µs, on every CPU): aabbworld's `walk` 52% cum — the slabs laid
  29% (`lay`), the cone query 15% (`walkConeWide`, `newConeQuery`), `castFlat` 11%, the depths
  gathered 32% cum; `math.Sincos` 18% flat, the rays aimed.
- `Vision_Relief/step=50m` (6.9 ms): `castElevated` 99% cum, of it the relief's `GroundAt` 61%
  (`index` 9%, `corner` 12%, `drawnAt` 7%) under the scanner's `sunkGround` 73%, `ray.ground` 7%.
- `Vision_Relief/profile,15Hz` (446 µs): aabbworld's `walk` 92% cum — the lattice's
  `profileBlock.walkWide` 25% and `lattice.walk` 14%, `ray.ground` 13%; the board's cover walked
  beside it, `Field.walkSquare` 23% and `covers` 6%, the grid's `Fold` 5%.
- `World_Publish/5000 of 5000` (60 µs): `renderer.publish` 97% cum (67% flat), `progress` 12%,
  the views' `Contains` 5%, the records' slice grown 5%.
- `World_Draw/5000 of 5000` (430 µs): `renderer.Compose` 28% flat; the look's `Flat.Sprite` 55%
  cum (`lay` 39%, `VisitWrapImages` 31%, `Sprites.Rect` 16%, `piece` 6%); `Frame.Lifted` 10% cum,
  `Frame.At` 7%; map lookups 10%.
- `Navigation_Tick/open,1000` (3.1 ms): the traffic's `head` 40% cum, astar's solver 39% cum
  under the routing (`leveledFrom` 29%); the board's `Kind`, `dxdy` and `Deck` a few percent
  each; ceremony's `Instant.Fire` 5%.
- `Navigation_Tick/crowded,1000` (8.8 ms): astar's solver 75% cum, `leveledFrom` 53%, the
  `price` 13%, `groundOf` 8%; the grid's `dxdy` 9%, `NeighborCost` 7%, `Distance` 7%; astar's
  dictionary 7%.
- `Effects_Tick/entities=5000` (2.0 ms): the effect system's `step` 54% cum (`begin` 11%, `end`
  6%), the plans' tick 22% cum, map lookups 12%, `memmove` 5%.
- `Text_Panel` (236 µs): `Font.Draw` 52% cum — `DrawPieces` 37% (`gather` 16%, `appendVertex`
  7%), the glyphs 6%, the font's index 6%; `runtime.cgocall` 29%, Vulkan through goffi.
- `Frame_UI` (441 µs): `renderer.Compose` 28% cum (the look's `Sprite` 14%, `lay` 9%);
  `Font.Draw` 26% cum; `runtime.cgocall` 23%; `DrawPieces` 18%.
- `Frame_Topography/iso` (16.4 ms): the CPU busy 19% of the time — the readback's copy
  (`memmove`, 71% of the samples) and the Vulkan calls (15%) — and waiting the rest.

What they say: the world tick is the moving (aabbworld's `TranslateRun`, the step's clamp), not
the iteration; the collision tick is aabbworld's sweep and solver, gram's resting pairs a tenth;
a world in bands pays most for the boxes at rest being walked; the flat sight is aabbworld's
slabs and cone query, a fifth of it aiming the rays; the sight over a relief is the ground under
the rays — through a callback the relief's reads, off the lattice the walk and the cover beside
it; the entity renderer is the look assembling the sprite instances, three fifths; the navigation
tick is the A* and the board's cell lookups under it; text is half the GPU calls and half the
glyph pieces; the island's frame is the GPU's, the CPU waiting. No profile has the garbage
collector in its first thirty lines.

## The demos — the garbage collector and the frames

board/topography and board/flat, measured here and in the sections after, are the relief and the
flat demo of [gram-madeira-square](https://github.com/kjkrol/gram-madeira-square) since v0.22.0:
the same probes run them from there (`PROBE_DEMOS`).

Every demo in a copy with a probe (`gram-probe`'s `run_demo.sh`, no tempo change, `PROBE_SEED=7`),
at `c1f2d419` on 2026-10-28, the machine above (Intel UHD 620, Vulkan, KDE on Wayland, the
screen 1920×1080 at 60 Hz): 60 s fullscreen with vsync on, the compositor pacing the frames at
60 FPS, `GODEBUG=gctrace=1 GRAM_FPS_LOG=1`, for the collector and a frame's costs at that pace;
then 35 s in the demo's own window with `GRAM_VSYNC=off` for the frame rate and the costs alone;
the medians of the per-second lines after 8 s of warm-up. navigation/square has its four player
units sent together to the bridge's foot at the tenth and seventieth second and west at the
fortieth; motion/bullet's soldier fires a round every 20 ticks and a grenade every 90 from the
second second; the rest run as they start. "tick" is a frame's simulation: at 60 FPS a 120-TPS
demo (motion/collision) runs two steps in it. "moved" is the share of the entities whose box
changed between two ticks, sampled every second. Fullscreen because a window behind the
desktop's active one, or any window once the screen saver is up, is paced at 20 FPS by the
compositor with vsync on, a frame then holding up to five steps. "Drawing" is the CPU readying a
frame for the GPU, the engine's `Draw`: every source's Compose and the recording of the commands
it sends; the GPU draws every pixel, and the time it takes falls in "presenting".

| Demo | GC cycles | Live heap, peak | Tick | Drawing | Presenting | Moved |
|:---|---:|---:|---:|---:|---:|---:|
| board/topography | 0.27/s | 75 MB, 269 MB | 1.18 ms | 2.49 ms | 0.66 ms | 6% of 122 |
| look/light | 0.26/s | 23 MB, 87 MB | 0.13 ms | 0.49 ms | 0.24 ms | 50% of 6 |
| navigation/square | 0.16/s | 25 MB, 60 MB | 0.14 ms | 0.29 ms | 0.20 ms | 38% of 8 |
| motion/bullet | 0.15/s | 23 MB, 65 MB | 0.14 ms | 0.26 ms | 0.20 ms | 57% of 7 |
| motion/expanse | 0.19/s | 50 MB, 290 MB | 3.02 ms | 1.30 ms | 1.18 ms | 5.3% of 100,000 |
| motion/collision | 0.21/s | 43 MB, 87 MB | 14.3 ms | 1.16 ms | 0.32 ms | 100% of 10,485 |
| look/animation | 0.19/s | 23 MB, 60 MB | 0.15 ms | 0.36 ms | 0.22 ms | 40% of 5 |
| rules/dialog | 0.16/s | 22 MB, 61 MB | 0.13 ms | 0.29 ms | 0.21 ms | 0% of 3 |

With vsync off, in the demo's own window, the frame rate and a frame's costs (the tick is then
spread over many frames):

| Demo | Window | FPS | Tick | Drawing | Presenting |
|:---|:---|---:|---:|---:|---:|
| board/topography | 1024×768 | 142 | 0.47 ms | 2.01 ms | 0.80 ms |
| look/light | 768×512 | 626 | 0.06 ms | 0.87 ms | 0.33 ms |
| navigation/square | 768×512 | 708 | 0.03 ms | 0.26 ms | 0.18 ms |
| motion/bullet | 768×512 | 1,163 | 0.03 ms | 0.16 ms | 0.15 ms |
| motion/expanse | 1024×768 | 786 | 0.31 ms | 0.56 ms | 0.30 ms |
| motion/collision | 1024×1024 | 173 | 5.14 ms | 1.49 ms | 0.59 ms |
| look/animation | 768×512 | 1,090 | 0.04 ms | 0.25 ms | 0.16 ms |
| rules/dialog | 768×480 | 1,208 | 0.02 ms | 0.17 ms | 0.15 ms |

**Madeira with its buildings and its water** (2026-11-16; a copy of `main` and the tree with a
probe stilling the adapter, alternately, 32 s a run with `GRAM_VSYNC=off`, the medians after
12 s): the settlements' 4300 buildings solids at every distance, the sea over its bed, and
the water the board lacked till then, too wide for its sheet.

| View | `main` | The tree |
|:---|---:|---:|
| the start, 1024×768 | 161 FPS | 128 FPS |
| the start, full screen 1920×1080 | 90 FPS | 75 FPS |
| the sea south of Funchal filling the start's frame, 1024×768 | 170 FPS | 133 FPS |
| Funchal near (L2), 1024×768 | 148 FPS, drawing 5.0 ms | 139 FPS, drawing 2.7 ms |

At the start a frame's presenting goes from 4.0 to about 5.3 ms: the ground's path under the
water 0.5 ms, the sea's surface 0.4 ms, the buildings 0.3 ms (each switched off in turn). Near,
the buildings as instances halve the CPU's readying of the frame for what were two sprites a
house.

**Houses a unit walks into** (2026-11-19; a copy of `main` and the tree with a probe stilling the
adapter, alternately, 25 s a run with `GRAM_VSYNC=off`, the medians after 12 s): the buildings
near drawn among the figures, sharp at every shown pixel where they were drawn at the ground's
resolution, giving way to the uncovered; the buildings demo's houses with doors and rooms, its
hero walked into the cottage. Madeira in a window of 1024 by 768, the buildings demo of 1024 by
640; two rounds where two numbers stand.

| View | `main` | The tree |
|:---|---:|---:|
| Madeira, the start | 110.5 and 105.7 FPS | 106.9 and 105.1 FPS |
| Funchal near (L2, 23 sectors) | 82.6 and 80.9 FPS | 81.4 and 81.1 FPS |
| board/buildings, the start, readying | 304.1, 295.1 FPS; 0.53 ms | 286.3, 279.1 FPS; 0.62 ms |
| board/buildings, the hero before the cottage | | 281.1 and 273.2 FPS |
| board/buildings, the hero in it, the house bared | | 307.5 and 293.0 FPS |

Funchal's houses drawn sharp near cost nothing measurable (0.6 % over the two rounds, the
machine drifting 5 % between them). The buildings demo's rooms take the CPU 0.09 ms more a
frame to ready (their insides kept on the GPU, laid anew only as a lamp changes), the rest of
its 6 % the GPU's: the houses near drawn at every pixel, the rooms seen through their windows.
The frame with the hero inside, his light worked out at the pixel under the house's shelter
and the house bared, is no dearer. The world's own drawing (`Benchmark_World_Draw`, the full
level) readies a figure some 2 ns slower, 1.3 to 2.5 %, the shelter it may stand under carried
in its light; its publishing is unchanged. The standing pass (`Benchmark_Board_Altitude`, a board
without rooms) went 5 to 11 % slower as a floor grew by its room's fields (`cell.Built` 144 bytes
to 192, copied out at every read), and is 2 to 4 % faster than `main` with the floor's fields
laid widest first (`cell.Floor` 48 bytes, `Built` 168) and the cells read in place where a step
reads them; the navigation's tick within its noise.

What they say: the collector runs once every four to seven seconds in every demo and gctrace's
cumulative CPU share stays at 0%; at 60 FPS no demo's frame is bound by it, nor by anything but
the simulation of motion/collision (two steps of 10,485 boxes a frame, some 7 ms a step with the
rules and the light's patches) and the ticks of motion/expanse (3 ms, its bands) and
board/topography (1.2 ms). The moved shares are the number behind any change tracking per chunk:
the board demos move 5% of their entities a tick, the expanse 5% of its hundred thousand (the
bands), the motion demos all of them.

## The island demo's picture

board/topography at 1920×1080 with `GRAM_VSYNC=off`, the tactical picture set through the carrier
at the second second (`probes/picture`: whole at a resolution, or in the preset's layers — the
whole frame at 0.6 of the pixels, the middle 60% at 0.8, the inner 35% at all of them, 0.52 of
the frame drawn — both still, the figures at every pixel) and Tab a tick later for the
perspective; in a window of the screen's size and fullscreen; the medians of 27 s after 8 of
warm-up, 2026-10-28:

| Picture | In a window | Fullscreen |
|:---|---:|---:|
| isometric, all the pixels | 66 FPS | 57 FPS |
| isometric, the preset's layers | 81 FPS | 70 FPS |
| isometric, 0.72 of the pixels | 91 FPS | 79 FPS |
| perspective, all the pixels | 66 FPS | 57 FPS |
| perspective, the preset's layers, footed | 84 FPS | 74 FPS |
| perspective, 0.72 of the pixels | 90 FPS | 80 FPS |
| as it starts: the adapter following a budget of 60 FPS, in layers | 61 FPS | 56 FPS |

What it says: the picture is bound by the pixels — 0.72 of them gives a third more frames, the
layers a quarter more, the perspective costs what the isometry does — and the adapter rests just
under its budget (the band 0.92–0.98 of 60 FPS), the drawing 2.5 ms a frame in layers against
1.5 whole. Fullscreen costs a sixth on this desktop, the compositor's fullscreen path on the same
GPU.

## The forests in view — the cutout pass and the sheets' walls

board/topography in the perspective over Madeira's densest forest (a probe centring the camera
on it at the second second, looking from 1100 units south and 220 up at its middle: billboards
near, the sheets far), `GRAM_VSYNC=off`, the medians of 14–24 s after 10 of warm-up, the tree
before each change and the tree with it alternately, 2026-11-09:

| Change | 1024×768 | 1920×1080 |
|:---|---:|---:|
| the cutout pass (`render.Cutout`): before → with | 154/176 → 154/179 FPS | 95/96 → 96/96 FPS |
| far trees as points for a camera with an eye (no sheet, no walls): the sheet with walls → points | 163/181 → 213/201 FPS, presenting 2.0/1.7 → 0.9 ms | 104 → 107 FPS |
| tried and dropped the same day: the sheet's walls down its sides, one colour a wall | 221 → 192 FPS, presenting 0.8 → 1.6 ms | 93/95 → 93/95 FPS |
| … the walls cut into the trees along the edge, up to 8 texels a point | 156/143 → 128/131 FPS, presenting +1.5 ms | — |
| … the walls for the pitched orthographic too: the demo's start view | 155/151 → 122/118 FPS, presenting +1.8 ms | — |

What it says: the cutout pass changes no frame time here — the billboards already wrote the
depth and cut at half their alpha, so what it brings is the order's independence and a unit
hidden under a crown in relief. A camera with an eye drawing what stands far off as points in
place of the sheet (some 30 000 instances over Madeira, one Point call each in Compose) is
cheaper than the sheet it replaces, whose raised quads and walls were the GPU's cost; the walls,
tried three ways, were dropped for the picture as much as the cost. The pictures with and without
the cutout pass agree pixel for pixel below the telemetry panel.

## The sectors off the picture

board/topography swept by a probe: the picture stilled, six stops round Madeira every 2.5 s,
each centred on and zoomed in by 4 then out, in the perspective (Tab at the second second) and
from above, 1024×768, `GRAM_VSYNC=off`, the medians of a minute after 12 s of warm-up and the
worst second, the tree before the change (v0.20.0) and with it, 2026-11-09:

| Sweep | Fine sectors held, shown | Entities | FPS median, worst | Tick median, worst |
|:---|---:|---:|---:|---:|
| perspective, before | 146–201, 0–24 | 18 000–26 800 | 179, 116 | 4.7 ms, 8.3 ms |
| perspective, with | 20–55 | 5 000–13 600 | 218, 144 | 3.4 ms, 5.8 ms |
| from above, before | 562–723, 30–33 | 29 000–31 600 | 130, 89 | 7.3 ms, 10.9 ms |
| from above, with | 96 | 5 800–15 400 | 182, 145 | 4.3 ms, 6.2 ms |

What it says: the levels were held from the scale shown and the distance alone, so a camera held
a disc of fine sectors round its viewpoint where it showed a wedge, or a strip of the whole island
from above, and every forest in them unfolded; what a tree costs a frame (the publish walking the
fixed things under the sheets, the hierarchy rebuilt as the passability changes, the tick itself)
is paid by the trees held, not the trees shown. A sector off the picture is now Strategic or
coarser, but for the nine round the viewpoint; a ring of sectors graded a level finer round the
picture remains, and the hysteresis' half sector.

## The shadows' reach, the standers and the hierarchy kept

The same sweep of Madeira (the probe above), the tree with the sectors off the picture (`40dbc7ba`)
against the tree with each change, 2026-11-10, medians of 50 s after 10 s and the worst second.

**The shadows' reach.** The light frozen at 18:30 (the sun 3° high): before, the bake of a tile
of the shade drew every tree of the island, each as a quad from its top to the map's lowest
ground, and the run ended in 30 s with `vkQueueSubmit failed: -4` (the device lost); with every
shadow reaching at most `render.ShadowReach` heights and the block's quad ending at the ground:

| Sweep, 18:30 | FPS median, worst | Tick median | Presenting |
|:---|---:|---:|---:|
| perspective, before | 42 and 32, 0.2–0.7 (crashed at 30 s) | 5.4–5.7 ms | 10.7–20.6 ms |
| perspective, with | 190 and 187, 57–128 | 4.1 ms | 1.0 ms |

At noon the two trees run alike (194 against 205 FPS, the tick 4.2 against 4.0 ms). The tile
bake (`Benchmark_Bake_Tile`, 2000 posts 10–20 high on level ground 1024 a side, 256 px):

| Tile | Before | With |
|:---|---:|---:|
| noon, the sun 45° high | 4.4–4.5 ms | 4.6–4.7 ms |
| sunset, the sun 3° high | 22.8 ms | 9.7 ms |

**The standers.** At noon, with what stands for good kept between frames in the world and the
light:

| Sweep, noon | FPS median | Tick median | Light_Publish, nothing changed |
|:---|---:|---:|---:|
| perspective, before | 194 and 206 | 3.9–4.2 ms | 0.59 ms |
| perspective, with | 227 and 212 | 3.1–3.4 ms | 2.8 µs |
| from above, before | 183 | 4.6 ms | |
| from above, with | 204 | 2.9 ms | |

**The hierarchy kept.** The same sweep, the probe's cache folder empty (`XDG_CACHE_HOME`) for the
first run and holding the two domains' files for the second:

| Run | The first far route climbed | Clusters built | Files | Loaded in |
|:---|---:|---:|---:|---:|
| the first, building | tick ~1400 (23 s of game) | 1712 over 38 s | 16.4 MB and 6.0 MB written | |
| the next, loading | tick 2 | 0 | | 204 ms and 170 ms |

The load is the file read and decoded and every cluster's cells fingerprinted (205 000 cells, by
hand, not reflection: 480 ms before); hpastar's own `Save`/`Load` of a 1024² map are 64 and
75–86 ms (its `BENCHMARKS.md`, v1.6.0).

## Four levels a cell (2026-11-11, `feat/underground`, base `9450d4b3` v0.21.0)

A cell's levels went from two (the ground, a deck) to four (the ground and three storeys), every
node dictionary of the navigation twice as long. Base and tree alternately, three rounds, medians,
`-cpu 1`, this machine (±2.6 % a pair on `PathFinder_Terrain`, ±1.6 % on `Navigation_Tick`):

| Benchmark | base | tree | |
|---|---|---|---|
| `Navigation_Tick/open,entities=1000` | 2.40 ms | 2.38 ms | −0.7 % |
| `Navigation_Tick/crowded,entities=1000` | 7.79 ms | 7.88 ms | +1.3 % |
| `Navigation_Tick/grouped,entities=1000` | 9.75 ms | 10.10 ms | +3.6 % |
| `Navigation_Tick/column,entities=1000` | 2.54 ms | 2.47 ms | −2.6 % |
| `Navigation_Tick/abstract,entities=1000` | 752 µs | 756 µs | +0.5 % |
| `PathFinder_Terrain/map` | 4.92 ms | 5.00 ms | +1.6 % |
| `PathFinder_Terrain/levels` | 6.21 ms | 6.43 ms | +3.5 % |
| `PathFinder_Field/map` | 15.8 ms | 16.9 ms | +6.6 % |
| `PathFinder_Field/relief` | 25.8 ms | 26.4 ms | +2.3 % |
| `PathFinder_Hierarchy/build/map` | 61.0 ms | 63.5 ms | +4.1 % |
| `PathFinder_Hierarchy/find/map` | 616 µs | 636 µs | +3.3 % |
| `Board_Terrain/rough=compact` | 5.42 ms | 5.45 ms | +0.6 % |
| `World_Frame/5000 of 5000 in view` | 524 µs | 507 µs | −3.1 % |

What it took to get there, each found by the profile of `Navigation_Tick/open`: the first cut
read a cell's storeys by three calls, each a lookup of what is built on the cell (+10 % on the
tick; one call a cell now, none on a board without storeys, `BoardRead.Storeyed`); the floors
kept in the per-node read made it bigger to clear (+3–5 % on a search; kept apart by ordinal);
a field's storey nodes cleared every fill (the fill +5 %; cleared after a fill reached one). The
grounds' slots lie before the storeys' (`slotOf`); with a cell's levels side by side nothing
measurable changed either way. What is left on the field's fill is its steps asking the slot of
a level. The hierarchy rows are from the first round of three, before those fixes.

## The bodies in view (2026-11-18, `feat/solid-trees`, base `c674cbb8`)

gram-madeira-square's relief demo over Madeira's densest forest (a probe centring the camera on
cell 240, 146 at 0.9 px a world unit, some 4 500 trees in a window of 1024×768), the light frozen
at noon, the clouds' shade off, the adapter still (the picture, the level shift and the bodies'
reach as the probe sets them), `GRAM_VSYNC=off`, on the Intel UHD 620; the medians of 14 s after
10 of warm-up, each run begun with the package under 60 °C, `main` with its drawn trees and the
tree with every tree a body alternately, two or three runs a side:

| View | Window | `main` | Cards (the reach close) | Whole (the reach L2 or L3) |
|:---|:---|---:|---:|---:|
| the tactical view | 1024×768 | 136–145 FPS | 131–140 | 94–95 |
| | 1920×1080 | 50–53 | 49–51 | 37 |
| | full screen, 2560×1440 | 29 | 28 | 21 |
| zoomed in to 3 px a unit, the close scale | 1024×768 | 179 | | 130 |
| | 1920×1080 | 77 | | 53 |
| an eye among the trees, 40 over the ground | 1024×768 | 138 | | 94 |
| | 1920×1080 | 60 | | 43 |
| behind a walker at the forest's edge (V) | 1024×768 | 115 | | 107 |
| | 1920×1080 | 50–51 | | 46–47 |

The last three rows draw whole what the close scale holds and cards beyond, as a game does with
the reach drawn in.

What it says: a card costs 3 % of the frames, each pair of runs the same way (136 → 131 twice
at 1024×768, 53 → 51 and 52 → 51 at 1920×1080; the first run after the machine has stood idle is
some 6 % faster, whichever tree it is), and it is the composing of its instance:
the tree's own renderer drawing the same trees as plain sprites runs with `main` (51, 51 and 51
against 53, 51 and 51 at 1920×1080, the cards 50, 49 and 50), the card's light in the pixel and
its picture's margin within a frame a second of each other. The side of a card picked by an arc
tangent took 0.21 ms of a frame at 1024×768 more (46 ns a tree by the profile, 13 ns by the
angle in eighths it is picked by now). A body whole costs the GPU's pixels, 27 to 34 % of the
frames wherever bodies fill the picture, at any zoom (presenting 2.6 → 6.4 ms in the tactical
view at 1024×768, 13.0 → 20.6 ms at 1920×1080, 9.9 → 15.5 ms zoomed in, 10.4 → 16.0 ms from the
eye among the trees): a forest covers the screen whatever the scale, a tree larger as there are
fewer.

**The frame budget.** The same view at 1920×1080 with the adapter following a budget of 45 FPS,
between the cards' rate and the whole bodies', the reach starting at L3: drawn in to the close
scale in 4 to 6 s. Let out again by every finer step the budget tried, it was whole for 2 to 3 s
every 32 s, 48 → 37 FPS each time, and the picture's resolution, which returns after the levers,
never had its turn; a try that costs the budget now waits a minute, twice as long after each
(`world.BodiesLever`): one try at 8 s, none in the 220 s after, the room going to the middle
layer's resolution (43–44 FPS, inside the budget's band). Under vsync a window behind the active
one is paced at 20 FPS by this desktop and the adapter steps everything to its floor, on `main`
alike: an adapter is watched unpaced, its budget set between the rates.

**The bodies' WGSL in every shader.** The world registers the WGSL of the bodies' shapes with
`render`, so every shader built carries it, 350 lines: the demo's 56 shaders compile cold in
243–246 ms for 226–229 (the stage readied in 1.14 s for 1.11–1.12 s, the cache 5.7 MB for 5.0),
start warm as before and draw a frame as fast (cards at 1024×768, the two interleaved: past
the first run of a series, which a cool machine speeds whichever it is, 126 and 124 FPS against
125, 124 and 123).

## What gives way (2026-11-18, `feat/solid-trees`)

`examples/board/forest-army` zoomed in to L2 on its red army standing in the forest, seen from
above in a window of 1280×800, `GRAM_VSYNC=off`, on the Intel UHD 620; the medians of 19 s
after 8 of warm-up, the tree with its crowns giving way to the soldiers uncovered
(`render.Sprites.GiveWay`, `Uncover`) against the commit before with the world's canopies (the
crown over a soldier's middle found by a query of the space and drawn whole at three quarters),
alternately:

| Scene | Before | Giving way | Canopies closed |
|:---|---:|---:|---:|
| the demo's forest, sparse | 291–293 FPS | 282–284 | |
| 1 334 crowns over the whole picture, 12 soldiers under them | 237–251 | 225–236 | 236–239 |

The pass of the uncovered is two render passes more a frame, some 0.1 ms here, and a piece
giving way reads one depth a pixel within the rectangle the uncovered lie in, 0.15–0.25 ms
where crowns fill the picture and the soldiers stand all over it (the same scene with nothing
read: 245–248 FPS for 253). It is asked for only in a frame holding both something uncovered
and something giving way: with the canopies closed or with no unit in sight, a frame costs
what it did.

In relief, gram-madeira-square's demo with a band of thirty standing in the island's densest
forest (a probe keeping the camera over them at cell 240, 146, a window of 1024×768, the light
frozen at noon, the adapter still, `GRAM_VSYNC=off`; the medians of 23 s after 10 of warm-up),
the forest's canopies open against closed, alternately:

| View | Canopies closed | Open |
|:---|---:|---:|
| 0.9 px a world unit, the trees as cards | 121–127 FPS | 121–134 |
| 0.9 px, the trees whole | 86 | 85 |
| 2.5 px, over the band | 114 | 113–114 |

The trees before the soldiers open round them for nothing a measurement tells: thirty discs
and a rectangle the size of the band.

## The ground demo's roads as bands (2026-12-14, `feat/roads-afar`)

`examples/look/ground`, eight kilometres a side, its roads laid as bands against the same level
laid as points of the board (the manifest's `mosaic` section left out), a window of 1280×800
before a virtual compositor, unpaced, `GOMAXPROCS=6`, each view two runs of 10 s, the two trees
alternately; medians of the frames a second. The bake is `-bake` into an empty cache.

| | points | bands |
|---|---|---|
| The level's bake | 30 s, 9.8 MB | 26–40 s, 9.9 MB |
| 8 px a unit (L2) | 284, 299 | 281, 297 |
| 4 px (L3) | 410, 410 | 402, 402 |
| 1 px (L4) | 325, 324 | 302, 302 |
| 0.3 px (L5, the ground from afar) | 206, 206 | 212, 213 |

Bands cost the strategic scale's ground 7%: the L4 meshes carry the roads' own triangles where
the points' carried the cells' colours. A road built or razed is baked beside the game: the
ground of a window of the bake (2 km a side with its reach) is stood the first time a road
reaches it, 2.4–2.7 s each, up to four where a road lies by a corner, and kept; after that a
road's ground is baked in about 0.3 s and its lines from afar told in 0.3 s for eight tiles of
the overview (a road of 3.8 km razed). The demo holds 190 MB at rest and 320 MB with the windows
that road reaches stood, 520 MB at the most while they are.

## Models in view (2026-12-15, `feat/models`)

`examples/look/models`: thirteen models made in Blender, 26 to 780 triangles each (a crate 36,
a hero 360, a pine 292, an oak 780), 60 things about a yard and 578 trees in five woods; a
window of 1024×640 before a virtual compositor, unpaced, the level shift stilled, each view two
runs of 18 s, alternately; medians of the frames a second, Intel UHD 620.

| | the models whole | as cards (the bodies drawn in two levels) |
|---|---|---|
| 4 px a unit (L2), the yard | 79, 79 | 114, 114 |
| 1.6 px (L3), every wood in view | 53, 53 | 118, 118 |

A model whole is its triangles drawn once an entity, each pixel lit, shaded and tested for what
gives way; a card is two triangles of its photograph. The woods whole are some 350 000
triangles a frame and half the frame rate of their cards, which is what the bodies' feature
yields to the frame budget (`world.BodiesFeature`, two levels) and the settings screen sets.
The demos drawing bodies (look/light, board/buildings, board/roads, board/streets,
board/forest-army, navigation/square and hex) show the same pictures as before, pixel by
pixel, the photograph's shader split in two files.

**A mesh that moves** (2026-12-15, `feat/model-animations`): a vertex nine words in place of
seven, one hanging on joints put by its pose's rows in the vertex stage, a walker 360
triangles on six joints. `main` and the tree alternately, 35 s a run, the bodies held whole
(their following of the frame budget stilled, which else trims them to the budget's 60), the
medians past the first ten seconds:

| | `main` | the tree |
|---|---|---|
| 6 px a unit, a wood in view | 58, 54 | 57, 55 |
| 3 px a unit, thirty villagers walking round the hero | 57, 57 | 54, 56 |

The wood, where the wider vertex is paid for every tree in view, shows no difference. The
villagers' two pairs both fall on the tree's side by less than two runs of one tree differ by
(4 FPS over the wood); the tree's demo also runs the rules that have a walker stand and look
about. The seven other demos drawing bodies show the same pictures as before, pixel by pixel.

**Leaves on the trees** (2026-12-16, `feat/model-materials`): the demo's oaks and pines in
sprays of leaves cut out of pictures, a wood in view at 6 px a unit, the stage before and the
tree alternately: 44 before, 49 and 48 in leaves, an oak of 892 triangles on 800 points and a
pine of 362 on 332. What a model costs a frame goes with its points more than its triangles:
a crown shaded smooth and painted as a dome from one picture shares its points between its
faces, and the same leaves on faces of their own points cost a fifth of the frames.

**A model's coarser mesh** (2026-12-15, `feat/model-coarse`): at L3 a model stands whole in
its mesh folded to within a shown pixel of where L3 is nearest (`model.Mesh.Coarser`). What
it is worth is what there is to fold. A trial first, the wood at 1.6 px a unit, every other
triangle left out (a picture with holes, for the numbers alone) or made of one point:

| the wood at L3, the bodies whole | FPS |
|---|---|
| every triangle | 43, 42 |
| every other of one point: half the pixels | 48, 47 |
| every other left out: half the pixels, half the triangles | 56, 55 |
| the cards | 90, 90 |

So half the triangles at the same pixels are about 3 ms of the 23.5 ms frame, the rest of
what the bodies cost over their cards their pixels. The demo's own models are sparse already
(an oak 780 triangles to 750, a pine 292 to 160, the hero 360 to 284): the wood stays at 43,
44 with the coarser meshes. A model of many faces is where they pay: a fountain of 6 704
triangles stands in 778, and with thirty-six of them in the picture at 2.2 px a unit, the
tree and a copy of it folding nothing, alternately:

| thirty-six fountains at L3 | FPS |
|---|---|
| in their own meshes | 45, 43 |
| in their coarser meshes | 56, 52 |

A level goes coarser only under 0.9 of its threshold (`lod.Hysteresis`): with L3 from 2.5 px
a unit, a camera drawn out to 2.4 still shows L2.

**A patch in its caster's outline** (2026-12-15, `feat/model-outline`): from L3 a body's patch
of a shadow has the shape of its outline seen from above in place of its box's rectangle
(`render.Frame.CastOver`). The same wood at 1.6 px a unit, some 580 trees each casting one,
the tree and a copy of the stage before, alternately:

| the wood at L3 | patches of the boxes | patches of the outlines |
|---|---|---|
| the bodies whole | 42, 39 | 40, 40 |
| the cards | 84, 80 | 85, 76 |

Nothing to tell apart. The first cut worked the eight sides out at every pixel and took the
bodies whole to 25 and the cards to 37: the sides are worked out a cast, in the vertex stage.

**A model's surface** (2026-12-16, `feat/model-materials`): a vertex ten words in place of
nine, and a pixel of a model whole asked how the screen runs over it, its gleam worked out, its
surface's and its glow's images read where its file has them. The tree and a copy of the stage
before, alternately, 30 s a run, the medians past the first ten seconds:

| | the stage before | the tree |
|---|---|---|
| 6 px a unit, a wood in view | 56, 56 | 55, 56 |
| 4 px a unit, the yard: the well, the fountain, the lanterns | 60, 60 | 60, 60 |

Nothing to tell apart; the yard stands at the frame budget's 60 in both.

## The ground's grain (2026-12-20, `feat/ground-grain`, base `4e344974` v0.34.0)

gram-madeira-square's relief (base: its v0.6.0 over v0.34.0; tree: its photographs in two
tiers over this branch), full screen at 1920×1200 before a virtual compositor, unpaced, the
adapters stilled and the grain held on whatever the budget (`world.FollowBudget`,
`world.Coarsen`), the hero on grass; two rounds of 50 s a view, base and tree alternately, the
medians of the seconds after the fifteenth. Intel UHD 620. This machine falls now and then into
a state with its CPU capped (a tick of 14 ms for 9.5), which hides what the GPU adds: only pairs
in one state are compared, by their frame and by "presenting" (the wait on the GPU).

| | base | tree | |
|---|---|---|---|
| ridden behind (L1, 43 px a unit) | 44.0 FPS, presenting 13.3 ms | 36.8 FPS, 17.9 ms | +4.5 ms |
| ridden inside | presenting 13.7 ms | presenting 16.0 ms | +2.3 ms |
| the start view (L5) | 52.3, 50.9 | 52.8, 50.9 | none |

Nearly all of it is the close tier, and not its pixels: compiled out of the close scale's
shader, the rest costs some 1 ms behind. The grain yields to the frame budget, so on this
machine a game that does not hold it loses the close tier first.

## What they say

- **A tick is the plugins' RunPlan and nothing else.** The engine adds no work of its own per
  entity; what a Stage pays is the sum of the plugins it runs, in the order it runs them.
- **The world tick is the moving.** 5,000 entities moved and read in place by the space in 36 µs,
  the query walk under it 12 µs; it allocates nothing.
- **Collisions cost by population.** At the demo's default scale (8,388 boxes of 5×5) a tick is
  2.7 ms, well inside the 8.3 ms of a 120 TPS step; the crowd that halves the demo's TPS is the
  40% coverage one, where contacts dominate.
- **A view is a set, not a list.** The publishing walks the world once a frame and writes what
  some camera sees; the drawing pays the boxes in view, about 85 ns each, and a view of the whole
  world skips the query. The same shape serves a view per player or per remote client.
- **Sight is the space's.** 500 flat observers scanned in 232 µs on every CPU; 37 over a relief
  at 15 a second in 0.44 ms; a game scans only the observers something reads.
- **The terrain lives in the ECS at no cost.** A ground read is 34 ns; a scattered forest costs
  what a compact one does, and cutting a tree costs a write.
- **Rules allocate nothing; markers move archetypes.** 5,000 units on plans tick in 0.9 ms,
  under effects in 2 ms; what allocates is a component put on and taken off, which a bit of a
  family avoids.
- **Navigation is the A*.** 1,000 walkers in the open 3 ms a tick, through one gap 10.5 ms, the
  routing answering questions asked before from memory and planning on the pool.
- **A frame is the GPU's.** The island at 1440p is 7.3 ms past the readback in isometry, 4.7 ms
  in layers; the CPU's side of a frame with text and UI stays under a millisecond.
- **Zero allocations once warm** in the world, collision, sight, terrain, standing and rules
  ticks; a navigation tick a few; a frame with text a few hundred, gogpu's.

## How to benchmark

```bash
make bench        # the whole suite once, with allocations
make bench-save   # 5 repeats, the raw output under bench_results/ (ignored by git)
python3 .claude/skills/gram-probe/medians.py bench_results/<file>.txt   # the medians
```

A profile beside a benchmark, for where a tick goes rather than how long it takes:

```bash
go test ./bench -run xxx -bench 'Benchmark_World_Tick/entities=5000' -benchtime=3s \
  -cpuprofile p.out -o bench.test && go tool pprof -top -nodecount=30 bench.test p.out
```

The benchmarks link gogpu but open no window; in CI they run under `xvfb-run` like the tests. To
judge a change on this or any drifting machine, keep a copy of the baseline tree in the
scratchpad (never a stash or a checkout of the working tree) and run the two alternately, on an
idle machine, the same build both sides (`GOEXPERIMENT=simd` or none); `measure.sh` and
`compare.py` in `.claude/skills/gram-perf` do it and print the min and the median a benchmark
with the change in percent:

```bash
.claude/skills/gram-perf/measure.sh <out dir> '<bench regex>' <base dir> <tree dir> 1 1
```

A gain is taken when it is at least 3% in the regime it aims at, the two sides' runs do not
overlap and no regime loses; fewer allocations at a time not worse is a gain too. The demos'
frames and their collector are measured as the `gram-probe` skill says ("Measuring a demo's
frames and its garbage collector": `run_demo.sh`, `fpsstats.sh`, `gcstats.sh`).
