package main

import (
	"embed"
	"image"
	"image/jpeg"
	"log"

	"github.com/kjkrol/gram/plugins/topography/painter"
)

// Poly Haven's, CC0, each 512 px of a 1k diffuse: the meadow withered_grass, leafy_grass,
// grass_ground and sparse_grass; the ploughed earth dirt_aerial_03, farm_soil and
// brown_mud_dry; the sand aerial_beach_01, aerial_beach_02, dense_sand and sand_01; the road
// coast_sand_01, gravel_floor and rocky_trail; the rock aerial_rocks_02, rock_surface and
// rock_face_03; the wood's floor aerial_wood_snips, forest_leaves_02 and forest_leaves_04. The
// ploughed earth's middle tier is calmed, whose patches would ripple across the valley.
//
//go:embed textures/*.jpg
var textures embed.FS

// the sides of the tiles, metres: a middle tier's as wide as its aerial photographs show, a
// close one's as wide as a photograph taken standing
const (
	closeSide  = 2
	meadowSide = 15
	fieldSide  = 20
	sandSide   = 20
	roadSide   = 15
	rockSide   = 25
	floorSide  = 20
)

// how high the close tiles stand in relief, metres: a pixel twice as bright as its tile's mean
// so high over it, a black one as deep
const (
	grassRelief  = 0.02
	clodsRelief  = 0.03
	sandRelief   = 0.005
	gravelRelief = 0.02
	rockRelief   = 0.02
	litterRelief = 0.02
)

// details is the texture over each kind of ground: a middle tier seen from above and a close
// one round the hero's feet in relief, each of the tiles named.
func details() map[string]painter.Detail {
	return map[string]painter.Detail{
		MeadowCell: {
			Middle: mottled(tier(meadowSide, "meadow-withered", "meadow-leafy")),
			Close: raised(grassRelief,
				tier(closeSide, "meadow-leafy", "meadow-ground", "meadow-sparse")),
		},
		PloughedCell: {
			Middle: tier(fieldSide, "ploughed-middle"),
			Close:  raised(clodsRelief, tier(closeSide, "ploughed-soil", "ploughed-clods")),
		},
		SandCell: {
			Middle: tier(sandSide, "sand-middle", "sand-beach"),
			Close:  raised(sandRelief, tier(closeSide, "sand-dense", "sand-fine")),
		},
		RoadCell: {
			Middle: tier(roadSide, "road-middle"),
			Close:  raised(gravelRelief, tier(closeSide, "road-gravel", "road-stones")),
		},
		RockCell: {
			Middle: tier(rockSide, "rock-middle"),
			Close:  raised(rockRelief, tier(closeSide, "rock-surface", "rock-face")),
		},
		WoodCell: {
			Middle: tier(floorSide, "wood-middle"),
			Close:  raised(litterRelief, tier(closeSide, "wood-leaves", "wood-needles")),
		},
	}
}

// tier is the pictures named laid side metres across
func tier(side float32, names ...string) painter.Tier {
	t := painter.Tier{Side: scale.Units(side)}
	for _, name := range names {
		t.Tiles = append(t.Tiles, painter.Tile{Image: texture(name)})
	}
	return t
}

// mottled is t keeping as much of its tiles' own colours from afar as the meadow does: a
// mosaic of drier and greener patches across the valley
func mottled(t painter.Tier) painter.Tier {
	t.Mottle = 0.6
	return t
}

// raised is t in a relief of metres
func raised(metres float32, t painter.Tier) painter.Tier {
	t.Relief = scale.Units(metres)
	return t
}

func texture(name string) image.Image {
	f, err := textures.Open("textures/" + name + ".jpg")
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()
	img, err := jpeg.Decode(f)
	if err != nil {
		log.Fatalf("textures/%s.jpg: %v", name, err)
	}
	return img
}
