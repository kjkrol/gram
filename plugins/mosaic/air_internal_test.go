package mosaic

import (
	"testing"

	"github.com/kjkrol/gram/camera"
	"github.com/kjkrol/gram/control"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/atmosphere/air"
	"github.com/kjkrol/gram/plugins/cameras"
	"github.com/kjkrol/gram/plugins/light"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/gram/render"
	"github.com/kjkrol/gram/render/gputest"
)

// the atmosphere's sky handing the frame its sun and, where there is one, its weather
type skyOver struct {
	sun     light.Distant
	weather *air.Weather
}

func (s skyOver) DrawnAir() air.Weather {
	if s.weather == nil {
		return air.Weather{}
	}
	return *s.weather
}

func (s skyOver) Compose(f *render.Frame, _ camera.Camera) {
	s.sun.Frame(f)
	if s.weather != nil {
		s.weather.Frame(f, s.sun, 0, 0)
	}
}

const shotWidth, shotHeight = 512, 384

// underTheSky is a level ground of a grey 200 seen from above, its left third of a kind
// taking the lamps alone and the rest of one taking every shade, drawn by draw under sky's
// sun and weather into pix
func underTheSky(t *testing.T, sky skyOver) (p *Plugin, cam camera.Camera,
	draw func(pix []byte)) {
	w := world.NewPlugin(world.Config{
		Space:    world.SpaceCfg{Width: 4096, Height: 4096},
		Entities: world.EntitiesCfg{MaxCount: 1, MinSize: 1, MaxSize: 8},
		Heights:  true,
	})
	p = NewPlugin(w, Map{}, Config{})
	p.WithAtmosphere(sky)
	cam = cameras.NewPlugin(w, cameras.Config{}).Write().New(cameras.FromAbove, camera.Config{})
	cam.SetViewport(shotWidth, shotHeight)
	x0, y0 := cam.FromScreen(-8, -8)
	x1, y1 := cam.FromScreen(shotWidth+8, shotHeight+8)
	split, _ := cam.FromScreen(shotWidth/3, 0)
	grey := float32(200) / 255
	var tris []float32
	quad := func(xa, xb float32, taken render.Taking) {
		for _, c := range [2][3][2]float32{
			{{xa, y0}, {xb, y0}, {xa, y1}},
			{{xb, y0}, {xb, y1}, {xa, y1}},
		} {
			for _, v := range c {
				tris = append(tris, v[0], v[1], 0, grey)
			}
			for range 3 {
				tris = append(tris, 0, 0, 1, float32(takenOf(taken)))
			}
		}
	}
	quad(x0, split, render.TakesLamps)
	quad(split, x1, 0)
	p.renderer.shown[0] = covering(tris)
	t.Cleanup(p.renderer.shown[0].kept.Release)
	screen := render.NewImage(shotWidth, shotHeight)
	return p, cam, func(pix []byte) {
		p.renderer.Publish()
		p.renderer.Swap()
		render.NewComposer(p.renderer, sky).DrawWorld(screen, cam)
		screen.ReadPixels(pix)
	}
}

func TestTheCloudsShadowsLieOnTheGroundAndGoWithTheirDrift(t *testing.T) {
	gputest.Need(t)
	weather := air.Weather{Clouds: 0.7, Drift: [2]float32{130, -40},
		Bases: air.Bases(world.Scale{}), HighShade: true, ShadeGround: true}
	sun := light.Distant{Dir: [3]float32{0, 0, 1}, Strength: 1}
	_, cam, draw := underTheSky(t, skyOver{sun: sun, weather: &weather})
	before := make([]byte, 4*shotWidth*shotHeight)
	draw(before)
	darkest, clear := 255, 0
	for i := 0; i < len(before); i += 4 {
		if x := i / 4 % shotWidth; x < shotWidth/3-1 {
			if before[i] != 200 {
				t.Fatalf("the ground taking no clouds' shadow is %d at (%d, %d), want 200",
					before[i], x, i/4/shotWidth)
			}
			continue
		} else if x <= shotWidth/3+1 {
			continue
		}
		darkest = min(darkest, int(before[i]))
		if before[i] == 200 {
			clear++
		}
	}
	// the thickest cloud takes half the sun: 200 down to 100 at most
	if darkest > 150 || darkest < 99 || clear == 0 {
		t.Errorf("under clouds the ground's grey 200 is %d at its darkest with %d pixels clear, "+
			"want patches down towards 100 and clear ground between", darkest, clear)
	}
	// the wind carries the clouds 64 world units east: their shadows go with them
	const by = 64
	weather.Drift[0] += by
	after := make([]byte, 4*shotWidth*shotHeight)
	draw(after)
	ax, _ := cam.FromScreen(0, 0)
	bx, _ := cam.FromScreen(1, 0)
	shift := int(f32.Round(by / (bx - ax)))
	same, all := 0, 0
	for y := range shotHeight {
		for x := shotWidth/3 + 2; x+shift < shotWidth; x++ {
			was, now := int(before[4*(y*shotWidth+x)]), int(after[4*(y*shotWidth+x+shift)])
			if was-now <= 2 && now-was <= 2 {
				same++
			}
			all++
		}
	}
	if same < all*99/100 {
		t.Errorf("%d of %d pixels shaded as %d pixels west of them were before the clouds "+
			"moved, want the shadows gone with the clouds", same, all, shift)
	}
}

