// What the topography's grounds share, the lattice's and the meshes': the light falling on the
// ground as a painter.Shading styles it (U.Bands, U.ShadowTint, U.Warmth), where a detail's
// tile lies in GroundDetail, the sheet Details bakes (U.DetailPx square tiles under a header
// row, each bordered by a pixel of its far side, laid in as many a row as the sheet is wide),
// and how near a detail is seen whole.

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

const detailPitch = 2.0;

// pixels a cell spans on the screen below which the detail has faded out, and from which it is
// whole: a tile's texels would shimmer with no mipmaps, so the ground falls back to its colour
const detailFar = 14.0;
const detailNear = 40.0;
// how many cells across a tile the two are meant for: a tile is seen whole from detailNear times
// as many pixels and gone under detailFar times as many
const detailWhole = 3.0;

// detailTile is the tile k's pixels (its top-left, inside the border) in GroundDetail.
fn detailTile(k: f32) -> vec2<f32> {
    let pitch = U.DetailPx + detailPitch;
    let cols = floor(f32(textureDimensions(GroundDetail).x) / pitch);
    let col = k - floor(k / cols) * cols;
    let row = floor(k / cols);
    return vec2<f32>(col * pitch + 1.0, 1.0 + row * pitch + 1.0);
}
