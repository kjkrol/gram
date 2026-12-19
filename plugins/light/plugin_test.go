package light_test

import (
	"strings"
	"testing"
	"time"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/aabbworld/plane"
	"github.com/kjkrol/ceremony"
	"github.com/kjkrol/ceremony/command"
	"github.com/kjkrol/ceremony/comp"
	"github.com/kjkrol/ceremony/effect"
	"github.com/kjkrol/ceremony/host"
	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/camera"
	"github.com/kjkrol/gram/control"
	"github.com/kjkrol/gram/entity/kind"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/plugin"
	"github.com/kjkrol/gram/plugin/parallel"
	"github.com/kjkrol/gram/plugins/atmosphere/sky"
	"github.com/kjkrol/gram/plugins/cameras/cameratest"
	"github.com/kjkrol/gram/plugins/light"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/gram/render"
	"github.com/kjkrol/uid"
)

type installCtx struct {
	ecs     *goke.ECS
	pending []func() []goke.System
}

func (c *installCtx) UseModule(m goke.Module) {
	regSys := goke.SystemFn{OnInit: func(*goke.SysInit) { m.RegSystems(c.ecs) }}
	c.pending = append(c.pending, func() []goke.System { return append(m.SetupSystems(), regSys) })
}
func (c *installCtx) Setup(providers ...goke.SetupProvider) {
	for _, p := range providers {
		c.pending = append(c.pending, p.SetupSystems)
	}
}
func (c *installCtx) RegSys(factory func() goke.System) goke.Runnable {
	return c.ecs.RegSys(factory())
}
func (c *installCtx) ECS() *goke.ECS         { return c.ecs }
func (c *installCtx) Hosts(...host.Host)     {}
func (c *installCtx) Draws(...render.Source) {}
func (c *installCtx) Looks(func())           {}
func (*installCtx) Pool() *parallel.Pool     { return nil }

type spot struct{ x, y float32 }

// a level world 1000 a side with heights, lit by the plugin, tick a tick of both; after sets up
// after them
func litWorld(t *testing.T, cfg light.Config, define func(w *world.Plugin, p *light.Plugin),
	after ...goke.System) (w *world.Plugin, p *light.Plugin, tick func()) {
	t.Helper()
	return litWorldIn(t, levelWorld, cfg, define, after...)
}

var levelWorld = world.Config{
	Space:    world.SpaceCfg{Width: 1000, Height: 1000},
	Entities: world.EntitiesCfg{MaxCount: 16, MinSize: 4, MaxSize: 4},
	Heights:  true,
}

// litWorld in a world of wcfg
func litWorldIn(t *testing.T, wcfg world.Config, cfg light.Config,
	define func(w *world.Plugin, p *light.Plugin),
	after ...goke.System) (w *world.Plugin, p *light.Plugin, tick func()) {
	t.Helper()
	w = world.NewPlugin(wcfg)
	p = light.NewPlugin(w, cfg)
	if err := w.Carry(p); err != nil {
		t.Fatal(err)
	}
	if define != nil {
		define(w, p)
	}
	if err := w.Populate(); err != nil {
		t.Fatal(err)
	}
	ctx := &installCtx{ecs: goke.New()}
	for _, pl := range []plugin.Plugin{w, p} {
		if err := pl.Install(ctx); err != nil {
			t.Fatal(err)
		}
	}
	var systems []goke.System
	for _, produce := range ctx.pending {
		systems = append(systems, produce()...)
	}
	ctx.ecs.Setup(append(systems, after...)...)
	ctx.ecs.SetPlan(func(rc goke.RunCtx, d time.Duration) {
		w.RunPlan(rc, d)
		p.RunPlan(rc, d)
		rc.Sync()
		w.Write().Clock().Replay(rc, d)
	})
	return w, p, func() { ctx.ecs.Tick(time.Second / 60) }
}

// lightsOf publishes the light as the last tick left it: the lights of the frame drawn next
func lightsOf(w *world.Plugin, p *light.Plugin) *render.Lights {
	p.Publish()
	p.Swap()
	return w.Read(0).Lights()
}

// litAt is the light a frame through cam, lit as the last tick left the light, gives what stands
// at (x, y, z) taking take
func litAt(w *world.Plugin, p *light.Plugin, cam camera.Camera, x, y, z float32,
	take render.Taking) render.Illumination {
	lightsOf(w, p)
	var lit render.Illumination
	c := render.NewComposer(source(func(f *render.Frame) { lit = f.Lit(x, y, z, take) }))
	c.Light(w.Read(0).Lights)
	c.DrawWorld(nil, cam)
	return lit
}

