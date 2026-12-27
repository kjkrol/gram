package site

import (
	"math"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
)

// banksBy are the banks of edges, each with its platform on its left, as steep as slope
func banksBy(slope float64, edges ...bankEdge) *terraceBanks {
	b := &terraceBanks{by: map[[2]int32][]int32{}, slope: slope}
	for _, e := range edges {
		b.add(e, nil)
	}
	b.order()
	return b
}

func TestABankMeetsItsPlatformsTopAtTheEdgeAndTheGroundAtItsFoot(t *testing.T) {
	b := banksBy(0.5, bankEdge{xy{0, 0}, xy{10, 0}, 1.5, 1.5})
	for _, c := range []struct{ y, want float64 }{{0, 1.5}, {-1, 1}, {-2, 0.5}, {-3, 0}, {-6, 0}} {
		if got := b.at(xy{5, c.y}); math.Abs(got-c.want) > 1e-9 {
			t.Errorf("%v m from the edge the ground raised %v, want %v", -c.y, got, c.want)
		}
	}
	sunk := banksBy(0.5, bankEdge{xy{0, 0}, xy{10, 0}, -1, -1})
	if got := sunk.at(xy{5, -1}); math.Abs(got+0.5) > 1e-9 {
		t.Errorf("a metre from a sunk platform's edge the ground sunk %v, want -0.5", got)
	}
}

func TestABankIsContinuousAndNoSteeperThanItsSlope(t *testing.T) {
	// a raised platform, a sunk one 3 m across from it and a corner of a higher one
	b := banksBy(0.5,
		bankEdge{xy{0, 0}, xy{10, 0}, 2, 1.5},
		bankEdge{xy{10, -3}, xy{0, -3}, -1, -0.5},
		bankEdge{xy{12, -6}, xy{12, 4}, 3.5, 3.5})
	const h = 0.05
	for x := -4.0; x < 16; x += 0.37 {
		for y := -8.0; y < 6; y += 0.41 {
			z := b.at(xy{x, y})
			for _, d := range []xy{{h, 0}, {0, h}} {
				if dz := math.Abs(b.at(xy{x, y}.add(d)) - z); dz > 0.5*h+1e-9 {
					t.Fatalf("at %v the ground rises %v over %v m", xy{x, y}, dz, h)
				}
			}
		}
	}
}

func TestABankTooNarrowForItsStepLeavesTheRemainderAsOneWall(t *testing.T) {
	// 2 m over the ground facing 1 m under it 3 m away: 3 m to fall, 1.5 m of it banked
	b := banksBy(0.5, bankEdge{xy{0, 0}, xy{10, 0}, 2, 2},
		bankEdge{xy{10, -3}, xy{0, -3}, -1, -1})
	high, low := 2-b.at(xy{5, 0}), b.at(xy{5, -3})+1
	if math.Abs(high-1.5) > 1e-9 || math.Abs(low) > 1e-9 {
		t.Errorf("walls of %v at the raised edge and %v at the sunk one, want 1.5 at the one"+
			" farther from the ground and none at the other", high, low)
	}
	if mid := b.at(xy{5, -1.5}); math.Abs(mid+0.25) > 1e-9 {
		t.Errorf("halfway the ground raised %v, want -0.25 on the sunk one's bank", mid)
	}
}

func TestTheGroundKeepsItsOwnHeightAlongARoadsEdge(t *testing.T) {
	// a platform 3 m over the ground 3 m from a road's edge
	b := banksBy(0.5, bankEdge{xy{0, 0}, xy{10, 0}, 3, 3},
		bankEdge{a: xy{10, -3}, b: xy{0, -3}})
	if got := b.at(xy{5, -3}); math.Abs(got) > 1e-9 {
		t.Errorf("the ground at the road's edge raised %v, want its own", got)
	}
	if got := b.at(xy{5, 0}); math.Abs(got-1.5) > 1e-9 {
		t.Errorf("the ground at the platform's edge raised %v, want 1.5 under a wall of 1.5", got)
	}
}

func TestARoadsEdgesAreTheOnesItsBandsDoNotShare(t *testing.T) {
	street := stripOf(0, 20, -4, 0, func(xy) float64 { return 0 })
	rims := rimsOf(street)
	long := 0.0
	for _, e := range rims {
		long += e[1].sub(e[0]).len()
	}
	if math.Abs(long-48) > 1e-6 {
		t.Errorf("%d edges %v m long round a street 20 m by 4, want its outline's 48", len(rims),
			long)
	}
}

func TestAPocketBetweenTwoRaisedPlatformsIsBankedFromBothNoWall(t *testing.T) {
	b := banksBy(0.5, bankEdge{xy{0, 0}, xy{10, 0}, 1.5, 1.5},
		bankEdge{xy{10, -4}, xy{0, -4}, 1, 1})
	if got := b.at(xy{5, 0}); math.Abs(got-1.5) > 1e-9 {
		t.Errorf("the higher one's edge stands %v over the ground, want its 1.5", got)
	}
	if got := b.at(xy{5, -4}); math.Abs(got-1) > 1e-9 {
		t.Errorf("the lower one's edge stands %v over the ground, want its 1", got)
	}
	if got := b.at(xy{5, -2.5}); math.Abs(got-0.25) > 1e-9 {
		t.Errorf("the pocket's bottom raised %v, want where the banks meet 0.25", got)
	}
}

