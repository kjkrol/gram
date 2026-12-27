// Package addresses writes a level's addresses over its world as a map does: the names of its
// streets along them and the numbers of its houses by their doors, each a setting.
//
// # Plugin
//
// NewPlugin takes the features of a level's map: a road's line tagged name is a street, a
// building tagged addr:housenumber with an entrance on its outline a numbered house. A name
// is written where it fits the stretch of its street the camera shows, the greater streets
// first, a number once its door shows large enough; neither is laid over another, and no name
// is written before a camera riding a unit, behind it or inside it. A game has both hidden
// till it says ShowStreets and ShowNumbers.
//
// Before a camera riding a unit [Plugin.Address] says where the unit stands instead, a label
// for the scene to place: the street nearest it and the number of the door it stands before.
//
// # Vocabulary
//
// Commands, a player's: [Streets] and [Numbers], the settings screen's.
package addresses
