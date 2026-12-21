// The kinds' details: the fourth image is the board's kinds, U.Px pixels a cell, each pixel the
// detail its kind carries in red (painter.Kinds); GroundDetail the details baked
// (painter.Details): each tile with its copies down to a pixel in a cell detailCellWidth by
// detailCellHeight, as many cells a row as the sheet is wide, a tier's tiles one after another,
// over a header row whose pixel k - 1 heads the tier whose first tile is k (detailHeader;
// painter.Sheet's constants). U.DetailSide is the longest side, 0 without any; U.PxShown the
// picture's pixels a shown pixel, a layer's in a picture drawn in layers. GRAIN is the form
// the grain is drawn in (terrain.MiddleGrain, CloseGrain, ReliefGrain).

// the pixels a tile spans on the screen under which it has faded into its kind's colour, and
// from which it is whole
const grainFar = 24.0;
const grainNear = 72.0;
// how much longer a pixel's footprint may run along the ground than across before the copy
// read follows its length: a tile under a low camera stays sharp across the line of sight
const grainStretch = 2.0;
// whether the copy past the one read is blended in, so the ground has no line where one gives
// way to the next
const grainBlend = true;

// the pixels a close tile spans on the screen under which its relief is gone, and from which it
// is whole: where its texels are as small as a pixel, a slope worked out pixel to pixel sparkles
const reliefFar = 512.0;
const reliefNear = 1024.0;

// how high the close tier's relief stands the ground at the point drawn, world units, summed over
// the kinds round it each by its share (detailAt; grainShare its share), where GRAIN is
// ReliefGrain: the ground's normal is tilted by its slope (grainTilted)
var<private> grainHeight: f32;
var<private> grainShare: f32;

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