func whole() camera.Camera { return cameratest.NewFromSpace(1000, 1000, 0) }

func lampKind(w *world.Plugin, name string, src light.Source) kind.Of[spot] {
	kind.Define[spot](w.Kinds(), name, kind.Spec{
		comp.Load(func(s spot) world.Position {
			return world.Position{AABB: plane.NewAABB(geom.NewVec(s.x-2, s.y-2), 4, 4)}
		}),
		comp.Const(world.Velocity{}),
		comp.Const(src),
	})
	return kind.Named[spot](w.Kinds(), name)
}

func TestPlugin_WithoutASunLightsEverythingWhiteAndCastsNoShadow(t *testing.T) {
	w, p, tick := litWorld(t, light.Config{}, nil)
	tick()
	lit := litAt(w, p, whole(), 500, 500, 0, 0)
	if lit.Light != (render.Light{1, 1, 1}) || lit.Takes != render.TakesAll {
		t.Errorf("the ground is lit %+v, want white, taking all", lit)
	}
	if _, ok := lightsOf(w, p).Sun.ShadowOf(geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(4, 4)),
		0, 0, nil); ok {
		t.Error("a world without a sun casts a shadow")
	}
}

func TestPlugin_ShinesTheScenesSunAndAnEffectOnItTurnsItsSource(t *testing.T) {
	var eclipse effect.Effect
	w, p, tick := litWorld(t, light.Config{}, func(w *world.Plugin, p *light.Plugin) {
		w.Write().Effects().Define("eclipse", effect.Spec{effect.Lasts(time.Hour),
			effect.Alter(func(s *light.Source) { s.Strength = 0.1 })})
		eclipse = w.Write().Effects().Named("eclipse")
	})
	p.WithDistant(light.Distant{Dir: [3]float32{0, 0, 1}, Strength: 0.6, Ambient: 0.3})
	tick()
	if got := litAt(w, p, whole(), 10, 10, 0, 0).Light[0]; !near(got, 0.9) {
		t.Errorf("under the scene's sun the ground is lit %v, want 0.9", got)
	}
	if !w.Write().Carrier().Put(command.Nobody, ceremony.Put(eclipse).On(p)) {
		t.Fatal("the world carries no command for the light plugin")
	}
	tick()
	tick()
	if got := p.Read(0).Distant().Strength; !near(got, 0.06) {
		t.Errorf("under the eclipse the sun is %v strong, want a tenth of 0.6", got)
	}
	w.Write().Carrier().Put(command.Nobody, ceremony.Take(eclipse).On(p))
	tick()
	tick()
	if got := p.Read(0).Distant().Strength; !near(got, 0.6) {
		t.Errorf("the eclipse over, the sun is %v strong, want 0.6 again", got)
	}
}

func TestPlugin_RefusesTwoDistantLights(t *testing.T) {
	_, p, tick := litWorld(t, light.Config{}, func(w *world.Plugin, p *light.Plugin) {
		kind.Define[spot](w.Kinds(), "star", kind.Spec{
			comp.Load(func(s spot) world.Position {
				return world.Position{AABB: plane.NewAABB(geom.NewVec(s.x, s.y), 4, 4)}
			}),
			comp.Const(world.Velocity{}),
			comp.Const(light.Source{Strength: 1, Ambient: 1}),
			comp.Const(light.Shining{Light: sky.DefaultSun}),
		})
		w.Write().Seed(kind.Named[spot](w.Kinds(), "star").Entry(spot{100, 100}))
	})
	p.WithDistant(sky.DefaultSun)
	defer func() {
		if msg, _ := recover().(string); !strings.Contains(msg, "two distant lights") {
			t.Errorf("two distant lights shining panic %q, want them refused", msg)
		}
	}()
	tick() // the light takes its sources as the tick ends
}

