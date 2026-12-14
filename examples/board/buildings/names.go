package main

const (
	GrassCell  = "grass"
	StreetCell = "street"
	BuiltCell  = "built"

	CottageKind   = "cottage"
	TownhouseKind = "townhouse"
	HallKind      = "hall"
	ChapelKind    = "chapel"
	ShedKind      = "shed"
	VillageKind   = "village"
	HeroKind      = "hero"
	LanternKind   = "lantern"

	VillageRole = "village"
	DoorRole    = "door"
	HandyRole   = "handy"

	// what the street lies in the world as, for the houses' doors
	StreetOutline = "street"

	OpenEf       = "open"          // a door swung open
	SwingingEf   = "swinging"      // a door on its way, not turned again till it rests
	BarredEf     = "barred"        // a door something stands before
	ReachingEf   = "reaching"      // the hero's hand out for a door
	AtShutDoorEf = "at a door"     // the hero by a shut door he may open
	AtOpenDoorEf = "at an opening" // the hero by an open door

	UseCmd = "use"

	HeroName   = "hero"
	PlayerSide = "player"

	BoardBuildingsStage = "board-buildings"
	MainScene           = "main"
)