// detailReliefOf is the relief in world units of the close tier whose first tile is k: an f16
// in the header row detailReliefAt on from its header.
fn detailReliefOf(k: f32) -> f32 {
    let header = i32(textureDimensions(GroundDetail).y) - 1;
    let at = vec2<i32>(i32(detailReliefAt + k - 1.0), header);
    return unpack2x16float(pack4x8unorm(textureLoad(GroundDetail, at, 0))).x;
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

// cellDetailAt is the detail of the kind of the cell whose flags are flags: 255 where its
// pixels hold more than one kind (painter.Dressed), to be read from the kinds.
fn cellDetailAt(flags: vec4<f32>) -> f32 {
    return floor(flags.a * 255.0 + 0.5);
}

// kindAt is the detail of the kind at the kinds' pixel t, 0 none.
fn kindAt(t: vec2<f32>) -> f32 {
    return floor(imageSrc3At(imageSrc3Origin() + t).r * 255.0 + 0.5);
}

// detailAt is what the details lay at p over ground of colour k where a screen pixel spans foot
// world units, as an offset from k, and how much of it shows: the kinds of the four pixels round
// p blended between them as the albedo is, each its detail's offset, the kinds without one none.
// A cell of one kind carries it in own (the flags' alpha, cellDetailAt); one kind round p, the
// common case among the rest, is told by one blended read: four kinds alike blend to their own
// number, two apart to one between.
fn detailAt(p: vec2<f32>, own: f32, foot: f32, k: vec3<f32>) -> vec4<f32> {
    // the kinds and their shares, one call of detailOf for them all: its code is long, and the
    // GPU keeps but so much of a shader's code at hand
    var kinds = vec4<f32>(own, 0.0, 0.0, 0.0);
    var shares = vec4<f32>(1.0, 0.0, 0.0, 0.0);
    var count = 1;
    if own >= 254.5 {
        let t = clamp(p / U.Cell * U.Px, vec2<f32>(0.5), (U.Corners - 1.0) * U.Px - 0.5);
        let r = imageSrc3Linear(imageSrc3Origin() + t).r * 255.0;
        kinds.x = floor(r + 0.5);
        if abs(r - kinds.x) >= 0.02 {
            let i = floor(t - 0.5);
            let f = t - 0.5 - i;
            kinds = vec4<f32>(kindAt(i + 0.5), kindAt(i + vec2<f32>(1.5, 0.5)),
                kindAt(i + vec2<f32>(0.5, 1.5)), kindAt(i + vec2<f32>(1.5, 1.5)));
            shares = vec4<f32>((1.0 - f.x) * (1.0 - f.y), f.x * (1.0 - f.y), (1.0 - f.x) * f.y,
                f.x * f.y);
            count = 4;
        }
    }
    var laid = vec4<f32>(0.0);
    for (var c = 0; c < count; c++) {
        if GRAIN >= 3u {
            grainShare = shares[c];
        }
        laid += detailOf(kinds[c], p, foot, k) * shares[c];
    }
    return laid;
}

// detailOf is what the detail of tile k lays at p over ground of colour k, as an offset from
// it, and how much of its middle tier shows: the middle tier, and where GRAIN lays it, the close
// tier over what the middle one made of the ground.
fn detailOf(k: f32, p: vec2<f32>, foot: f32, ground: vec3<f32>) -> vec4<f32> {
    if k < 0.5 {
        return vec4<f32>(0.0);
    }
    var tier = k;
    var header = detailHeader(k);
    var laid = ground;
    var shown = 0.0;
    // the middle tier, then the close one over it, by one call of tierOf
    for (var close = 0; close < 2; close++) {
        let t = tierOf(tier, header, p, foot, f32(close), laid);
        laid += t.rgb;
        if close == 0 {
            shown = t.a;
        }
        let over = floor(header.b * 255.0 + 0.5);
        if GRAIN < 2u || over < 0.5 {
            break;
        }
        tier = over;
        header = detailHeader(over);
    }
    return vec4<f32>(laid - ground, shown);
}

// tierOf is what the tier whose first tile is k and whose header is header, the close one where
// close is 1, lays at p over ground of colour k, as an offset from it, where a screen pixel spans
// foot world units, and how much of it shows, faded to none as its tiles span fewer pixels on the
// screen. Two of its virtual patterns are read, a noise over cells a tile across blending them
// with their contrast kept and its smooth part choosing the tile they show, so its tiles lie in
// patches and none is seen repeating.
fn tierOf(k: f32, header: vec4<f32>, p: vec2<f32>, foot: f32, close: f32, ground: vec3<f32>)
    -> vec4<f32> {
    let side = detailSideOf(header);
    let spans = side / foot;
    // the shown pixels a tile spans, the same in every layer of a picture drawn in layers
    // (U.PxShown): what fades the tier, holds it and stands it in relief; the copy read goes by the
    // layer's own pixels
    let shown = spans / U.PxShown;
    let show = smoothstep(grainFar, grainNear, shown);
    if show <= 0.0 {
        return vec4<f32>(0.0);
    }
    let tiles = max(floor(header.a * 255.0 + 0.5) % 8.0, 1.0);
    var level = clamp(log2(detailPx / spans), 0.0, detailChainLevels - 1.0);
    // a middle tile with a close one over it, blown up, is held to the copy whose texel is nearest
    // half the close tile's side (detailHoldOf), what is finer coming from the close tile alone,
    // drawn or dropped by the frame budget: from holdFrom pixels a texel towards it, from holdTo
    // wholly, a whole level read from one copy
    if header.b > 0.0 {
        level = max(level, min(round(detailHoldOf(header)), detailChainLevels - 1.0)
            * smoothstep(holdFrom, holdTo, shown / detailPx));
    }
    // the tile chosen, as a real number: whole numbers lie across patches, the fine noise
    // dithering their borders; the close tier's noise a stretch of the tile of its own
    let noise = grainNoise(p / side + close * 0.5 * noisePx).rb;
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
            texel += patternOf(k, tiles, j + f32(next), q, level) * share;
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
    let laid = g.x * lk + g.y * (ground - lk) + g.z * grainE1 + g.w * grainE2;
    // the close tier's relief: as high as it is bright, where its texels span pixels
    if GRAIN >= 3u && close > 0.5 && shown > reliefFar {
        grainHeight += detailReliefOf(k) * (g.x - 1.0) * show
            * smoothstep(reliefFar, reliefNear, shown) * grainShare;
    }
    return vec4<f32>((laid - ground) * show, show);
}

// grainTilted is the ground's normal n tilted by the slope of grainHeight over it, where the point
// drawn moves moveX and moveY world units a pixel across and down the screen: the slope from how
// the height changes pixel to pixel (a surface gradient, Mikkelsen 2010).
fn grainTilted(n: vec3<f32>, moveX: vec3<f32>, moveY: vec3<f32>) -> vec3<f32> {
    let hx = dpdxFine(grainHeight);
    let hy = dpdyFine(grainHeight);
    if hx == 0.0 && hy == 0.0 {
        return n;
    }
    let across = cross(moveY, n);
    let down = cross(n, moveX);
    let det = dot(moveX, across);
    return normalize(abs(det) * n - sign(det) * (hx * across + hy * down));
}

// patternOf is the texel the virtual pattern j of the tier whose first tile is k, of tiles
// tiles, lays at q (in tiles): its tile, the one its number falls in, turned by quarter turns,
// mirrored and shifted as a hash of it says, read from its copy at level, the next blended in.
fn patternOf(k: f32, tiles: f32, j: f32, q: vec2<f32>, level: f32) -> vec4<f32> {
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
    if grainBlend && level > m {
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

