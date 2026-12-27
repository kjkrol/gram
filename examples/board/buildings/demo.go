package main

import (
	"embed"
	"errors"
	"slices"
	"time"

	"github.com/kjkrol/ceremony"
	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram"
	"github.com/kjkrol/gram/camera"
	"github.com/kjkrol/gram/control"
	"github.com/kjkrol/gram/game"
	"github.com/kjkrol/gram/game/stage"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/buildings"
	"github.com/kjkrol/gram/plugins/cameras"
	"github.com/kjkrol/gram/plugins/collision"
	"github.com/kjkrol/gram/plugins/driving"
	"github.com/kjkrol/gram/plugins/interiors"
	"github.com/kjkrol/gram/plugins/light"
	"github.com/kjkrol/gram/plugins/motion"
	"github.com/kjkrol/gram/plugins/navigation"
	"github.com/kjkrol/gram/plugins/players"
	"github.com/kjkrol/gram/plugins/selection"
	"github.com/kjkrol/gram/plugins/telemetry"
	"github.com/kjkrol/gram/plugins/topography"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/gram/ui"
)

const (
	TPS          = 60
	GridWidth    = 32
	GridHeight   = 20
	CellSize     = 32
	WorldWidth   = GridWidth * CellSize
	WorldHeight  = GridHeight * CellSize
	ScreenWidth  = 1024
	ScreenHeight = 640
	MaxEntCount  = 256
	StartZoom    = 4
	// a building's box at the most, the askew farmhouse's, and a sector's side in the space's
	// buckets
	LargestBox    = 76
	SectorBuckets = 1
	// the rooms the board's lattice keeps cells for, of houses standing off whole cells
	RoomsHung = 32
)

// a cell is 8 m across and everything on it as big as in life
var scale = world.Scale{Metres: 8.0 / CellSize}

// the middle of the lot the game's own cottage stands on, world units
var lastLot = [2]float32{26.5 * CellSize, 12.5 * CellSize}

//go:embed map.yaml
var mapFile embed.FS

type arena struct {
	world      *world.Plugin
	motion     *motion.Plugin
	light      *light.Plugin
	collision  *collision.Plugin
	board      *board.Plugin
	topography *topography.Plugin
	buildings  *buildings.Plugin
	interiors  *interiors.Plugin
	selection  *selection.Plugin
	driving    *driving.Plugin
	nav        *navigation.Plugin
	cameras    *cameras.Plugin
	players    *players.Plugin

	player *players.Player
}