func TestPlugin_LampsLightWhatLiesInTheirReachFadingWithTheDistance(t *testing.T) {
	w, p, tick := litWorld(t, light.Config{}, func(w *world.Plugin, p *light.Plugin) {
		torch := lampKind(w, "torch", light.Source{Color: render.Light{1, 0.5, 0}, Strength: 2,
			Reach: 100})
		w.Write().Seed(torch.Entry(spot{500, 500}))
	})
	p.WithDistant(light.Distant{Dir: [3]float32{0, 0, 1}, Ambient: 0.5})
	tick()
	if lit := litAt(w, p, whole(), 500, 500, 0, 0); !near(lit.Lamps[0], 2) ||
		!near(lit.Lamps[1], 1) || !near(lit.Light[0], 2.5) {
		t.Errorf("at the torch the light is %+v, want the sky's 0.5 and the torch's 2, 1, 0", lit)
	}
	if lit := litAt(w, p, whole(), 550, 500, 0, 0); !near(lit.Lamps[0], 0.5) {
		t.Errorf("halfway to the torch's reach its light is %v, want a quarter of 2", lit.Lamps)
	}
	if lit := litAt(w, p, whole(), 650, 500, 0, 0); lit.Lamps != (render.Light{}) {
		t.Errorf("past the torch's reach its light is %v, want none", lit.Lamps)
	}
	if n := len(p.Read(0).Lamps()); n != 1 {
		t.Errorf("%d lamps, want the torch", n)
	}
}

func TestPlugin_LightsTheFrameByTheLampsReachingWhatTheCameraSees(t *testing.T) {
	w, p, tick := litWorld(t, light.Config{}, func(w *world.Plugin, p *light.Plugin) {
		torch := lampKind(w, "torch", light.Source{Strength: 1, Reach: 50})
		var entries []kind.Entry
		for i := range 10 {
			entries = append(entries, torch.Entry(spot{float32(50 + 90*i), 500}))
		}
		w.Write().Seed(entries...)
	})
	tick()
	cam := cameratest.NewFromSpace(1000, 1000, 0)
	cam.SetViewport(200, 200)
	cam.CenterOn(900, 500, 0)
	lit := lightsOf(w, p)
	c := render.NewComposer(source(func(*render.Frame) {}))
	c.Light(w.Read(0).Lights)
	c.DrawWorld(nil, cam)
	got := c.Uniforms()
	// the camera sees 800..1000 across: the lamps at 770 and 860 reach it
	if g := got["LampGrid"]; g[2] != 4 || g[3] != 2 {
		t.Errorf("the frame's lamps lie in cells %v wide, %v of them; want 4 wide, the three "+
			"reaching what the camera sees", g[2], g[3])
	}
	if len(lit.Lamps) != 10 || len(lit.Seen) != 0 {
		t.Errorf("%d lamps published, picked for %d cameras; want the ten, the world having no "+
			"camera", len(lit.Lamps), len(lit.Seen))
	}
}

type observer struct{ cam camera.Camera }

func (o observer) Observers(each func(cam camera.Camera)) { each(o.cam) }

func TestPlugin_PicksForACameraTheLampsItsLevelsShowShiningAndCasting(t *testing.T) {
	wcfg := levelWorld
	wcfg.Sectors = world.SectorsCfg{Buckets: 8}
	wcfg.LOD = lod.Ladder{Scales: [lod.Levels - 1]float32{0, 0, 0.8, 0.4, 0.2}}
	cam := cameratest.Showing(cameratest.NewFromSpace(1000, 1000, 0))
	cam.SetViewport(100, 100)
	w, p, tick := litWorldIn(t, wcfg, light.Config{LampShadows: true},
		func(w *world.Plugin, p *light.Plugin) {
			torch := lampKind(w, "torch", light.Source{Strength: 1, Reach: 50})
			w.Write().Seed(torch.Entry(spot{300, 500}), torch.Entry(spot{500, 500}),
				torch.Entry(spot{700, 500}))
			w.Write().NewView(cam)
			w.Write().Observe(observer{cam})
		})
	at := func(zoom float32) (shine, cast int) {
		t.Helper()
		cam.ZoomIn(zoom/cam.Zoom(), 0, 0)
		cam.CenterOn(500, 500, 0)
		tick()
		tick()
		lit := lightsOf(w, p)
		if len(lit.Seen) != 1 || lit.Seen[0].Camera != camera.Camera(cam) {
			t.Fatalf("the lamps are picked for %d cameras, want the world's one", len(lit.Seen))
		}
		return len(lit.Seen[0].Shine), len(lit.Seen[0].Cast)
	}
	if shine, cast := at(1); shine != 3 || cast != 3 {
		t.Errorf("seen in full, %d lamps shine and %d cast; want the three doing both", shine,
			cast)
	}
	if shine, cast := at(0.5); shine != 3 || cast != 0 {
		t.Errorf("seen coarsely, %d lamps shine and %d cast; want the three shining alone",
			shine, cast)
	}
	if shine, cast := at(0.25); shine != 0 || cast != 0 {
		t.Errorf("seen at the strategic scale, %d lamps shine and %d cast; want none", shine,
			cast)
	}
	p.Write().SetLampShadows(false)
	if shine, cast := at(1); shine != 3 || cast != 0 {
		t.Errorf("their shadows off, %d lamps shine and %d cast; want the three shining alone",
			shine, cast)
	}
	for level, want := range map[lod.Level]light.Casting{
		lod.L2:      light.Silhouette,
		lod.L3:      light.Patch,
		lod.L5:      light.Patch,
		lod.Omitted: light.NoShadow,
	} {
		if got := light.Lighting(p).Casting(level); got != want {
			t.Errorf("at L%d a thing casts %v at the most, want %v", level, got, want)
		}
	}
}

