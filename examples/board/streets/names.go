package main

const (
	StreetsStage = "board-streets"
	MainScene    = "main"
)

const (
	WalkerKind = "walker"
	BridgeKind = "bridge"
	TunnelKind = "tunnel"
	HouseKind  = "house"
	BarnKind   = "barn"
	ShedKind   = "shed"
	// the houses standing as models, each its rooms on cells of their own
	CabinKind     = "cabin"
	FarmhouseKind = "farmhouse"
	TowerKind     = "tower"
	WoodKind      = "wood"
	OakKind       = "oak"
	PineKind      = "pine"
)

const (
	WoodRole    = "wood"
	BuilderRole = "builder"
)

const PlayerSide = "player"

// what the level's map tags the buildings standing as models
const (
	CabinTag     = "cabin"
	FarmhouseTag = "farmhouse"
	TowerTag     = "tower"
)

// the models the level's bridges are baked of, and its houses standing as models, whose rooms
// are baked a cell each
const (
	PierModel      = "pier"
	RailModel      = "rail"
	CabinModel     = "cabin"
	FarmhouseModel = "farmhouse"
	TowerModel     = "tower"
)

// the kinds of road the road tool lays, sections of the level's table
const (
	StreetHighway = "street"
	AvenueHighway = "avenue"
	DualHighway   = "dual"
	TrackHighway  = "track"
	RoadHighway   = "road"
	PlainHighway  = "plain"
	WalkHighway   = "pedestrian"
)

// the kinds of the level's cells: the board's (mosaic/site's), then the ground's own and the
// sea's, as the level numbers them
const (
	LaneCell       = "lane"
	PavementCell   = "pavement"
	VergeCell      = "verge"
	MiddleCell     = "middle"
	SectorCell     = "sector"
	IslandCell     = "island"
	BankCell       = "bank"
	SeparatorCell  = "separator"
	IsletCell      = "islet"
	SquareCell     = "square"
	PedestrianCell = "pedestrian"
	FootwayCell    = "footway"
	GreenCell      = "green"
	TrackCell      = "track"
	CrossingCell   = "crossing"
	StepsCell      = "steps"
	CarParkCell    = "car park"
	BuildingCell   = "building"
	GroundCell     = "ground"
	SeaCell        = "sea"
)
