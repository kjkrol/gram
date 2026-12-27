// Package mapfile reads a map kept in files, in metres: a manifest, the ground's heights as an
// image and what lies on the ground as GeoJSON, whole or cut into tiles. It is the geography a
// board lays itself by, whichever its grid; the format is README.md's.
//
// # File
//
// [Load] reads a [File]: its [Heights], its [Feature]s with their places turned to the
// world's, y down, each of a [Kind] by its tags, the parts of the manifest that are a reader's
// own ([File.Part]) and its roads as [Road]s from [Meeting] to meeting ([File.Network]), with
// the tags the board's rules read of them ([Keys]), how deep its sea lies, told to the
// picture alone ([Sea]), and the land within its coastlines ([Land]). [Footprints] are the
// buildings among its features: the rectangle of each area tagged building, its storeys and
// its door, a point tagged entrance on its outline, and how a model standing in one is turned
// to open its own door there ([Footprint.Facing]); an area of no rectangle keeps its outline
// ([Footprint.Ring]) and every entrance on it ([Footprint.Doors]).
//
// # Tiles
//
// [Cut] writes a map as tiles of two tiers, the map as it is and its [Overview], each kind
// where it belongs, which Load reads alike: heights as a place is asked for, features by
// [File.Within].
//
// # Board
//
// A [Board] laid over a level ahead by a map maker is kept in its tiles by [CutBoard]: its
// points, each of a group the level's, and what each group is, with the version of the rules
// that laid it. [File.BoardWithin] reads it a tile at a time, refusing a board of other rules;
// [KeepBoardHeights] tells a tile's points their heights anew, the board otherwise as it was.
//
// # Ground
//
// What a board's ground is drawn and played by, baked once, is kept in its tiles beside the
// board: a tile's [Cell]s of the game's, middles, outlines, strips' lines, neighbours and the
// stretches of edge they share, one portal a pair with its width and its feet ([KeepCells],
// [File.CellsOf]), and its [Ground], meshes a sector and the levels each is drawn at in the
// layout a GPU draws them in ([KeepGround], [File.GroundOf], [Ground.Read], [PackVertex]); the
// manifest says the tolerances they were drawn at and the tiers keeping the ground told from
// afar, a step a tier ([KeepGrounded], [File.GroundKept], [File.AfarTiers]). A tile
// of the overview keeps the pieces of the lines of roads and open water drawn from afar
// ([LinePiece], [KeepLines], [File.LinesOf]), the manifest saying it does ([KeepLined],
// [File.LinesKept]), and the [Storey]s of the cells under the roads off the ground, their
// ways and where they lead ([KeepStoreys], [File.StoreysOf], [KeepStoreyed],
// [File.StoreysKept]), the manifest saying where the ground lays the floors of their tubes
// ([File.TubesFloored]), each such floor's vertices lying under the ground
// ([GroundVertex.Under]).
package mapfile