func TestPlugin_MarksEachEntityAsItsShadowSaysAndTheFrameLightsItSo(t *testing.T) {
	var lantern, plain kind.Of[spot]
	var base goke.Comp[world.Base]
	var q *goke.Query
	var p *light.Plugin
	joined := goke.SystemFn{OnInit: func(si *goke.SysInit) {
		qb := si.NewQueryBuilder(&base)
		light.Lighting(p).Join(qb)
		q = qb.Build()
	}}
	w, _, tick := litWorld(t, light.Config{}, func(w *world.Plugin, pl *light.Plugin) {
		p = pl
		lantern = lampKind(w, "lantern", light.Source{Strength: 1, Reach: 100})
		kind.Define[spot](w.Kinds(), "plain", kind.Spec{
			comp.Load(func(s spot) world.Position {
				return world.Position{AABB: plane.NewAABB(geom.NewVec(s.x, s.y), 4, 4)}
			}),
			comp.Const(world.Velocity{}),
			comp.Const(light.Shadow{Cast: light.NoShadow, Take: render.Shines}),
		})
		plain = kind.Named[spot](w.Kinds(), "plain")
		w.Write().Seed(lantern.Entry(spot{500, 500}), plain.Entry(spot{500, 520}))
	}, joined)
	p.WithDistant(light.Distant{Dir: [3]float32{0, 0, 1}, Ambient: 0.5})
	tick()
	seen := 0
	for q.All(); q.Next(); {
		cur := q.Cursor()
		for i := range cur.IDs {
			box := base.Slice(cur)[i].Pos.AABB
			mark := light.Lighting(p).Mark(cur, i)
			lit := litAt(w, p, whole(), float32(box.TopLeft.X+box.Size.X/2),
				float32(box.TopLeft.Y+box.Size.Y/2), 0, mark.Take)
			if box.TopLeft.Y == 520 { // the plain one
				if mark.Cast != light.NoShadow || lit.Takes != 0 || lit.Lamps != (render.Light{}) ||
					lit.Light != (render.Light{1, 1, 1}) {
					t.Errorf("what shines is lit %+v, want white, taking nothing", lit)
				}
			} else if lit.Takes != render.TakesAll || !near(lit.Lamps[0], 1) {
				t.Errorf("the lantern is lit %+v, want it taking all, the lamp's light on it", lit)
			}
			seen++
		}
	}
	if seen != 2 {
		t.Errorf("%d entities lit, want both", seen)
	}
}

func TestPlugin_CommandsSwitchTheShadowsCoarseAndTheLampsOff(t *testing.T) {
	w, p, tick := litWorld(t, light.Config{LampShadows: true}, nil)
	w.Write().Carrier().Put(command.Nobody, light.CoarseShadows{On: true})
	w.Write().Carrier().Put(command.Nobody, light.LampShadows{On: false})
	tick()
	if !p.Read(0).ShadowsCoarse() || p.Read(0).LampShadows() {
		t.Errorf(
			"switched: coarse %v, lamps casting %v; want coarse, none",
			p.Read(0).ShadowsCoarse(),
			p.Read(0).LampShadows(),
		)
	}
	lamps := p.Settings()[2].(control.Switch)
	if lamps.Get() {
		t.Error("the lamps' setting says on with none casting")
	}
	w.Write().Carrier().Put(command.Nobody, lamps.Set(true))
	tick()
	if !p.Read(0).LampShadows() || !lamps.Get() {
		t.Error("switched again, the lamps cast no shadows")
	}
	saved := p.Serializable().Persisted()
	_, q, _ := litWorld(t, light.Config{}, nil)
	loading := q.Serializable().Persisted()
	*loading[0].(*[]byte) = append([]byte(nil), *saved[0].(*[]byte)...)
	q.Restore()
	if !q.Read(0).ShadowsCoarse() || !q.Read(0).LampShadows() {
		t.Errorf("loaded: coarse %v, lamps %v; want what was saved", q.Read(0).ShadowsCoarse(),
			q.Read(0).LampShadows())
	}
	var lines []string
	p.Read(0).
		Reporter().
		Report(func(label, value string) { lines = append(lines, label+": "+value) })
	if len(lines) != 1 || lines[0] != "Light: sun 0.00\nlamps 0 of 0\nshadows of 0" {
		t.Errorf("the panel says %v", lines)
	}
}

