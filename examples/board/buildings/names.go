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
	MillKind      = "mill"
	WellKind      = "well"
	FountainKind  = "fountain"
	CabinKind     = "cabin"
	LodgeKind     = "lodge"
	FarmhouseKind = "farmhouse"
	TowerKind     = "tower"
	HutKind       = "hut"
	FlatsKind     = "flats"
	TenementKind  = "tenement"
	VillageKind   = "village"
	HeroKind      = "hero"
	VillagerKind  = "villager"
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

	// the clip of the mill's file its sails go round in
	TurnClip = "Turn"

	HeroName   = "hero"
	PlayerSide = "player"

	BoardBuildingsStage = "board-buildings"
	MainScene           = "main"
)
