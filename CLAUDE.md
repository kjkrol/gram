# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## What this is

**gram** (module `github.com/kjkrol/gram`) is a public, modular Go game engine library: a
user-implemented `game.Game` — a named collection of `game.Stage`s, each with its own lifecycle
(`Init`/`Spawn` or `Loaded`/`Update`) and its own `game.Scene`s (`Stack`/`Composition`, the sole
entry point for input) — is driven by a `gram.Engine` that wraps
[goke](https://github.com/kjkrol/goke) (a type-safe, archetype-based ECS) in a window's loop — a
tick and a picture a frame — drawing everything on the GPU through WebGPU
([gogpu](https://github.com/gogpu/gogpu), pure Go over Vulkan). Everything beyond the tick loop is
a `plugin.Plugin`, made by the game's arena over the Stage's world and used by the Stage in the
order made (`stage.New(name).World(cfg).Plugins(a.makePlugins)`).

How entities behave — rules, plans, effects, roles, commands, facts — is the library
[ceremony](https://github.com/kjkrol/ceremony) (`github.com/kjkrol/ceremony`; locally
`/home/karol/CODE/ceremony`, joined to gram by `/home/karol/CODE/go.work` with goke at
`/home/karol/CODE/goke`), which gram uses through its binding over goke, `ceremony/goke`
(imported as `cgoke` wherever the ECS is imported too). gram's plugins perceive (moments, facts,
words, knobs) and carry commands out; the world keeps the registers and runs the binding's
systems. The grammar is documented there (`ceremony/CLAUDE.md`, `ceremony/doc/ceremony.md`),
never repeated here. Nothing that smells of the game goes into ceremony (an "obrzęd": prescribed
steps with roles — `command.Issuer`, never a player; no sprite, cell or unit).

The extension contract — `game.Game`/`Stage`/`Scene`/`Stack`/`Composition`/`Initializer`/
`Runtime`/`Persistence` and `plugin.Plugin`/`Installer`/`Serializable`/`PostLoader` — lives in the
public root packages `game` and `plugin` for godoc; only orchestration (`Engine`) lives in
`internal/engine`, re-exported by root `gram` as `Engine`/`Props`/`NewEngine`.

**Read the skill for the layer before working in it** (`.claude/skills`, loaded by their
descriptions): `gram-plugin` (how a plugin is built and written: the contract, the registers,
the delivery of rules, the store behind ceremony's contract, roles, `world.Self`, tags, kinds, a
plugin's package layout), `gram-plugins` (the reference of the built-in plugins, one entry each),
`gram-render` (the Composer, Direct, atlases and looks), `gram-game` (a game and a demo: Stage,
sections, arena, scene, ui, players, persistence), `gram-probe` (a demo driven headless tick by
tick), `gram-perf` (the index of performance, in Polish: where the numbers are, measuring a
change: the protocol and its scripts, the traps) with its specific skills `gram-perf-tick`,
`gram-perf-picture`, `gram-perf-navigation` and `gram-perf-sight` (each: what that
layer's optimisations rest on, its traps, what was tried and dropped), `gram-pr` (a PR readied for
review: the squash message, the PR's body, the squash), `goke` (the ECS: model, queries,
release flow, `scripts/api.sh`), `ceremony` (the language and its pitfalls). aabbworld's kernels
have their own `simd` skill (`/home/karol/CODE/aabbworld/.claude/skills/simd/SKILL.md`) and
hpastar its `hpastar` skill (`/home/karol/CODE/hpastar/.claude/skills/hpastar/SKILL.md`), each
loaded by a session in that repo and read by path from here.

## Commands

```bash
go build ./... && go vet ./... && gofmt -l . && go test ./...   # standard verification sequence
go test ./plugins/world/... -run TestName -v                     # a single test
make demo-start-minimal                                         # the README example
make demo-start-scenes                                          # a menu Stage and a game Stage
make demo-start-split-screen                                    # two players at one keyboard, each a block and a camera of its own; a minimap
make demo-look-animation                                        # a gallery of animations from sheets: walking, braking, bored, pulling, a lever swinging
make demo-look-material                                         # a ward's material pulsing, embers drawn out of their state circling it; G calms, F douses
make demo-look-sky                                              # a sky of the game's own over a valley: its vault, a big orange moon by day, made-up stars
make demo-look-light                                            # a flat board under a sun of the game's own circling in a day: a tower's shadow baked, walkers' patches, the hero's silhouette (WSAD), a lantern lighting the night, lava taking no shade
make demo-look-models                                           # a meadow of models made in Blender and read from glTF files: a hero on WSAD and villagers walking on their skeletons, a wave (G), a mill's sails turning, a gate swinging (E), lanterns, a well of stones under a normal map, a fountain with a ball of bronze gleaming, carts resting on their wheels as the meadow slopes, their shafts let down, rolling where they are sent, crates stopping the hero by their outlines, bushes cut out of a picture, a wood of oaks and pines; whole in relief near, photographs of themselves beyond; V rides the hero
make demo-look-fields                                          # a valley of kinds of ground in photographs: a meadow, fields, sand, a road, rock and a wood's floor, from above in tiles laid with no repeat, ridden (V) close round the hero's feet
make demo-look-ground                                           # hills and roads over 8 km of a ground laid as a mosaic, baked into its level's tiles first (make level-look-ground) and drawn by the board and the topography: ribbons as on a map far off, lanes, kerbs and pavements drawn in, the board's cells on F10; roads of three ranks built (Shift+R, 1-3 the kind) and razed (Shift+X), seen from afar as the level's are
make demo-rules-effect                                          # an ice witch: frost and frozen as effects; J hastens the selected
make demo-rules-mechanisms                                      # a lever, a plate and a switch driving trapdoors and a gate; one hero on WSAD, the lever pulled by touch (Space)
make demo-rules-dialog                                          # conversations from YAML: the miller and the smith
make demo-rules-vision                                          # sight, avoidance and a hunter
make demo-rules-guard                                           # guards on a plan: patrol, step aside, rest, run to the gate while the alarm (A) is on
make demo-board-atlas                                           # a small flat board from the game's own atlas, the water a material
make demo-board-mine                                            # a mine in a hillock: a timbered shaft from its mouth at the hill's foot down into a cave under the plain; a miner on WSAD, V rides him through it
make demo-board-roads                                           # two villages either side of a river: roads laid with Shift+R, planned, priced and built; an old tunnel under the hill, Shift+T digs another; I brings the winter
make demo-board-streets-square                                  # a flat board of squares from above, its roads a network of lines drawn as bands over the tiles: a street, a road, a track, a crossing, a roundabout, a footway, a square, a car park, a zebra; walkers sent along them; roads and what is walked built (Shift+R, 1-8 the kind; a square and a car park corner by corner, a zebra by a click on a road) and razed (Shift+X)
make demo-board-streets-hex                                     # the same on a board of hexes
make demo-board-streets                                         # rolling ground laid as a mosaic, baked first (make level-board-streets): six kinds of road lying on it as bands of their own, a bridge over a valley on piers and between parapets of models, a tunnel through a hill, roundabouts, a fork, hairpins, a street under a bridge, a footway, steps, a square, a car park, crossings; walkers selected and sent; roads and what is walked built (Shift+R, 1-0 the kind, its ends clicked, then the points it bends through, OK; a square and a car park corner by corner, a crossing by a click on a road) and razed (Shift+X), a bridge (Shift+B) and a tunnel (Shift+T) laid the same from the ground to the ground, the ground baked anew under them and walked along; houses of the level's map on a street's pavement, their doors opening inward, a barn, a house on a slope and a shed, walked into by their doors and round their walls; a cabin, a farmhouse of two storeys and a tower up steps on the hill's flank, models made in Blender, each room a cell of the level, walked into, through their doorways and up their stairs; a wood felled where a road is built through it, a road through a building refused, the ground before every door on F10
make demo-board-buildings                                       # a village street on a slope: buildings as solids of a map's lines, whole and lit at dusk near, bodies alone far off; a mill, a well and a fountain standing as models, cabins of one model each washed a colour of its own, some up a bank by steps straight out, along the wall or round a turn; tenements on outlines of any corners, their walls bays of models set along them; a house of two rooms, a farmhouse and a tower of two storeys of models, their stairs straight and winding, railed; a hut askew, two to a cell and a house of flats, two flights over a landing in its stair hall, their rooms hung on the lattice, villagers sent in by a click; a hero on WSAD walks in by a door and up the stairs, the house giving way over his room and storey, the sun falling in by the windows; V rides him into a house
make demo-board-forest-army                                     # a forest and two armies folded far off and unfolded near: trees, soldiers, a battle either way
make demo-navigation-square                                     # units sent round a wall, over a river by a bridge a wagon is too wide for; walls cut sight, forests dim it, a hawk flies over
make demo-navigation-hex                                        # the same on a hex board
make demo-navigation-spawn                                      # walkers spawned under the cursor (N) hold their cells, the cells held shown
make demo-motion-collision                                      # thousands of bouncing boxes of many kinds, a flash on every hit
make demo-motion-expanse                                        # a hundred thousand boxes on a torus of ~98 km, alive within the sight round the camera
make demo-motion-bullet                                         # a soldier on WSAD shoots rounds (Space) and throws grenades (Shift held, the longer the further)
make demo-motion-platformer                                     # a hero in a side view under gravity: A/D walk, W jumps, G turns gravity over
make bench                                                      # every benchmark once, with allocations
make bench-save                                                 # 5 repeats into bench_results/ (ignored by git)
make build                                                      # every package, the examples too
make test                                                       # every test
```

The Makefile builds, tests, benches and runs with `GOEXPERIMENT=simd` (aabbworld's pair sweep
eight boxes at a time and the sight's scan four rays at a time on a CPU with AVX2; a game logs
`gram: SIMD on` or `off` as it starts);
`GOEXPERIMENT=` on its command line goes without it, and a plain `go` command goes without it
unless the variable is set. aabbworld is joined by `go.work` too (`/home/karol/CODE/aabbworld`).

Only `render` (its device in `render/internal/gpu`) and `internal/engine` import gogpu (and wgpu,
gputypes); plugins see `render` and `control`. Tests that draw ready a headless device
(`gputest.Need(t)`, `render/gputest`; `GRAM_GPU=software` for the software rasteriser, which draws
wrong) and skip without a GPU. A running game logs its frame rate and where a frame's time goes
every second with `GRAM_FPS_LOG=1`, logs the cursor's place in the window every second and every
click with `GRAM_INPUT_LOG=1`, starts fullscreen with `GRAM_FULLSCREEN=1` (F11 switches), runs
unpaced with `GRAM_VSYNC=off` and on Vulkan keeps its shaders' SPIR-V in `~/.cache/gram/shaders`
(`GRAM_SHADER_CACHE=off` none, a folder there; Metal takes the WGSL); headless probes of a demo's
frame include about 10 ms of the GPU's readback at 2560x1440, so compare them with each other, not
with a frame rate.
`GRAM_SHOT=<file.png>` saves frame `GRAM_SHOT_FRAME` (120) and quits, the world taking one step a
frame till then: shots of a baseline tree and of the working one compare a change's pictures (the
telemetry panel, random weather and random scenes are noise).

The `examples/<group>/<name>` programs are real GUI apps — `go test` cannot exercise them. To
check one still runs after a change: build to a temp path, run under `timeout <n>s`, treat exit
124 (still running) as healthy. That is no substitute for looking at the demo when a visual
change needs confirmation; for what a demo does tick by tick without a window, the `gram-probe`
skill.

**A change is checked on the demos that use what it changed**: `grep -rl
'"github.com/kjkrol/gram/plugins/<pkg>"' examples` lists them (the atmosphere: look/sky); a demo
without the package shows nothing of it. The ground, the sky, the forests and the towns at an
island's scale run in a sibling repository, `gram-madeira-square` (`/home/karol/CODE`, joined by
`go.work`: `make relief`, `make flat`): a change to what they use is checked there too. Every demo
is the field only for a change to `render`, the engine or the world. Pictures and frame rates
compare a copy of the tree from before the change with the working one, alternately, in each regime
the change has (steady, and the moment it works hardest): `gram-probe`, § Checking a change.

CI (`.github/workflows/go.yml`) runs `xvfb-run -a go test -v -race` over every package but
`plugins/mosaic`, whose tests bake whole levels, and in a job of its own every package without
`-race`, counting coverage, on Go 1.27.5, with `GOEXPERIMENT=simd` as the Makefile.

## A stage in parts

A stage of several parts (`doc/plans-perf.md` names them) is run as the user asked (2026-10-20):
the integrator (the session the user talks to) plans the stage, lays the contracts the parts build
on in a prelude on the stage's branch, then hands each part to an agent of its own (Opus 5.5:
the Agent tool with `model: opus`) in a worktree of its own on a branch `<letter>/<part>` from
the prelude's commit, the letter the stage's in `doc/plans-perf.md` (`u/footed`; a branch cannot
be a prefix of another's name, so the parts are not under the stage's branch). The worktree
stands outside `/home/karol/CODE`, which `go.work` governs (one under it builds nothing:
"directory … does not contain modules listed in go.work"):
`git worktree add /home/karol/worktrees/gram/<part> -b <letter>/<part>`; there `go.mod`'s tagged
goke and ceremony serve. A part's brief is the plan's section for it: the goal, the files it may
touch and the seams it may not, the contracts it codes against, the tests to add. A part's agent
reads the skills of the layers its files are in, keeps to its files, runs the verification
sequence before every commit, commits on its branch with the conventional prefixes and the
session trailer (no `Co-Authored-By`), and touches no docs, skills, `BENCHMARKS.md`,
`CHANGELOG.md` or `go.mod`: those are the integrator's. **Parts running at once time nothing**
(the user's word, 2026-10-20: measuring in parallel is pointless, they spoil each other's
numbers): a part writes the code, the tests and the deterministic checks (logs, counts, shots
compared pixel by pixel) and hands over the exact benchmark commands; the integrator runs every
part's measurements one after another on an idle machine. The integrator merges the parts into the
stage's branch in the order the plan says, resolves the seams, runs the whole sequence and every
demo, measures (the stage's base and the tree alternately, an idle machine), writes the docs and
the stage's result in `doc/plans-perf.md`, and removes the worktrees, then merges the stage's
branch into `main` with `git merge --no-ff` (the user's word, 2026-10-20: in this repository
alone; goke, ceremony and aabbworld are merged and tagged by the user, and `main`'s tags and
pushes are the user's everywhere; once the user has tagged a sibling's release, the integrator
bumps it in `go.mod` on `main` at once, verified, without asking).

A stage may also run in sessions instead of agents (2026-10-20): the integrator writes a brief
a part in `doc/briefs/` (the goal, the plan's section, the repository, branch and worktree, the
files it may touch and the seams it may not, the skills to read, the steps, the tests, the
measurement, the verification and the report), the user opens a Claude Code session on it, the
session works and commits as a part's agent does, and the integrator (any later session, Fable
or Opus, starting from `doc/plans-perf.md` "Wykonanie w sesjach" and the briefs) merges,
measures and documents as above. A brief, a session's or an agent's, lasts while its stage runs:
the integrator removes it as the stage merges (the user's word, 2026-10-30: no history kept).

## Rules of the house

Decisions the user has made; they are not up for revisiting in passing.

- **Behaviour is written in ceremony, never as Go in a plugin's system.** A plugin perceives
  (moments, facts, words, knobs) and carries commands out; what to do when is rules and plans; a
  rule holds no Go code of its own. What a plugin does of its own — a pace, a log, a count, the
  weather — is its own pass's work, never a rule. The one place rules are Go is drawing
  (`world.Rule`). A step a rule cannot say is a missing moment, step or knob.
- **No hooking.** No `ctx.Hook`, no `Plugin.Hook`, no side entrance by another name: a rule is a
  role's, a role is played, the engine delivers the rules to the hosts. Tests of a plugin's own
  package may keep a `Hook` in `export_test.go`.
- **No plugin ships ready-made reactions**: an effect named by the library and one game's
  reaction are no reuse. A plugin gives moments and their words.
- **Defining registers and hands nothing back**; `Named(name)` is the handle. A game keeps its
  names as constants in its `names.go`, **every name with a suffix saying what it is**: `Ef` an
  effect, `Cmd` a command, `Role`, `Plan`, `Kind` a kind of unit, `Cell` a kind of cell; one
  literal used as two things is two constants (`PlateCell`, `PlateRole`); a name worked out is a
  function named alike (`pullCmd(lever)`); a name a package already gives is used from there
  (`weather.Clear`).
- **What a plugin gives is in its root package** (`commands.go`: its commands, `Queues()`,
  `DefaultBindings()`), as **real types, never aliases** — an alias gets no godoc. The
  exceptions are the entity re-exports (`world.Base = entity.Base` and kin), where the component
  must be one type for goke and the saves, and `render`, a facade over `render/internal/*`: a
  type an internal package needs is defined there and named in `render` by alias, a one-line
  comment on each (`gram-render`).
- **A command is a `command.Command`** by its method `Command()`, confirmed where it is defined
  (`var _ command.Command = MoveTo{}` beside the type). Whatever takes commands takes a
  `command.Command`, never `any`.
- **The default keys are the same in every game and no demo repeats one**: P and Shift+P the
  tactical pause, Shift+Esc quits, K the controls screen, F10 the settings screen, ~ the telemetry panel (the
  basics, everything, hidden, in turn), F5 saves, F9 loads, F11 full screen (on a Mac the
  window's own Ctrl+Cmd+F, the system keeping F11), ] and [ the tempo,
  Shift+B the bridge tool, Shift+T the tunnel tool, Shift+R the road tool, Shift+X the raze tool
  (over a level whose roads lie as bands), Space jumps riding
  and behind, C follows the selected unit and V
  rides it, in the perspective alone (behind, on the arm the game's `cameras.Config.Arm` sets:
  W/S/A/D walk the way the screen lies, the mouse turns the camera round it and tilts it where
  the arm lets, = and - draw it in and out where it lets; inside; over it again, in the view it
  came from; the camera loose, behind it at once; a game without the perspective binds no V),
  = and - zoom, Shift+= and Shift+- shape
  the relief (L and a left drag level it), Ctrl+= and Ctrl+- the camera's sight (farther,
  nearer). **An option on the settings screen has no key** (the user's word, 2026-10-20): the
  boxes, the scroll zones, their corners' turning and their opacity, the arm behind a unit (its
  tilt and zoom allowed, its pitch, distance and aim), the grid, the cells held, the routes, the
  cones, the weather, the clouds' look and the high clouds' shadows, the frozen light and its
  hour, the picture's resolution and the detail and its following the frame budget, the ground's
  haze, the shadows' detail and the lamps' shadows, the sectors and their levels, how far the
  bodies stand whole and its following the frame budget, before which cameras what gives way
  does and a house a unit stands in opens, the minimap
  shown and turning are set on F10 alone; the command stays, for a game to bind a key of its own.
  The tempo and the telemetry panel keep theirs.
  A key held, down or let go leaves the chords with Shift, Ctrl or Alt to these shortcuts unless
  its binding is `InChords()` (a sprint, a jump while sprinting). A plugin's keys a game sets up
  (`driving.Compass`, `selection.FollowKey`, the cameras' zoom keys, the cameras' grab of the
  world with the right button — `cameras.Config.Grab`, no default, yielding to a selection's
  orders) are bound in the Players section with the defaults; the game's own go to the
  Controls section and are listed under "Game".
- **Everything a game defines is its Stage's, by name**, each register the world's, so each
  Stage has its own and nothing is the program's; a game's arena holds plugins and players alone.
- **The order a game makes its plugins in is the order they are used in**; no list, no `ctx` in
  a game's code. A plugin needing another's logic takes it as a constructor argument.
- **A thing in its section**: what is defined in another section is refused (`gram-game`).
- **Game state is an entity or a resource, never a field** (the user's word, one of gram's
  first, 2026-11-02): what the game knows between ticks is either an ECS entity — a thing with
  a place or an identity: many of a kind, or addressed by rules through roles, effects and words
  (units, cells, bridge pieces, a plugin's `world.Self`, the world's entity carrying its
  effects) — or a resource: one state of the whole Stage with no place (a treasury, a score, a
  plugin's settings), a struct of exported fields saved whole with the game (a plugin's `Res`
  through `plugin.Keep` and its `Serializable`, a game's own through `stage.Keeps`). A field of the
  arena or of a Stage struct holds a handle (a plugin, a player), a per-frame cache, a telemetry
  count rebuilt each tick or a flag read at the start, never state: it would not be saved. A
  state rules must read is an effect on an entity; the number behind it is a resource. What a
  plugin holds between a command and the step that carries it out (a road or a bridge confirmed,
  a receipt not yet read) is state too: it lives in its `Res`. Configuration (`Config`, rules, a
  tariff) is neither.
- **A plugin's settings are its own, saved with the game**: what a plugin shows or how hard it
  works at a player's word — the grid, the boxes, the cones, the routes, the zones, the clouds'
  look, the shadows' detail, the haze, the tempo — is a field of its `Res.Settings`, set by a
  command carrying the value (`Boxes{Shown}`, `Haze{On}`, `Tempo{X}`), announced in `Settings()`
  (`plugin.Tunable`: a `control.Switch`, `Choice` or `Range`, `Get` read every frame, `Set`
  building the command, a `Section` putting it under a section the plugins share, such as
  `control.Graphics`) and kept whole by `plugin.Keep(&p.Res.Settings)`, never a
  command that means "the next one": a game's own key builds the next value from the setting,
  the plugin binding none to it.
  Its start is the plugin's Config or a setter in `makePlugins` (`ShowGrid(false)`,
  `ShowCones()`), never the scene's, which is made after a load. F10 opens the players' settings
  screen, generated from every `Tunable` the players carry; while it is up the game stands in
  the tactical pause unless its own setting says it runs.
- **How things look is the scene's**: the start of `screen()` in a demo's `scene.go` sets how the
  plugins draw (`WithAtmosphere`, styles, views) and nothing else does; `makePlugins`
  configures what a plugin does and what it starts showing. A sprite in a Stage's struct is a leak. A look is
  drawing (`Under`), never an effect's Spec. What a plugin draws about a kind — its outline,
  cone, route — is styled in the figure's `Look` with `Styled` (`selection.Highlight`,
  `vision.Cone`, `navigation.RouteStyle`). What the board draws beyond its tiles — the grid's
  line, the width of the cells held — is a surface's `Look` (`surface.go`, `board.Surface`), as
  the sky is a `Sky`'s. A scene names nothing that draws and declares no atlas: every plugin
  draws what it gave `ctx.Draws` in `Install`, a feed shows the Stage's one picture
  (`render.NewFeed(cam, a.world.Read(0).Picture())`) — a minimap alone shows a picture of its own
  (`minimap.Plugin.For(cam, player)`, placed and dressed by the scene) — and the Stage has the
  figures', tiles' and surfaces' looks declared and the atlases closed before its scenes
  (`ctx.Looks`).