func TestPlugin_AsksEveryKindToCastAPatchUnlessItSays(t *testing.T) {
	w, _, _ := litWorld(t, light.Config{}, nil)
	spec := w.Roster().Spec(world.EntityTemplate, comp.Const(world.Position{}))
	var got []light.Shadow
	for _, c := range spec {
		if s, ok := c.(comp.Template[light.Shadow]); ok {
			got = append(got, s.Resolve(nil))
		}
	}
	if len(got) != 1 || got[0] != (light.Shadow{Cast: light.Patch}) {
		t.Errorf("an entity's spec carries the shadows %v, want a Patch taking all", got)
	}
}

func TestPlugin_AsALeverOfTheFrameBudgetDropsTheLampsShadowsThenBakesCoarseAndBack(t *testing.T) {
	_, p, _ := litWorld(t, light.Config{LampShadows: true}, nil)
	rd, wr := p.Read(0), p.Write()
	if wr.Following() {
		t.Fatal("not adaptive, the shadows follow the frame budget")
	}
	wr.AdaptShadows(true)
	if !wr.Following() || !wr.Coarser() || rd.LampShadows() || rd.ShadowsCoarse() {
		t.Fatalf("coarser once: lamps %v, coarse %v; want the lamps' shadows gone first",
			rd.LampShadows(), rd.ShadowsCoarse())
	}
	if !wr.Coarser() || !rd.ShadowsCoarse() || wr.Coarser() {
		t.Fatalf("coarser twice: coarse %v; want the shadows coarse, then no further",
			rd.ShadowsCoarse())
	}
	if !wr.Finer() || rd.ShadowsCoarse() || rd.LampShadows() {
		t.Fatalf("finer once: coarse %v, lamps %v; want the shadows fine first",
			rd.ShadowsCoarse(), rd.LampShadows())
	}
	if !wr.Finer() || !rd.LampShadows() || wr.Finer() {
		t.Errorf("finer twice: lamps %v; want their shadows back, then no further",
			rd.LampShadows())
	}
}

func TestPlugin_LaysEachShelterInTheFrameAndMarksWhoStandsUnderIt(t *testing.T) {
	var base goke.Comp[world.Base]
	var q *goke.Query
	var p *light.Plugin
	joined := goke.SystemFn{OnInit: func(si *goke.SysInit) {
		qb := si.NewQueryBuilder(&base)
		light.Lighting(p).Join(qb)
		q = qb.Build()
	}}
	window := light.Opening{A: geom.NewVec(520, 490), B: geom.NewVec(520, 510), Bottom: 1, Top: 3}
	var roofID uid.UID64
	w, _, tick := litWorld(t, light.Config{}, func(w *world.Plugin, pl *light.Plugin) {
		p = pl
		shelter := light.Shelter{Sky: 0.4, Lamp: [3]float32{0.5, 0.4, 0.3}}
		shelter.Opens(window)
		kind.Define[spot](w.Kinds(), "roof", kind.Spec{
			comp.Load(func(s spot) world.Position {
				return world.Position{AABB: plane.NewAABB(geom.NewVec(s.x-20, s.y-20), 4, 4)}
			}),
			comp.Const(world.Velocity{}),
			comp.Const(world.Z{Altitude: 7, Height: 4}),
			comp.Const(shelter),
		})
		kind.Define[spot](w.Kinds(), "under", kind.Spec{
			comp.Load(func(s spot) world.Position {
				return world.Position{AABB: plane.NewAABB(geom.NewVec(s.x, s.y), 4, 4)}
			}),
			comp.Const(world.Velocity{}),
			comp.Load(func(spot) light.Sheltered { return light.Sheltered{In: roofID} }),
		})
		w.Write().Seed(kind.Named[spot](w.Kinds(), "roof").Entry(spot{500, 500}))
	}, joined)
	tick()
	for q.All(); q.Next(); {
		roofID = q.Cursor().IDs[0]
	}
	w.Write().Spawn(kind.Named[spot](w.Kinds(), "under").Entry(spot{510, 500}))
	tick()
	lit := lightsOf(w, p)
	if len(lit.Shelters) != 1 || lit.SheltersVersion == 0 {
		t.Fatalf("%d shelters laid at version %d, want the roof, laid", len(lit.Shelters),
			lit.SheltersVersion)
	}
	got, want := lit.Shelters[0], render.Shelter{Floor: 7, Sky: 0.4,
		Lamp: render.Light{0.5, 0.4, 0.3}, Openings: []render.Opening{{A: [2]float32{520, 490},
			B: [2]float32{520, 510}, Bottom: 1, Top: 3}}}
	if got.Floor != want.Floor || got.Sky != want.Sky || got.Lamp != want.Lamp ||
		len(got.Openings) != 1 || got.Openings[0] != want.Openings[0] {
		t.Errorf("the roof laid %+v, want %+v", got, want)
	}
	marked := false
	for q.All(); q.Next(); {
		cur := q.Cursor()
		for i := range cur.IDs {
			if base.Slice(cur)[i].Pos.TopLeft.X != 510 {
				continue
			}
			marked = true
			if m := light.Lighting(p).Mark(cur, i); m.Shelter != 1 || m.Cast != light.NoShadow {
				t.Errorf("the entity under the roof marked %+v, want under the first shelter, "+
					"casting none", m)
			}
		}
	}
	if !marked {
		t.Error("the entity under the roof was not spawned")
	}
	version := lit.SheltersVersion
	if lightsOf(w, p).SheltersVersion != version {
		t.Error("the shelters, unchanged, laid at a new version")
	}
}

