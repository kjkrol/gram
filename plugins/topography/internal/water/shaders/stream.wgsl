// Water running down its slope: ripples and flecks of foam carried by the current.

// RunningWater is water running over what it lies on at p: shine in red, lit of the sun reaching it
// as the fraction, how fast it runs in custom's x and y and, over a blended sprite, its weight and
// mark in z and w, so it shows only where the sprite does.
fn RunningWater(p: vec2<f32>, shine: f32, lit: f32, custom: vec4<f32>) -> vec4<f32> {
    return RunningWaterAt(p, shine, lit, custom, U.Pixel, U.Toward);
}

// RunningWaterAt is RunningWater where a pixel spans pixel world units, the eye lying toward:
// far off its ripples are as wide as shows, so a river is seen running from any distance.
fn RunningWaterAt(p: vec2<f32>, shine: f32, lit: f32, custom: vec4<f32>, pixel: f32,
    toward: vec3<f32>) -> vec4<f32> {
    var c = water(shine, lit, stream(p, custom.xy, pixel, toward, rippleSize, false));
    if custom.w > 50000.0 {
        c *= blended(custom.z, custom.w);
    }
    return c;
}

// RunningWaterOf is RunningWaterAt over a level's meshes, with ripples width world units wide
// (the lattice's where 0), as steep as the lattice's and as rough, flecked and white at as many
// of their widths a second (stream's mapped ripples).
fn RunningWaterOf(p: vec2<f32>, shine: f32, lit: f32, custom: vec4<f32>, pixel: f32,
    toward: vec3<f32>, width: f32) -> vec4<f32> {
    let w = select(width, rippleSize, width <= 0.0);
    var c = water(shine, lit, stream(p, custom.xy, pixel, toward, w, true));
    if custom.w > 50000.0 {
        c *= blended(custom.z, custom.w);
    }
    return c;
}

// stream is, for water at p running at v, what sea is for still water. Its ripples and flecks are
// noise in the world carried down the current — a flow map: sampled twice, each time the current
// has carried it a fraction of its period on, the two half a period apart and crossfaded, so the
// pattern flows on for ever without stretching, and runs on without a seam from one piece of a
// river to the next. The faster it runs the rougher it is, flecked with foam and at last white.
// Ripples no wider than farRipple pixels are drawn that wide, carried as many of their widths;
// the speeds below are of the lattice's ripples, k of them those of ripples width wide. Mapped
// ripples (ripples) show however far from the world's corner and are flecked however few of their
// sizes are drawn.
fn stream(p: vec2<f32>, v: vec2<f32>, pixel: f32, toward: vec3<f32>, width: f32,
    mapped: bool) -> vec3<f32> {
    let size = max(width, farRipple * pixel);
    let period = flowPeriod * size / width;
    let k = width / rippleSize;
    let t = U.Clock;
    let speed = length(v);
    let a = fract(t / period);
    let b = fract(t / period + 0.5);
    let wa = 1.0 - abs(2.0 * a - 1.0); // a's weight: none as it starts over, all halfway
    let pa = p - v * (a * period);
    let pb = p - v * (b * period) + vec2<f32>(31.7, 17.3);
    let ra = ripples(pa, size, pixel, rippleSlope * k, mapped);
    let rb = ripples(pb, size, pixel, rippleSlope * k, mapped);
    let rough = clamp(streamCalm + speed / (fastWater * k), streamCalm, streamRough);
    let slope = (ra.slope * wa + rb.slope * (1.0 - wa)) * rough;
    let n = ra.height * wa + rb.height * (1.0 - wa);
    let white = smoothstep(whiteFrom * k, whiteFull * k, speed);
    let fleck = smoothstep(0.6, 0.85, n) * smoothstep(fleckFrom * k, fleckFull * k, speed) *
        fleckCover;
    let foam = max(white * (0.55 + 0.45 * n), fleck);
    let nrm = normalize(vec3<f32>(-slope.x, -slope.y, 1.0));
    let h = normalize(lightWay() + toward);
    let fresnel = streamMirror + (1.0 - streamMirror) * pow(1.0 - max(dot(nrm, toward), 0.0), 3.0);
    return vec3<f32>(U.LightStrength * pow(max(dot(nrm, h), 0.0), glintSharpness), clamp(foam, 0.0,
        1.0), fresnel);
}

