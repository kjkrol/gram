package world_test

import (
	"testing"

	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/plugins/cameras"
	"github.com/kjkrol/gram/plugins/world"
)

// the world imports no cameras: its lever is checked against their contract here
var _ cameras.Lever = world.DetailLever{}

func TestBodies_TheirReachIsSavedWithTheGame(t *testing.T) {
	// the settings w saved, loaded into a world new
	loaded := func(w *world.Plugin) *world.Plugin {
		blob := *w.Serializable().Persisted()[0].(*[]byte)
		l := world.NewPlugin(testWorldConfig())
		*l.Serializable().Persisted()[0].(*[]byte) = blob
		l.Restore()
		return l
	}
	saved := world.NewPlugin(testWorldConfig())
	saved.Write().Coarsen(world.BodiesFeature, 1)
	saved.Write().FollowBudget(world.BodiesFeature, false)
	still := func(l *world.Plugin) bool {
		return l.Res.Settings.Features[world.BodiesFeature].Still
	}
	if l := loaded(saved); l.Read(0).BodiesReach() != lod.L2 || !still(l) {
		t.Errorf("loaded, the bodies reach L%d, still %v; want L2 and still, as saved",
			l.Read(0).BodiesReach(), still(l))
	}
	if l := loaded(world.NewPlugin(testWorldConfig())); l.Read(0).BodiesReach() != lod.L3 ||
		still(l) {
		t.Errorf("loaded of a save saying nothing, the bodies reach L%d, still %v; want L3, "+
			"following the frame budget", l.Read(0).BodiesReach(), still(l))
	}
}