func TestPlugin_TakesTheSheltersAnewAsTheyComeAndGoOrAsToldAndNotAQuietFrame(t *testing.T) {
	var roofs *goke.Query
	var roof goke.Comp[light.Shelter]
	held := goke.SystemFn{OnInit: func(si *goke.SysInit) {
		roofs = si.NewQueryBuilder(&roof).Build()
	}}
	window := light.Opening{A: geom.NewVec(520, 490), B: geom.NewVec(520, 510), Bottom: 1, Top: 3}
	w, p, tick := litWorld(t, light.Config{}, func(w *world.Plugin, _ *light.Plugin) {
		shelter := light.Shelter{Sky: 0.4, Lamp: [3]float32{0.5, 0.4, 0.3}}
		shelter.Opens(window)
		kind.Define[spot](w.Kinds(), "roof", kind.Spec{
			comp.Load(func(s spot) world.Position {
				return world.Position{AABB: plane.NewAABB(geom.NewVec(s.x-20, s.y-20), 4, 4)}
			}),
			comp.Const(world.Velocity{}),
			comp.Const(world.Z{Altitude: 7, Height: 4}),
			comp.Const(shelter),
		})
		w.Write().Seed(kind.Named[spot](w.Kinds(), "roof").Entry(spot{500, 500}))
	}, held)
	tick()
	lit := lightsOf(w, p)
	version, walks := lit.SheltersVersion, light.ShelterWalks(p)
	for range 3 {
		tick()
		lightsOf(w, p)
	}
	if light.ShelterWalks(p) != walks || lightsOf(w, p).SheltersVersion != version {
		t.Fatalf("quiet, the shelters were walked %d times more, laid at version %d after %d",
			light.ShelterWalks(p)-walks, lightsOf(w, p).SheltersVersion, version)
	}
	// its window shut in place, as a door shuts its opening: told, it is taken anew
	for roofs.All(); roofs.Next(); {
		roof.Slice(roofs.Cursor())[0].Openings[0].Top = 1
	}
	p.Write().Reshelter()
	tick()
	lit = lightsOf(w, p)
	if lit.SheltersVersion == version || lit.Shelters[0].Openings[0].Top != 1 {
		t.Errorf("told, the shelter laid at version %d with its window %v high, want it laid "+
			"anew, shut", lit.SheltersVersion, lit.Shelters[0].Openings[0].Top)
	}
	version = lit.SheltersVersion
	w.Write().Spawn(kind.Named[spot](w.Kinds(), "roof").Entry(spot{300, 300}))
	tick()
	if lit = lightsOf(w, p); len(lit.Shelters) != 2 || lit.SheltersVersion == version {
		t.Errorf("a second roof come, %d shelters laid at version %d after %d, want both anew",
			len(lit.Shelters), lit.SheltersVersion, version)
	}
}