// Ripple is running water's ripples at a point: their height, 0 to 1, and their slope.
struct Ripple {
    height: f32,
    slope: vec2<f32>,
}

// ripples is the ripples at p, the coarser size world units wide and steep world units high, a
// pixel spanning pixel of them: two sizes of noise, the finer fading out where it would flicker,
// their slope the noise's own gradient. Mapped, the noise is the same again every rippleWrap of
// its sizes (rippleNoised) and its height is of the sizes drawn: the lattice's, of both whatever
// is drawn, falls short of its flecks as the finer fades.
fn ripples(p: vec2<f32>, size: f32, pixel: f32, steep: f32, mapped: bool) -> Ripple {
    let fine = 0.5 * seenAt(size / 2.0, pixel);
    let wrap = select(0.0, rippleWrap, mapped);
    let coarse = rippleNoised(p / size, wrap);
    var high = coarse.x;
    var slope = coarse.yz;
    if fine > 0.0 {
        let finer = rippleNoised(p * 2.0 / size + 7.0, 2.0 * wrap);
        high += fine * finer.x;
        slope += fine * 2.0 * finer.yz;
    }
    let drawn = select(1.5, 1.0 + fine, mapped);
    return Ripple(high / drawn, slope / size * (steep * seenAt(size, pixel)));
}

// rippleNoised is noised at q, the same again every wrap of its cells where wrap is over 0: the
// cells its hashes are of stay near 0, where a GPU's sine still tells them apart.
fn rippleNoised(q: vec2<f32>, wrap: f32) -> vec3<f32> {
    if wrap <= 0.0 {
        return noised(q);
    }
    let i = floor(q);
    let f = q - i;
    let u = f * f * (3.0 - 2.0 * f);
    let du = 6.0 * f * (1.0 - f);
    let c = i - wrap * floor(i / wrap);
    let n = select(c + 1.0, vec2<f32>(0.0), c + 1.0 >= vec2<f32>(wrap));
    let a = hash(c);
    let b = hash(vec2<f32>(n.x, c.y));
    let e = hash(vec2<f32>(c.x, n.y));
    let d = hash(n);
    let k = a - b - e + d;
    return vec3<f32>(a + (b - a) * u.x + (e - a) * u.y + k * u.x * u.y,
        du * vec2<f32>(b - a + k * u.y, e - a + k * u.x));
}

// Running water: how rough it is still and at most, the speed (world units a second) it gets as
// rough as fastWater says, and the speeds it begins to foam at and is white from.
const streamCalm: f32 = 0.4;
const streamRough: f32 = 1.6;
const fastWater: f32 = 40.0;
const whiteFrom: f32 = 30.0;
const whiteFull: f32 = 55.0;

// Running water's ripples: how wide the coarser are and how steep, in world units, and how many
// pixels wide at least; how long the current carries a pattern before it starts over, in
// seconds; how much of the water flecks of foam cover at most, and the speeds they begin to show
// at and show fully from; how much of the sky it reflects looked at straight down.
const rippleSize: f32 = 7.0;
const farRipple: f32 = 4.0;
const rippleSlope: f32 = 6.0;
const flowPeriod: f32 = 1.2;
const fleckCover: f32 = 0.35;
const fleckFrom: f32 = 3.0;
const fleckFull: f32 = 15.0;
const streamMirror: f32 = 0.08;

// how many of their sizes mapped ripples repeat over (ripples)
const rippleWrap: f32 = 128.0;
