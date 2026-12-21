// What the topography's grounds share, the lattice's and the meshes': the light falling on the
// ground as a painter.Shading styles it (U.Bands, U.ShadowTint, U.Warmth), and how near a level's
// meshes see a detail whole.

// lightOn is the light falling at p on the ground facing n, lit of the sun (way sun) reaching
// it, the lamps' too where lamps: the sky's tinted towards U.ShadowTint as much as the sun
// misses it, and the sun's, warmed by U.Warmth.
fn lightOn(n: vec3<f32>, sun: vec3<f32>, p: vec3<f32>, lit: f32, lamps: bool) -> vec3<f32> {
    var diffuse = max(dot(n, sun), 0.0);
    if U.Bands > 0.5 {
        diffuse = banded(diffuse, U.Bands);
    }
    var sunColor = U.LightColor;
    if U.Warmth > 0.0 {
        sunColor = mix(U.LightColor, U.LightColor * vec3<f32>(1.08, 0.92, 0.7), U.Warmth);
    }
    let shade = 1.0 - diffuse * lit;
    var light = U.Ambience * mix(vec3<f32>(1.0), U.ShadowTint, shade);
    light += sunColor * diffuse * lit * U.LightStrength;
    if lamps {
        light += lampLightAt(p);
    }
    return light;
}

// banded is the light d quantised into bands steps, each edge softened a little.
fn banded(d: f32, bands: f32) -> f32 {
    let b = d * bands;
    let k = floor(b);
    return (k + smoothstep(0.42, 0.58, b - k)) / bands;
}

// pixels a cell spans on the screen below which the detail has faded out, and from which it is
// whole: a tile's texels would shimmer with no mipmaps, so the ground falls back to its colour
const detailFar = 14.0;
const detailNear = 40.0;
// how many cells across a tile the two are meant for: a tile is seen whole from detailNear times
// as many pixels and gone under detailFar times as many
const detailWhole = 3.0;
