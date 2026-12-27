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
    return detailPatchFrom(k, tiles, keep, detailSideOf(header), p);
}

// detailPatchFrom is detailPatchOf of the middle tier whose first tile is k, of tiles tiles each
// side world units across, keeping keep of their mottle: what a caller reading those once for
// many points asks.
fn detailPatchFrom(k: f32, tiles: f32, keep: f32, side: f32, p: vec2<f32>) -> vec3<f32> {
    let x = grainNoise(p / side).b * tiles - 0.5;
    let n = floor(x);
    let a = detailMottleOf(k + clamp(n, 0.0, tiles - 1.0)).rgb;
    let b = detailMottleOf(k + clamp(n + 1.0, 0.0, tiles - 1.0)).rgb;
    return mix(vec3<f32>(1.0), mix(a, b, x - n), keep);
}

// the pixels a tile spans on the screen under which it has faded into its kind's colour, and
// from which it is whole
const grainFar = 24.0;
const grainNear = 72.0;
// whether the copy past the one read is blended in, so the ground has no line where one gives
// way to the next
const grainBlend = true;

// the pixels a middle tile's texel spans on the screen from which, under a close tile, it is
// held to a coarser copy, and from which wholly: smaller, a texel reads crisp; larger, as a blob
const holdFrom = 3.0;
const holdTo = 10.0;

// how many virtual patterns of a tier's tiles lie, turned and shifted, across a whole step of
// the tile chosen: over noise cells a tile across, a pattern gives way to another about every
// tile, whatever the tile's side and the board's cell
const grainPatterns = 8.0;

// detailHoldOf is the level of the copy of a middle tile whose header is header whose texel is
// half the side of the close tile over it, in halves of a level (painter's holdCode).
fn detailHoldOf(header: vec4<f32>) -> f32 {
    return floor(floor(header.a * 255.0 + 0.5) / 8.0) * 0.5;
}

// detailCopyAt is where in its cell the copy at level n of a tile lies, inside its border
// (painter.CopyAt).
fn detailCopyAt(n: f32) -> vec2<f32> {
    let side = detailPx / exp2(n);
    if n < detailCopiesLevels {
        return vec2<f32>(1.0 + 2.0 * (detailPx - side) + 2.0 * n, 1.0);
    }
    let first = detailPx / exp2(detailCopiesLevels);
    let x = detailPx + 3.0 + 2.0 * (first - side) + 2.0 * (n - detailCopiesLevels);
    return vec2<f32>(x, detailPx / 2.0 + 3.0);
}

// detailCell is the top-left of tile k's cell in the sheet, size pixels.
fn detailCell(k: f32, size: vec2<f32>) -> vec2<f32> {
    // a half over every whole number divided: the GPU's quotient of two alike comes a hair
    // under one
    let cols = floor((size.x + 0.5) / detailCellWidth);
    let i = k - 1.0;
    let row = floor((i + 0.5) / cols);
    return vec2<f32>(i - row * cols, row) * vec2<f32>(detailCellWidth, detailCellHeight);
}

// detailCopy is tile k's texel at uv (0 to 1 across it) in its copy at level n, blended by the
// sampler, the copy's border carrying it across the seam (painter's grains).
fn detailCopy(k: f32, n: f32, uv: vec2<f32>) -> vec4<f32> {
    let size = vec2<f32>(textureDimensions(GroundDetail));
    let at = detailCell(k, size) + detailCopyAt(n) + 0.5 + uv * (detailPx / exp2(n));
    return textureSampleLevel(GroundDetail, linear, at / size, 0.0);
}

// detailLaid is what the tier whose first tile is k, of tiles tiles each side world units across,
// lays at p over ground of colour ground, read from its copies at level (blending in the next
// where blend says), its noise read off another stretch of the noise tile from (in noise
// texels): its colour, and in alpha its
// brightness over its tiles' mean's. Two of its virtual patterns are read, a noise over cells a
// tile across blending them with their contrast kept and its smooth part choosing the tile they
// show, so its tiles lie in patches and none is seen repeating.
fn detailLaid(k: f32, tiles: f32, side: f32, p: vec2<f32>, from: f32, level: f32,
    blend: bool, ground: vec3<f32>) -> vec4<f32> {
    // the tile chosen, as a real number: whole numbers lie across patches, the fine noise
    // dithering their borders
    let noise = grainNoise(p / side + from).rb;
    let chosen = noise.y * tiles + noise.x - 0.5;
    let at = chosen * grainPatterns;
    let j = floor(at);
    let w = smoothstep(0.2, 0.8, at - j);
    let q = p / side;
    var texel = vec4<f32>(0.0);
    // the pattern j, then j + 1, by one call of patternOf, each where it weighs anything
    for (var next = 0; next < 2; next++) {
        let share = select(1.0 - w, w, next == 1);
        if share > 0.0 {
            texel += patternOf(k, tiles, j + f32(next), q, level, blend) * share;
        }
    }
    // two texels blended have less contrast than either: brought back to one's round a tile's
    // mean, where the pixel's brightness and its share of the colour are the mean's and it has
    // none of its own
    let keep = inverseSqrt((1.0 - w) * (1.0 - w) + w * w);
    let g = vec4<f32>(1.0, 1.0, 0.0, 0.0) + (mix(grainLow, grainHigh, texel)
        - vec4<f32>(1.0, 1.0, 0.0, 0.0)) * keep;
    // its colour over the ground's: brightness, colour and colour of its own (painter's grains)
    let lk = dot(ground, grainLuma);
    return vec4<f32>(g.x * lk + g.y * (ground - lk) + g.z * grainE1 + g.w * grainE2, g.x);
}

// patternOf is the texel the virtual pattern j of the tier whose first tile is k, of tiles
// tiles, lays at q (in tiles): its tile, the one its number falls in, turned by quarter turns,
// mirrored and shifted as a hash of it says, read from its copy at level, the next blended in
// where blend says.
fn patternOf(k: f32, tiles: f32, j: f32, q: vec2<f32>, level: f32, blend: bool) -> vec4<f32> {
    let tile = k + clamp(floor(j / grainPatterns), 0.0, tiles - 1.0);
    let h = grainHash(u32(i32(j) + 65536) * 3u + u32(k) * 7919u);
    var u = q;
    if (h & 0x40000u) != 0u {
        u.x = -u.x;
    }
    let turns = (h >> 16u) & 3u;
    if turns == 1u {
        u = vec2<f32>(-u.y, u.x);
    } else if turns == 2u {
        u = -u;
    } else if turns == 3u {
        u = vec2<f32>(u.y, -u.x);
    }
    let uv = fract(u + vec2<f32>(f32(h & 255u), f32((h >> 8u) & 255u)) / 256.0);
    let m = floor(level);
    var texel = detailCopy(tile, m, uv);
    if blend && level > m {
        texel = mix(texel, detailCopy(tile, m + 1.0, uv), level - m);
    }
    return texel;
}

// the weights a colour's brightness is taken by (Rec. 709, painter's alike)
const grainLuma = vec3<f32>(0.2126, 0.7152, 0.0722);

// grainHash is a hash of x, all its bits alike.
fn grainHash(x: u32) -> u32 {
    var s = x * 747796405u + 2891336453u;
    s = ((s >> ((s >> 28u) + 4u)) ^ s) * 277803737u;
    return (s >> 22u) ^ s;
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
