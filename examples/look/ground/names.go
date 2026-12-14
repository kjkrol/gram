package main

const (
	LookGroundStage = "look-ground"
	MainScene       = "main"
)

// the roads the level's table tells and the road tool lays, the lesser first: each drawn from
// afar by its rank, the main road from farthest off
const (
	ResidentialHighway = "residential"
	SecondaryHighway   = "secondary"
	PrimaryHighway     = "primary"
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
