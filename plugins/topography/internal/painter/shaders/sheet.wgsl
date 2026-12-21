// The sheet painter.Details bakes as its readers find it, the lattice's ground and the bake of the
// board's albedo alike, after painter.Sheet's constants.

// detailHeader is the header of the tier whose first tile is k (from 1): its tiles' side in red
// and green, the tier laid over it at the close scale in blue (its first tile, 0 none), how many
// tiles it has in alpha's low three bits, a middle tier's hold over them (detailHoldOf).
fn detailHeader(k: f32) -> vec4<f32> {
    let header = i32(textureDimensions(GroundDetail).y) - 1;
    return textureLoad(GroundDetail, vec2<i32>(i32(k - 1.0), header), 0);
}

// detailSideOf is the side in world units a tile's header texel holds.
fn detailSideOf(header: vec4<f32>) -> f32 {
    return unpack2x16float(pack4x8unorm(header)).x;
}

// detailMottleOf is the mottle of tile k (from 1) of a middle tier: its mean colour over its
// tier's, channel by channel, and how much of it the tier keeps (painter's Tier.Mottle).
fn detailMottleOf(k: f32) -> vec4<f32> {
    let header = i32(textureDimensions(GroundDetail).y) - 1;
    let t = textureLoad(GroundDetail, vec2<i32>(i32(detailMottleAt + k - 1.0), header), 0);
    return vec4<f32>(t.rgb * 2.0, t.a);
}

// detailPatchOf is what the patches of the middle tier whose first tile is k make of the colour
// of the ground at p, its tiles' means over their tier's as much as its mottle keeps: the patches
// the lattice lays them in, by the same noise, the fine noise dithering their edges averaged out.
fn detailPatchOf(k: f32, p: vec2<f32>) -> vec3<f32> {
    let keep = detailMottleOf(k).a;
    if keep <= 0.0 {
        return vec3<f32>(1.0);
    }
    let header = detailHeader(k);
    let tiles = max(floor(header.a * 255.0 + 0.5) % 8.0, 1.0);
    let x = grainNoise(p / detailSideOf(header)).b * tiles - 0.5;
    let n = floor(x);
    let a = detailMottleOf(k + clamp(n, 0.0, tiles - 1.0)).rgb;
    let b = detailMottleOf(k + clamp(n + 1.0, 0.0, tiles - 1.0)).rgb;
    return mix(vec3<f32>(1.0), mix(a, b, x - n), keep);
}

// grainNoise is four noises of the point q, a cell a unit, each 0 to 1 and smooth: the sheet's
// noise tile laid turned (so its lattice runs along no axis of the world), its texels blended
// smoothly, the same wherever and whenever it is asked. It repeats every noisePx cells along
// its turned axes alone.
fn grainNoise(q: vec2<f32>) -> vec4<f32> {
    let r = vec2<f32>(noiseCos * q.x - noiseSin * q.y, noiseSin * q.x + noiseCos * q.y);
    let t = r - floor(r / noisePx) * noisePx;
    let i = floor(t);
    let f = t - i;
    let at = noiseAt + 0.5 + i + f * f * (3.0 - 2.0 * f);
    return textureSampleLevel(GroundDetail, linear, at / vec2<f32>(textureDimensions(GroundDetail)),
        0.0);
}

// the turn the noise tile is laid at: half a radian
const noiseCos = 0.87758255;
const noiseSin = 0.47942555;