func main() {
	props := game.Props{
		Title: "gram board buildings",
		Description: "A village street on a slope under a sun circling in a minute and a half: " +
			"cottages under hipped roofs, a street's houses under gabled ones, a hall under a " +
			"flat one with a room on it, a chapel with its tower, each as long, as wide and as " +
			"high as its line of the map says, turned as it says, and one stood by the game's " +
			"own code; a mill on the hill, its sails going round, a well and a fountain stand " +
			"as models made in Blender, stopping the hero by their outlines and casting " +
			"their own shapes' shadows, and so does a row of cabins, one model washed a " +
			"colour of each cabin's own, a house of two rooms, a doorway between them, and a " +
			"farmhouse and a tower of two storeys, their stairs inside railed: straight in the " +
			"farmhouse, winding round a corner in the tower, whose storey a straight flight " +
			"would not fit. North of the street three tenements stand on outlines of their " +
			"own, an L, one of five corners askew and a rectangle, their walls bays of " +
			"models set along them under hipped roofs. " +
			"Cabins up the bank over the street are come up to by steps of " +
			"stone, straight out, along the wall or round a turn, railed where they climb " +
			"high. The hero walks on WSAD, the camera over it (= and - " +
			"or the wheel " +
			"zoom, the cursor in a corner turns), and in by a house's door onto its level " +
			"floor, dug into the slope uphill. The houses' insides are there only close: " +
			"the camera zoomed in three times or more, a few houses across, or riding the " +
			"hero; farther out a house stands whole and is walked into onto its ground floor " +
			"alone. Close, the hero goes up its stairs onto the floor over it: the " +
			"house gives way over the room it stands in, the storeys over it gone, the sun " +
			"falls in by the windows and the door, and the plafond on the " +
			"room's ceiling burns from dusk, as the street lamps by the road do. V rides " +
			"the hero, behind him and in him: the camera stays out of the " +
			"walls, and in a house it sees the room from inside or, behind him, through the " +
			"house opened round him. Near, the buildings stand whole, their windows lit as " +
			"the sun goes down and their shadows swinging round; zoomed out to the whole " +
			"village they are bodies alone, their windows and doors painted flat, and no " +
			"longer entities. A door hangs shut till the hero, come up to it, swings it open " +
			"with Space, and shut again from either side; the cottage up the slope whose door a " +
			"shed stands before stays shut. A farmhouse stands askew off the board's cells, and " +
			"two huts on one cell: their rooms are cells of their own hung on the board's, " +
			"each entered by its door from the ground before it, and so is every cabin turned " +
			"askew, up the steps of the porch before its door where the ground falls away " +
			"from it. A villager, clicked and sent by a right click, finds the way in by the " +
			"door, up the steps and, close, the stairs and out again, and round a house it " +
			"passes. " +
			"East of the tower a house of flats, as large as one in life, has a stair hall " +
			"and two flats of two rooms on each of its storeys, a lamp in each of its ten " +
			"rooms, its doorways where its plan has them, upstairs elsewhere than below, and " +
			"its stair two flights over a landing. The sockets of the doors are shown on F10.",
		ScreenWidth: ScreenWidth, ScreenHeight: ScreenHeight, Resizable: true,
		TargetTPS: TPS,
	}
	a := &arena{}
	mainStage := stage.New(BoardBuildingsStage).
		World(world.Config{
			Space: world.SpaceCfg{Width: WorldWidth, Height: WorldHeight},
			Entities: world.EntitiesCfg{
				MaxCount: MaxEntCount,
				MinSize:  1,
				MaxSize:  LargestBox,
			},
			Scale:   scale,
			Sectors: world.SectorsCfg{Buckets: SectorBuckets},
			LOD: lod.Ladder{
				// close from a metre of 20 pixels, the houses' insides laid there: the start's
				// 16 zoomed in three times; whole from 14, bodies alone under 12: the camera
				// drawn all the way out shows a metre in 10
				Scales: [lod.Levels - 1]float32{8, 5, 3.4, 3, 0.1, 0},
				Fold:   1,
			},
			Heights: true,
		}).
		Plugins(a.makePlugins).
		Figures(a.defineFigures).
		Players(a.definePlayer).
		Commands(a.defineCommands).
		Controls(a.bindKeys).
		Spawn(a.spawn).
		Scenes(a.defineScenes).
		Shows(MainScene, telemetry.SceneName).
		Update(a.update)
	gram.Run(game.New(props, mainStage))
}

func (a *arena) makePlugins(w *world.Plugin) {
	a.world = w
	a.motion = motion.NewPlugin(a.world)
	a.light = light.NewPlugin(a.world, light.Config{})
	a.collision = collision.NewPlugin(a.world, a.motion)
	square := grid.DefaultGrids{}.Square(GridWidth, GridHeight, CellSize)
	a.board = board.NewPlugin(grid.DefaultGrids{}.Roomed(square, RoomsHung),
		&cell.SingleOccupancy{}, a.world).
		WithMotion(a.motion, cell.DefaultHiking).
		WithCollision(a.collision)
	a.topography = topography.NewPlugin(a.world, a.board, a.light, topography.Config{})
	a.interiors = interiors.NewPlugin(a.world, a.board)
	a.buildings = buildings.NewPlugin(a.world, a.board).
		WithRooms(a.interiors).
		WithCollision(a.collision).
		WithLight(a.light)
	a.selection = selection.NewPlugin(a.world)
	a.driving = driving.NewPlugin(a.world, a.motion, a.selection).WithGround(a.board)
	a.nav = navigation.NewPlugin(a.board, a.world, a.motion, a.selection, a.driving).
		WithCollision(a.collision).
		WithSpacing(navigation.BodySpacing)
	a.cameras = cameras.NewPlugin(a.world, cameras.Config{
		Turn:        true,
		Tilt:        true,
		Perspective: true,
		Cell:        CellSize,
		HeightUnit:  1,
		Cage:        a.topography.Read(0),
		Walls:       a.buildings.Read(0),
		Arm:         cameras.Arm{Pitch: 25, Distance: 1.5, Aim: 0.8, Tilts: true, Zooms: true},
	})
	a.players = players.NewPlugin(a.world, a.collision, a.cameras, a.board, a.topography,
		a.buildings, a.selection, a.nav, a.driving, a.light)
	a.board.Write().ShowGrid(false)
	outlines := a.world.Write().Outlines()
	outlines.Kind(StreetOutline)
	outlines.Fits(buildings.Door, StreetOutline)
	a.pave()
}