func TestOnlyTheEdgesFacingTheOpenGroundAreBanked(t *testing.T) {
	// a street along the houses' south side, the ground rising steeply across it
	g := func(at geom.Vec) float32 { return 0.2 * at.Y }
	o := housesOn(g)
	o.Beds = nil
	street := stripOf(30, 100, -12, -4, func(p xy) float64 { return 0.2 * p.y })
	st := &terraceState{}
	t0 := terracesOf(o.Buildings, street, g, terraceRuleOf(TerraceRule{}))
	st.plots, st.platforms, st.tops = t0.plots, t0.platforms, topsOf(t0.platforms)
	b := banksOf(st, apronsAt{}, nil, g, 0.5)
	if b == nil || len(b.edges) == 0 {
		t.Fatal("no bank beside the platforms")
	}
	for _, e := range b.edges {
		if e.a.y < -4+1e-3 && e.b.y < -4+1e-3 {
			t.Errorf("a bank along the street from %v to %v", e.a, e.b)
		}
	}
}

func TestTheWallsToTheOpenGroundStandForWhatTheBankCannotTake(t *testing.T) {
	g := func(at geom.Vec) float32 { return 0.2 * at.X }
	// metres of wall to the open ground higher than 0.3 m, and the tallest
	walled := func(r TerraceRule) (long, most float64) {
		o := housesOn(g)
		o.Terrace(g, r)
		for k, tr := range o.Terraces {
			for _, w := range tr.Walls {
				a, b := xyOf(w.A), xyOf(w.B)
				past := a.add(b).mul(0.5).add(b.sub(a).unit().left().mul(-0.1))
				other := false
				for j, o := range o.Terraces {
					other = other || j != k && inside(xys(o.Rings[0]), past)
				}
				h := float64(max(w.High[0]-w.Low[0], w.High[1]-w.Low[1])) - terraceSkirt
				if !other && h > 0.3 {
					long, most = long+b.sub(a).len(), max(most, h)
				}
			}
		}
		return long, most
	}
	bare, high := walled(TerraceRule{})
	if bare == 0 {
		t.Fatal("no wall to the open ground unbanked")
	}
	banked, left := walled(TerraceRule{Bank: 0.5})
	t.Logf("walls over 0.3 m: %.1f m up to %.2f unbanked, %.1f m up to %.2f banked", bare, high,
		banked, left)
	if banked > bare/4 {
		t.Errorf("%.1f m of wall over 0.3 m left banked, %.1f m unbanked", banked, bare)
	}
	// a wall's foot on the open ground follows the bank as the ground's points along it stand
	o := housesOn(g)
	o.Terrace(g, TerraceRule{Bank: 0.5})
	for k, tr := range o.Terraces {
		for _, w := range tr.Walls {
			a, b := xyOf(w.A), xyOf(w.B)
			past := a.add(b).mul(0.5).add(b.sub(a).unit().left().mul(-0.1))
			other := false
			for j, o := range o.Terraces {
				other = other || j != k && inside(xys(o.Rings[0]), past)
			}
			if l := b.sub(a).len(); !other && l > bankApart+1e-6 {
				t.Errorf("a wall to the open ground %v long from %v to %v", l, w.A, w.B)
			}
		}
	}
}

func TestAPlotLeftOnTheGroundBesideARaisedPlatformIsPavedOnItsBank(t *testing.T) {
	// gentle ground under the first house, a steep rise under the others
	g := func(at geom.Vec) float32 {
		if at.X < 58 {
			return 0.02 * at.X
		}
		return 0.02*58 + 0.4*(at.X-58)
	}
	o := housesOn(g)
	o.Terrace(g, TerraceRule{Natural: 0.5, Bank: 0.5})
	st := o.kept.state
	natural := 0
	for _, p := range st.plots {
		if p.natural {
			natural++
		}
	}
	if natural == 0 || len(o.Terraces) == 0 {
		t.Fatalf("%d plots left on the ground and %d platforms, want both", natural,
			len(o.Terraces))
	}
	met := 0
	for _, a := range o.Aprons[:natural] {
		for _, ring := range a.Rings {
			for _, v := range ring {
				for _, tr := range o.Terraces {
					if edgeDist(xys(tr.Rings[0]), xyOf(v)) > 1e-3 {
						continue
					}
					if step := math.Abs(float64(tr.Height(v) - g(v))); step > terraceBankMost {
						continue
					}
					met++
					if d := a.Height(v) - tr.Height(v); math.Abs(float64(d)) > 0.02 {
						t.Errorf("a plot's paving at %v stands %v off the platform's top", v, d)
					}
				}
			}
		}
	}
	if met == 0 {
		t.Error("no corner of a plot's paving on a platform's edge")
	}
}
