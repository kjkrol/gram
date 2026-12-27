// The kinds' details: the fourth image is the board's kinds, U.Px pixels a cell, each pixel the
// detail its kind carries in red (painter.Kinds); GroundDetail the details baked
// (painter.Details): each tile with its copies down to a pixel in a cell detailCellWidth by
// detailCellHeight, as many cells a row as the sheet is wide, a tier's tiles one after another,
// over a header row whose pixel k - 1 heads the tier whose first tile is k (detailHeader;
// painter.Sheet's constants). U.DetailSide is the longest side, 0 without any; U.PxShown the
// picture's pixels a shown pixel, a layer's in a picture drawn in layers. GRAIN is the form
// the grain is drawn in (terrain.MiddleGrain, CloseGrain, ReliefGrain).

// how much longer a pixel's footprint may run along the ground than across before the copy
// read follows its length: a tile under a low camera stays sharp across the line of sight
const grainStretch = 2.0;

// the pixels a close tile spans on the screen under which its relief is gone, and from which it
// is whole: where its texels are as small as a pixel, a slope worked out pixel to pixel sparkles
const reliefFar = 512.0;
const reliefNear = 1024.0;

// how high the close tier's relief stands the ground at the point drawn, world units, summed over
// the kinds round it each by its share (detailAt; grainShare its share), where GRAIN is
// ReliefGrain: the ground's normal is tilted by its slope (grainTilted)
var<private> grainHeight: f32;
var<private> grainShare: f32;




// detailReliefOf is the relief in world units of the close tier whose first tile is k: an f16
// in the header row detailReliefAt on from its header.
fn detailReliefOf(k: f32) -> f32 {
    let header = i32(textureDimensions(GroundDetail).y) - 1;
    let at = vec2<i32>(i32(detailReliefAt + k - 1.0), header);
    return unpack2x16float(pack4x8unorm(textureLoad(GroundDetail, at, 0))).x;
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
    // the close tier's noise a stretch of the tile of its own
    let laid = detailLaid(k, tiles, side, p, close * 0.5 * noisePx, level, grainBlend, ground);
    // the close tier's relief: as high as it is bright, where its texels span pixels
    if GRAIN >= 3u && close > 0.5 && shown > reliefFar {
        grainHeight += detailReliefOf(k) * (laid.a - 1.0) * show
            * smoothstep(reliefFar, reliefNear, shown) * grainShare;
    }
    return vec4<f32>((laid.rgb - ground) * show, show);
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