func (a *arena) definePlayer() error {
	a.player = a.players.Local("player")
	walk := driving.Compass{
		Up: control.KeyW, Down: control.KeyS, Left: control.KeyA, Right: control.KeyD,
		In: camera.Outside,
	}
	// the views' keys, V riding the hero among them, the keys walking him in place of those
	// scrolling the camera
	view := cameras.Keys{
		Wheel:       true,
		ZoomIn:      control.KeyEqual,
		ZoomOut:     control.KeyMinus,
		CornersTurn: true,
	}
	inside := driving.Shooter{
		Ahead: control.KeyW, Back: control.KeyS, Left: control.KeyA, Right: control.KeyD,
		In: camera.Inside,
	}
	return a.player.Bind(slices.Concat(
		a.players.DefaultBindings(),
		a.world.DefaultBindings(),
		a.collision.DefaultBindings(),
		a.board.DefaultBindings(),
		a.topography.DefaultBindings(),
		a.selection.DefaultBindings(),
		a.nav.DefaultBindings(),
		a.light.DefaultBindings(),
		a.cameras.Bindings(view),
		walk.Bindings(),
		inside.Bindings(),
	)...)
}

// Space has the hero reach for the door he stands at
func (a *arena) defineCommands() {
	reaching := a.world.Write().Effects().Named(ReachingEf)
	a.world.Commands().Define(UseCmd, ceremony.Put(reaching).On(ceremony.Named(HeroName)))
}

func (a *arena) bindKeys() error {
	return a.player.Bind(control.Give(control.KeyPress{Key: control.KeySpace},
		"Open, or shut, the door at hand", a.world.Commands().Named(UseCmd)))
}

func (a *arena) defineFigures() {
	a.board.Tiles(grass{}, street{}, built{})
	a.board.Surfaces(surface{})
	// the doors' role before the hero's rules, which name it
	a.buildings.Figures(homes{})
	a.board.Figures(village{}, hero{}, villager{}, lantern{})
}

func (a *arena) spawn() error {
	level, err := a.board.Lay(mapFile, "map.yaml")
	if err != nil {
		return err
	}
	a.topography.Write().Seed(level.Heights())
	if err := a.buildings.Write().Spawn(level); err != nil {
		return err
	}
	// one more stood by the game's own code, as a line of the map does
	a.buildings.Write().Stand(CottageKind, buildings.Row{
		Mid:    lastLot,
		Size:   [2]float32{scale.Units(7), scale.Units(5.5)},
		Turn:   200,
		Floors: 2,
	})
	return errors.Join(
		board.Spawn[villageRow](level, nil),
		board.Spawn[lanternRow](level, nil),
		board.Spawn[heroRow](level, board.Sides{
			PlayerSide: {players.Give{To: a.player.ID}, selection.Allow{}},
		}),
		board.Spawn[villagerRow](level, board.Sides{
			PlayerSide: {players.Give{To: a.player.ID}, selection.Allow{}},
		}),
	)
}

func (a *arena) defineScenes() []game.Scene {
	main := &mainScene{arena: a}
	return []game.Scene{ui.NewScene(MainScene, main.screen()).
		Input(a.players.Handle).
		Issue(a.players.IssueAs(a.player))}
}

func (a *arena) update(ctx goke.RunCtx, d time.Duration) {
	a.buildings.RunPlan(ctx, d)
	a.world.RunPlan(ctx, d)
	a.light.WithDistant(sunAt(a.world.Read(0).Clock().Time())) // the game's own sun, of the moment
	a.light.RunPlan(ctx, d)
	a.motion.RunPlan(ctx, d)
	a.collision.RunPlan(ctx, d)
	a.board.RunPlan(ctx, d)
	a.interiors.RunPlan(ctx, d)
	a.topography.RunPlan(ctx, d)
	a.nav.RunPlan(ctx, d)
	a.driving.RunPlan(ctx, d)
	a.selection.RunPlan(ctx, d)
	a.cameras.RunPlan(ctx, d)
	a.players.RunPlan(ctx, d)
	ctx.Sync()
}
