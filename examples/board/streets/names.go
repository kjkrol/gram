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
	WoodKind   = "wood"
	OakKind    = "oak"
	PineKind   = "pine"
)

const (
	WoodRole    = "wood"
	BuilderRole = "builder"
)

const PlayerSide = "player"

// the models the level's bridges are baked of
const (
	PierModel = "pier"
	RailModel = "rail"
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