- **A kind of entity is a figure, a kind of cell a tile**, each in a file of its own
  (`hero.go`, `lever.go`, `tiles.go`) with everything that is its alone: its effects
  (`Effects`), its roles and rules (`Rules`), what it is (`Define`), how it looks (`Look`),
  **asserted beside the type** (`var _ board.Figure = hero{}`, `board.Stateful`, `board.Ruled`,
  `board.Tile`; `world.Figure` without a board; a plugin with a register of kinds gives its own,
  `bridges.Figure`, `bullet.Figure`) — the optional parts are found by assertion, so
  only the `var _` says a misspelt `Effects` is noticed.
  The Stage's `Figures` link notes them and runs each part in its section; their looks are
  declared once the Stage is set up, before its scenes. The arena's `Effects` and `Rules` keep only
  what several kinds share (a role many play, a rule of the whole); the commands wiring the
  map and the spawn are the arena's. Coloured balls that are nothing but a kind are a figure
  in `demo.go`.
- **A map is a file** (`map.yaml` beside a demo's code). Entities standing on the board are
  entities, listed one by one, never placed by a legend's character. Kinds stay in Go.
- **What stands on the board is an entity, not terrain**: a lever, a trapdoor, a gate, a plate.
- **Terrain is never an entity in the space**; a bridge is an entity a cell, and so is what lies
  under the ground, a tunnel or a chamber.
- **A cell has levels** (the user's word, 2026-11-10: a sensible small number, not to kill the
  performance): its ground and up to three storeys (`cell.Levels` 4), each a `cell.Floor` raised
  over the cell or sunk under it with the room over it, naming its `Storey`; a level is a
  `cell.Level` wherever a unit is held, routed or stepped (the occupancy, a route's steps, the
  hierarchy's nodes), never a "deck or not". A tunnel runs under a road, a bridge over a tunnel.
  A room is a floor with `Clear` over it, dug (sunk) or `Standing` on the ground at any height (a
  house's, the user's word, 2026-11-19: a door, a level floor inside also on a slope, the sun
  through the windows), walled round its whole cells but where its `Links` lead, on into its
  storey or out by its `Door`; who stands in a room is `interiors`', the light that gets in its
  handle's `light.Shelter`. A room of a model's house is a cell of the board and its storey a
  level of the cell (the user's word, 2026-12-17); stairs are a flight within one cell
  (`cell.Stair` beside the floor) joining a floor to the level under it, straight where a
  straight flight fits and winding only where it does not, railed where long and steep, as the
  steps before a door are.
- **One ladder of LOD** (the user's word, 2026-11-03): the world gives every sector one level,
  `lod.L0`..`lod.L6`, three scales of two rungs each, exact and coarse, and the omission (the
  user's word, 2026-11-05): L0–L1 the close scale (`lod.Close`: needles, pores; a game enters it
  by setting the ladder's first two thresholds, a zero there meaning the scale is not used, so
  no strategy game ever sees it), L2–L3 the standard scale (`lod.Standard`: full, no detail),
  L4–L5 the strategic scale (`lod.Strategic`: shape, colour; the aggregates), L6 omitted
  (`lod.Omitted`: neither ticked nor drawn), from the shown pixels a world
  unit spans there through each observer's camera and its distance: within the ladder's Sight,
  and coarser than a level past that level's ring (`Ladder.Rings`, 2026-11-08: a camera seeing
  far at one scale, the orthographic one, does not hold the world at that scale's level), and no
  finer than `Strategic` off the camera's picture but for the sector of its viewpoint and the
  eight round it (2026-11-09: what is round the unit ridden is simulated whole whichever way the
  camera looks, as a game's simulation bubble; the rest of the sight is the strategic scale)
  (`world.Config.LOD`), the same level for everything in the sector; an entity's mark is the
  level ticked, the finest any observer sees (the ladder's `Unobserved` with none, L4 by
  default), held awake by a `sector.Keen` entity in it (a shot in flight); each camera's view
  holds the level it draws at, the frame budget shifting it coarser for every camera alike
  before the resolution falls, never past L5 and never a sector seen at `Standard` or closer
  (what the player looks at stays full; the user's word, 2026-11-04). Every system says
  how often it goes at each rung (`lod.Paces` through `world.Plugin.Pace`), none without, the
  rungs counted from the finest level any observer sees (the user's word, 2026-11-04: time runs
  at full pace where the viewer looks most closely, whatever that level is; the coarser sectors
  tick slower; a world no camera observes ticks at full pace, the aggregates its saving); a
  system of one scale alone (a face's play at the close scale) filters its entities with
  `world.Plugin.Within(lod.Close)`, so it ticks only where someone looks that closely and not at
  all when no one does; every
  drawn kind has a version a level (`Slot.At`, `Nothing`; its own sprite at the close and
  standard scales unless a closer look is declared, a blob of its mean colour derived at L4 and
  L5, thinned at L5) after the table of words in `lod/doc.go`. **What stands is in the sheet**
  (the user's word, 2026-11-05): a kind standing for good carries `world.Fixed` (the board's
  standing template gives it; a bridge's decks and piers), and where a ground reads the sheets
  (`world.Plugin.Sheets`) what stands in a sector drawn at L4 or L5 is photographed on the GPU
  from its L3 looks, with the parts of the fields folded there, into an albedo and a relief over
  the whole world the ground draws as a solid in the frame's light, the L5 sheet the L4 one in
  half, never worked out from the fine entities at L5; a field never unfolded is **previewed**
  (2026-11-06): its `Unfold` told as though its sector came down, the parts its rules give
  photographed where they would stand, on the ground the world is given (`Write.SetGround`, the
  topography's), none spawned, nothing saved, so a forest is in the sheet before anyone comes
  near and only the game's rules say what stands in it; **what a plugin draws as a solid of
  its own, it draws at every level** (the user's word, 2026-11-12: a building is in no sheet,
  which holds sprites seen from above and which a camera with an eye does not see;
  `buildings` draws its solids whole at the close scale and at L2, plainly at L3 and their
  bodies alone at the strategic scale, the level its sector's in the camera's view; **L3 is
  the first simplification of L2**, the user's word, 2026-12-12: a solid stays the solid it
  is, what was cut into it or seen through it painted on it, a building's door and windows a
  texture, and nothing shows its strategic form there, by a table or by the frame budget);
  the sheets are **kept
  in tiles** between runs where the game says (`world.Config.Sheets`: a folder read as the sheets
  are made, written back sector by sector as they settle where it asks `Keep`; the policy is the
  game's, a static world shipping its tiles read-only, a dynamic one writing them back; a change to
  how a game plants its fields is a new `Version`); **what crosses sectors belongs to a cell of the
  tiers** (the user's word, 2026-11-07): the grid has tiers over its sectors (`sector.Grid.Tiers`,
  a cell of tier k 2ᵏ×2ᵏ sectors), a standing thing no longer than `Config.Sectors.Small` (a
  quarter of a sector's side unless set) lives in its centre's sector, a longer one in the lowest
  cell holding it whole (`Grid.Fit`), its level the finest of the sectors under that cell: drawn
  alive at it below L4 and in no sheet, photographed into every sector it covers from L4; a thing
  standing in pieces (a bridge: still an entity a cell) is held whole by a **handle** (`world.Whole`
  on it, `world.PieceOf` on each piece, spawned together by `Write.SpawnWhole` or `SeedWhole` and
  despawned together) carrying what is the whole's (its joint box, its `Lie`, its shadow, no look),
  its pieces taking its cell's level, so a bridge stays whole across a seam and casts one shadow;
  a small thing beside a sector drawn finer keeps the ring rule (drawn alive at the finer level,
  never photographed); the world unfolds at most `Ladder.Unfolds` stretches a step (16 unless
  set), the nearest an observer first, the rest waiting folded; loose units far off are points,
  or banners of their kind
  where the kind declares an L4 look and the game asks (`world.Config.Far`, a setting), with
  counts on the glass if it asks (`Config.Counts`; a folded aggregate counts for its
  `Aggregate.Strength`, the band 30, the army its soldiers left; the user's word, 2026-11-09: the
  number is in the banner from the start, not after a zoom), a click on a banner selecting its
  units.
  Nothing measures a distance or a ring of its own and nothing shifts the level for itself:
  the topography's care rings went that way.
  **Every matter is a feature on the ladder or a fact counted by change** (the user's word,
  2026-12-12): what is to be hidden or faded with distance a plugin declares as a `lod.Feature`
  in the world (`world.Plugin.Feature`: the pace of its systems, the form it shows at each
  level, how many levels it yields to the frame budget) and has the world carry out
  (`Feature.Pace`, `Seen`, `Form`; the world's `Detail` the one lever of those that yield, each
  with its entries on F10), never a loop over the sectors, a threshold or a lever of its own;
  what is a fact (what lies where, where one may pass, what is joined to what) is exact at
  every level and worked out anew only as it changes, by the counts of the sectors it lies in
  (`sector.Counts`: the outlines', the ground's). Routes, the occupancy and the sockets' joints
  are never faded. A system walking entities at no pace says why in the list the test at the
  repository's root keeps (`lod_test.go`).
  **Behaviour keeps to the ladder too** (the user's word, 2026-11-04): below `Strategic` a unit
  walks cells with the occupancy; from L4 it walks the same refined route the HPA* hierarchy
  gives, out of the occupancy, the queue and the collision (`sector.Abstract`), never a straight
  line from gate to gate, the hierarchy the game's cache where it says (`navigation.Cache`,
  2026-11-10: a run starts with its long routes climbed, the regions over changed cells built
  again alone, the file appended to as regions are built again), and an aggregate
  (`world.Aggregate`, a `Field` by sector)
  is its parts at L0–L3 and itself alone from L4, the game's rules to `Unfold`, `Fold`,
  `Folding` and `Met` saying what each becomes; an aggregate is selected as a whole (the user's
  word, 2026-11-07): a click, a marquee or a hover on a part without `selection.Allow` selects
  its whole, the outline drawn round each part standing, the orders going to the whole; a part
  told `Allow` is picked itself (2026-11-08: a group of individuals, the army, the band, tells
  its parts `Allow`, so one is selected where it stands; 2026-11-11: the caravan's wagon and
  porters too, the user's word: a unit moving in a group is picked alone and ordered alone).
  L4 is
  the thermodynamics, L2 the dynamics: a descent realises the coarse state in fine terms as the
  fine processes would have run it (the cell at the elapsed share of the leg's refined route; the
  parts from `lod.Seed` and the aggregate's state), an ascent sums the fine into the coarse, both
  deterministic from the same state and seed; what the coarse level does not model, the descent
  does not invent.
- **One description in 3D a kind, drawn as its level says** (the user's word, 2026-11-18): a kind
  with a body (`model.Body` or a `model.Mesh` read from a glTF file, `Atlas.AddBody`, `AddMesh`)
  stands whole in relief as far as the bodies reach, the close scale, L2 or L3, a setting and a
  lever of the cameras' frame budget (a matter of the GPU's power); beyond, down to L3, as a card of
  the body seen from the side the camera looks at it from, one of eight, or from above where the
  camera looks down steeply, lit by the frame's light; far off in the sheets as ever. The mechanism
  is the world's, a game arranges the parts: trees first, what stands (lanterns, piers, a wagon) and
  people after them. **What is drawn is worked out on the GPU** (2026-11-08, again 2026-11-18): a
  body's cards and sprites are photographs taken by the shader that draws it, never a second copy of
  its shapes in Go.
- **Never make a unit see the others ahead**: it senses nothing of them and learns of them by
  striking (navigation); its order may be told by the group's plan (a field, a column's place
  and pace). Lanes were tried and dropped.
- **Physics, not blocking**, for a unit under gravity: into the water and off an edge as it
  pleases, the rules deciding.
- **The light plugin gives the instruments, never the sun**: a `light.Distant` light (way,
  strength, ambient, colours), lamps, what each thing casts and takes (`light.Shadow`, a
  cell's `cell.Kind.Takes`) and the roofs (`light.Shelter`: what of the sky's light gets under
  one, by its openings; a thing under one is lit there pixel by pixel on the GPU, the user's
  word, 2026-11-19); what shines is a `light.Source` on an entity. The sun is the
  atmosphere's: its sky writes the sun of the hour into the `light.Shining` beside its own
  entity's Source; a scene without a sky sets a `WithDistant` light. The light declares and
  publishes (`render.Lights` once a frame); **render lights** (2026-10-24): the composer picks a
  camera's lamps, lights what the sources draw (`render.Frame.Lit`), lays the shadows they say
  cast (`Frame.Cast`, `CastOver` an outline) once they have all composed, and bakes the ground's shade; a ground draws
  itself in the frame's light, shade and lamps (`render.GroundShade`, `lightWay`, `lampLightAt`),
  never working light out of its own. **A shadow reaches at most `render.ShadowReach` (6) times
  its caster's height** (the user's word, 2026-11-10), whatever casts it — a unit, a baked block,
  a cloud, anything to come — and under whatever light, the sun or a lamp: a light on the horizon
  would cast a shadow for ever. One constant, read by every shadow; no shader or plugin keeps a
  cap of its own, and a cost that grows as the light sinks is this rule missing somewhere.
- **Only `render` draws, in no plugin's language** (the user's word, 2026-11-18): the device,
  the passes and the pipelines are `render`'s alone, and `render`, which is to leave gram as a
  module of its own, holds no plugin's WGSL and names no plugin's notion (an entity, a kind, a
  level, a body). A plugin's WGSL is its own, kept by the plugin that knows what it draws:
  handed to `render` as a shader of its own (`NewMeshShaderWith`) or registered there where
  other plugins' shaders call it (`RegisterMaterials`: the air's wind, the world's cards and
  `model`'s shapes, which the world registers), never passed from plugin to plugin. A general
  plugin speaks no specific one's language either: the world's bodies name no tree.
- **What covers a unit gives way to it in the tactical view alone** (the user's word,
  2026-11-18): what a look declares to give way (`world.Slot.GivesWay`: a tree) is left out
  round what a game uncovers (`Slot.Uncovered`: its units), worked out on the GPU by `render`;
  before a camera loose over the world or centred on a unit from the start, before one riding
  a unit (FPP, TPP) not, each a checkbox on a boolean of the world's settings
  (`world.GiveWay`, `world.GiveWayRiding`). A plugin's solid gives way the same, drawn among the
  figures (`world.Write.GivesWay`: the buildings near). A house an uncovered unit stands in opens
  round its room by the buildings' own checkboxes (the user's word, 2026-11-19): before the
  tactical view and behind a unit (`buildings.OpenRooms`, `OpenRoomsBehind`; Madeira's tactical
  shut at the start), never inside one, which sees the room from inside; an open house lets the
  cursor and the camera's eye in, a shut one stops both (`cameras.Config.Walls`). Open, it is
  cut away as The Sims 1 cut a house (the user's word, 2026-11-20): the walls it shows the
  camera stand low where they stood, the others as high as the room, no roof, its walls as
  thick as its kind says (`buildings.Spec.Wall`).
- **What is drawn over what is Z's alone**, never a layer, the order of adding or the order a
  plugin registers in: every piece of the world lies at a height (`render.At`; what lies on a
  surface at a small lift over it — a cell held, a bridge in hand, a field's piece at
  `look.PieceLift` under every figure — a figure at `world.FigureLift`, an entity's box at its
  base), the depth buffer deciding; the opaque ground first; the marks over the world at fixed
  levels (`render.OnTop(level)`: a unit's route and its goal, the selection's outline, then its
  box, the cameras' layers over them; the user's word, 2026-11-04: a mark for the player is never
  hidden by a canopy or a wall), the scroll zones on the glass over every picture; a Direct asks
  where it draws (`Frame.DrawOpaque`, `DrawAt`, `ReadGround`).
- **A board stands in a world with heights** (`world.Config.Heights`), and so do the topography
  and the atmosphere: each panics in a flat one. A flat map is a board without relief; a side
  view (motion/platformer) is a world with heights, gravity pulling along Y, Z its depth. A
  world without a board (motion/collision, start/minimal, start/scenes, rules/vision) stays
  flat.
- **A world number is a float32** (2026-10-25), as aabbworld's and the GPU's: what a component,
  a resource or a seam between packages holds of positions, sizes, speeds, heights, angles and
  pixels, the heights a map is built from among them. float64 stays inside a computation that
  sums (a walk along a ray, the draining of a relief, the ortho camera's stick), in costs and time
  ratios, in a setting's value and in time. Math on float32 goes through `internal/f32`, a
  tolerance by `f32.Eps`, never a 1e-9 sized for float64.
- **Examples are self-contained** (a demo keeps its `hero.go` and `hero.png`; no shared package
  under `examples/`), **not tested** (what a demo shows is tested in the library's package; no
  `_test.go` in `examples/`), **grouped by what they show** (`start`, `look`, `rules`, `board`,
  `navigation`, `motion`), with `main` in `demo.go`, the scene in `scene.go`, the names in
  `names.go`, no `NewDemo`, no `-demo` in a name.
- **Comments say only what the code cannot**; **lines stay within 100 columns**; **one value a
  line** (see "Docs, benchmarks and commits").
- **The user tags and publishes releases**, never Claude; a goke or ceremony fix reaches gram
  through a tag and a `go.mod` bump.

## The map

Dependency direction is one-way: `render` ← `plugin` ← `game` ← `internal/engine` ← `gram`. `render`
draws with no knowledge of Stages, Scenes or plugins, its machinery in `render/internal` over the
device (`render/internal/gpu`); `plugin` is the extension contract
(`Plugin`/`Installer`/`Serializable`/`PostLoader`/`Populator`/`CommandHandler`/
`KindTemplater`/`Tunable`/`Keep`/`Made`, `plugin/section`); `game` is what a Stage implements and
receives; `internal/engine` the `Engine`. Built-in plugins (`plugins/*`) import `plugin`/`render`
directly, as a third-party plugin would. gram's core beside them — `ceremony`, `entity` (with
`entity/kind`), `clock`, `control`, `camera`, `lod`, `model` (a shape in 3D described once: a `Body`
of parts, a `Mesh` read from a glTF file; data alone, no GPU) — imports no plugin; the world makes
and runs their systems. A plugin's root holds its entries, its public subpackages the vocabulary and
contracts, `internal` the machinery (`gram-plugin`). **Layering: the world knows its entities and
nothing else; the ground is the board's, the sky the atmosphere's, `render` generic.**

Built-in plugins (`gram-plugins`): `world` (the foundation: space, entities, the registers, the
clock), `motion` (steering, movement and the leavers past an open edge, made first and run right
after the world; whatever steers or pushes takes it), `light` (a distant light and the lamps, the
shadows baked and cast; made before the board and the topography, which draw by it), `board` (grid
and terrain, cells as entities, what stands on the board, bridges, maps as files, among them the
geography in metres of `board/mapfile`: heights as an image, lines and areas as GeoJSON, whole
or in tiles; maps of the Earth are made by `gramap`, a tool of its own,
github.com/kjkrol/gramap, locally `/home/karol/CODE/gramap`), `topography` (a map in relief, the
cameras' cage),
`atmosphere` (the time of day, the climate, the weather), `collision`, `navigation`, `selection`,
`dialog`, `players` (with `players/owner`), `cameras`, `driving`, `gravity`, `vision`, `bridges`,
`underground` (tunnels and chambers dug under the ground by `underground/site`'s rules, walked and
ridden through, drawn from inside), `interiors` (the rooms of the board's cells, dug and standing:
who stands in each, told to the rules as one comes in and goes out, lit there by what gets in),
`forest` (forests planted over the board's cells: kinds of trees, stands by the ground's height),
`buildings` (the buildings of a level's file or of a game's own standing as solids, drawn by the
plugin at every level, entities where their settlement's sector unfolds; one with a door stands a
room on its whole cells), `roads` (roads laid with a tool: planned, priced, judged by the game's
rules and built, by `roads/site`'s rules, which a map maker plans its roads by too, as `gramap`
does), `bullet`,
`minimap` (small pictures round the players' cameras), `addresses` (a level's streets named along
them and its houses numbered by their doors, the address of the unit ridden a label for a scene),
`telemetry` (the panel in the corner, a scene of its own in every Stage with a world).
`plugins/mosaic` is no plugin but the map maker's package:
a map cut into a mosaic of cells round points (github.com/kjkrol/mosaic), the board's cells and
the ground's meshes laid, counted and baked into a level's tiles (`gramap`, `look/ground`'s
level), which the board lays as an irregular grid and the topography draws. Each package has a
`doc.go` describing what it brings,
ending with its `# Vocabulary`.

## Testing conventions

Internal tests (`package world`) where a test needs unexported state; otherwise the `_test`
suffix. Prefer testing through a plugin's real `Install` → `ecs.Setup` → `RunPlan` path over
hand-built shortcuts when what is under test is install-order or wiring: regressions there have
only shown up that way. The headless installer in `bench/headless_test.go` is one more copy of
the helper the plugins' tests keep.

## Docs, benchmarks and commits

`doc/roadmap.md` lists what is left to do, and only that: take an item out when it lands. Every
package has a `doc.go` with `# Type` sections, each short: what the package brings and what a
game does with it, never how it does it inside, no history; the root `doc.go` carries the
concepts, the tick lifecycle and the layered package graph. README leads with what the library
is; its code example is `examples/start/minimal`, so change that program first and keep the README
in step; it lists the examples a table a group, each from the simplest to the richest. All
benchmarks live in `bench/` (package `bench_test`); `BENCHMARKS.md` records the results and the
method (this machine drifts ~10% between runs — compare a baseline copy and the working tree
alternately). `CHANGELOG.md` gets an entry per tag.

**A comment says only what the code cannot.** Write the code first, then add a comment only where
a reader would get something wrong or miss it without one. An exported type, function, method or
field gets **at most two sentences**: what it is and what it is for, never how it does it, never
its history. Unexported code, the bodies of functions and the tests get no comment unless it
carries a non-obvious why — a unit, a direction, a reason, a trap, a source. The sentence above a
test stays only where the test's name does not say what it checks. Never: a comment repeating the
name, the signature or the next line; section banners; a demo's package prose (what a demo is
and how it is played is its `Props.Description`); a constant made to carry a comment for a value
used once; a doc comment on an example's unexported name by habit.

**Lines stay within 100 columns**, a tab counted as 4. Break a call between its arguments or a
chain between its links, never right after an accessor, never by pushing a trailing comment past
a closing parenthesis (such a comment goes above the line). A struct literal of many fields is a
field a line. **One value a line**: a colour, a vector, a short literal stays whole on its own
line, never two assigned at once. `golines -m 100 -t 4 --no-reformat-tags` does most of it; check
what it made.

Commit messages use the conventional prefixes (`feat`, `fix`, `docs`, `refactor`, `perf`, `test`,
`chore`) and carry no `Co-Authored-By` trailer. Commit and push only when asked. A PR goes to
review squashed to one commit whose message is the PR's title and body: what it brings, grouped
and short, with no word of the tool that wrote it (`gram-pr`); the user waits for CI and reviews.