func TestWithoutTheCloudsOrTheAirTheGroundIsLitAsEver(t *testing.T) {
	gputest.Need(t)
	sun := light.Distant{Dir: [3]float32{0, 0, 1}, Strength: 1}
	for _, sky := range []skyOver{
		{sun: sun},
		{sun: sun, weather: &air.Weather{Bases: air.Bases(world.Scale{}), ShadeGround: true}},
		{sun: sun, weather: &air.Weather{Clouds: 0.7, Bases: air.Bases(world.Scale{})}},
	} {
		_, _, draw := underTheSky(t, sky)
		pix := make([]byte, 4*shotWidth*shotHeight)
		draw(pix)
		for i := 0; i < len(pix); i += 4 {
			if pix[i] != 200 || pix[i+1] != 200 || pix[i+2] != 200 {
				t.Fatalf("under %+v pixel %d is %v, want the grey 200 untouched", sky.weather,
					i/4, pix[i:i+3])
			}
		}
	}
}

func TestTheAirHazesTheGroundOnlyWhenAsked(t *testing.T) {
	gputest.Need(t)
	const sight = 6000
	weather := air.Weather{Sight: sight, Bases: air.Bases(world.Scale{})}
	sun := light.Distant{Dir: [3]float32{0, 0, 1}, Strength: 1}
	p, _, draw := underTheSky(t, skyOver{sun: sun, weather: &weather})
	pix := make([]byte, 4*shotWidth*shotHeight)
	draw(pix)
	if pix[0] != 200 || p.Read(0).Hazes() {
		t.Fatalf("the ground is %d, hazed %v, before the haze is asked for: want 200, clear",
			pix[0], p.Read(0).Hazes())
	}
	p.Write().SetHaze(true)
	draw(pix)
	// from above the air from the ground up to the high clouds' base, along the sight straight
	// down, hides 1 − e^(−base/sight) of the ground behind the fog
	h := 1 - f32.Exp(-air.Bases(world.Scale{})[air.High]/sight)
	fog := air.Overcast(sun.AmbientLight(), 0)
	for c := range 3 {
		want := (1-h)*200 + h*fog[c]*255
		if got := float32(pix[4*(shotHeight/2*shotWidth+shotWidth/2)+c]); f32.Abs(got-want) > 2 {
			t.Errorf("hazed, the ground's channel %d is %v, want %v", c, got, want)
		}
	}
	p.Write().SetHaze(false)
	draw(pix)
	if pix[0] != 200 {
		t.Errorf("the haze let go, the ground is %d, want 200", pix[0])
	}
}

func TestTheHazeAloneOnTheSettingsScreen(t *testing.T) {
	w := world.NewPlugin(world.Config{
		Space:    world.SpaceCfg{Width: 1024, Height: 1024},
		Entities: world.EntitiesCfg{MaxCount: 1, MinSize: 1, MaxSize: 8},
		Heights:  true,
	})
	p := NewPlugin(w, Map{}, Config{})
	settings := p.Settings()
	if len(settings) != 1 {
		t.Fatalf("%d settings, want the haze alone", len(settings))
	}
	haze, ok := settings[0].(control.Switch)
	if !ok || haze.Label != "Haze over the ground" || haze.Section != control.Graphics {
		t.Fatalf("the setting is %#v, want the haze's switch under the graphics", settings[0])
	}
	if cmd, ok := haze.Set(true).(Haze); !ok || !cmd.On || len(p.DefaultBindings()) != 0 {
		t.Errorf("the switch builds %v, with %d keys bound; want Haze{On: true} and no key",
			haze.Set(true), len(p.DefaultBindings()))
	}
}
