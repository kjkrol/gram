// The lines of the roads and the open water over the ground told from afar, as a map draws
// them: an instance a piece, from (x, y) to (z, w), world units, the second vec4 the ground's
// heights at its ends, half its width, world units, and its rank (0 to 3) plus 4 where it is
// water plus 8 times the kind of surface whose colour it takes (a column of image0, the kinds)
// plus 4096 where it runs under the ground, a tunnel's, and 8192 times how far along its line
// it starts, half world units up to afarAlong of them: drawn broken, in U.LineUnder.
// Its quad lies along it on the screen as the cells' lines' do (lines.wgsl); a pixel finds the
// ground point drawn there from the depth the ground left and, where the ground from afar stands
// (image1, the sectors' word, as U.MeshSectors tells it), covers it as much as a line of the
// greater of its width and its rank's floor (U.LineFloor pixels) does, the line thinning from
// U.LineHeld to none at U.LineGone pixels a world unit, lit as level ground is and hazed.

struct Afar {
    @builtin(position) clip: vec4<f32>,
    @location(0) @interpolate(flat) ends: vec4<f32>,
    @location(1) @interpolate(flat) look: vec4<f32>,
}

// how much higher or lower than the line between its ends' heights the finest step of the
// ground from afar lies along a piece at the most, metres: the bake splits a piece where it
// would stray further (mosaic's lineRise), and the pixels it widens a piece's quad by at the
// most for it and a coarser step drawn in its place
const afarRise = 2.0;
const afarRiseMost = 16.0;
// a dash of a line under the ground and the gap after it, pixels each at the least and twice
// that at the most: a power of two of world units, so the dashes stand as the camera draws out
const afarDash = 5.0;
const afarAlong = 1024.0;

fn afarClip(p: vec3<f32>) -> vec4<f32> {
    let from = p.xy - U.MeshEye.xy;
    return U.MeshViewProj * vec4<f32>(p.xy, p.z - U.MeshBend * dot(from, from), 1.0);
}

fn afarPixel(c: vec4<f32>) -> vec2<f32> {
    let n = c.xy / c.w;
    return vec2<f32>((n.x + 1.0) * 0.5 * U.ViewSize.x, (1.0 - n.y) * 0.5 * U.ViewSize.y);
}

// afarStray is how far the step of the ground from afar drawn at p lies off the finest one at
// the most, metres: each within its tolerance of the map (U.LineStrays, the first four steps',
// and U.LineStraysPast), the sectors' word telling the step in alpha, from 1
fn afarStray(p: vec2<f32>) -> f32 {
    let k = u32(round(afarSector(p).a * 255.0));
    if k <= 1u {
        return 0.0;
    }
    var off = U.LineStraysPast[min(k, 8u) - 5u];
    if k <= 4u {
        off = U.LineStrays[k - 1u];
    }
    return off + U.LineStrays.x;
}

// afarSector is the sectors' word of the sector holding p
fn afarSector(p: vec2<f32>) -> vec4<f32> {
    let cell = clamp(floor(p / U.MeshSectors.z), vec2<f32>(0.0), U.MeshSectors.xy - 1.0);
    return textureLoad(image1, vec2<i32>(D.rect1.xy + cell), 0);
}

// afarOwn reports whether the ground from afar stands nowhere at p: a sector not seen, or drawn
// of a mesh of its own
fn afarOwn(p: vec2<f32>) -> bool {
    let held = afarSector(p);
    return held.g < 0.5 || held.r > 0.5;
}

@vertex
fn vs_main(@builtin(vertex_index) vid: u32, @location(0) ends: vec4<f32>,
    @location(1) look: vec4<f32>) -> Afar {
    var s: Afar;
    s.ends = ends;
    s.look = look;
    s.clip = vec4<f32>(2.0, 2.0, 0.0, 1.0); // nothing
    let c0 = afarClip(vec3<f32>(ends.xy, look.x));
    let c1 = afarClip(vec3<f32>(ends.zw, look.y));
    if c0.w <= 0.0 || c1.w <= 0.0 {
        return s; // behind the eye
    }
    // a piece within a sector drawn of its own: its own mesh has the road
    if all(floor(ends.xy / U.MeshSectors.z) == floor(ends.zw / U.MeshSectors.z)) &&
        afarOwn(ends.xy) {
        return s;
    }
    // the most pixels a world unit spans along the piece: at its nearer end
    let scale = 1.0 / (U.LinePixel * min(c0.w, c1.w));
    let rank = u32(look.w) & 3u;
    let gone = U.LineGone[rank];
    if gone > 0.0 && scale < gone {
        return s; // thinned away
    }
    let a = afarPixel(c0);
    let b = afarPixel(c1);
    var way = vec2<f32>(1.0, 0.0);
    let long = distance(a, b);
    if long > 1e-3 {
        way = (b - a) / long;
    }
    let across = vec2<f32>(-way.y, way.x);
    // the pixels a vertical world unit moves the ground at either end along the piece and across
    // it: the ground drawn off the piece's heights lies so far off its quad, none from above
    var up = vec2<f32>(scale);
    let u0 = afarClip(vec3<f32>(ends.xy, look.x + 1.0));
    let u1 = afarClip(vec3<f32>(ends.zw, look.y + 1.0));
    if u0.w > 0.0 && u1.w > 0.0 {
        let d0 = afarPixel(u0) - a;
        let d1 = afarPixel(u1) - b;
        up = max(abs(vec2<f32>(dot(d0, way), dot(d0, across))),
            abs(vec2<f32>(dot(d1, way), dot(d1, across))));
    }
    let stray = max(afarStray(ends.xy), afarStray(ends.zw));
    let lift = min((afarRise + stray) * up, vec2<f32>(afarRiseMost));
    let width = max(look.z * scale, U.LineFloor[rank] * 0.5) + 0.75;
    let pad = vec2<f32>(width) + lift;
    var along = array<f32, 6>(0.0, 1.0, 0.0, 1.0, 1.0, 0.0);
    var side = array<f32, 6>(-1.0, -1.0, 1.0, -1.0, 1.0, 1.0);
    let px = a + way * (along[vid] * (long + 2.0 * pad.x) - pad.x) + across * (side[vid] * pad.y);
    s.clip = vec4<f32>(px.x / U.ViewSize.x * 2.0 - 1.0, 1.0 - px.y / U.ViewSize.y * 2.0, 0.0,
        1.0);
    return s;
}

struct AfarLaid {
    @location(0) color: vec4<f32>,
    @builtin(frag_depth) depth: f32,
}

// afarBanded is the light d in bands steps, as the grounds band it
fn afarBanded(d: f32, bands: f32) -> f32 {
    let b = d * bands;
    let k = floor(b);
    return (k + smoothstep(0.42, 0.58, b - k)) / bands;
}

// afarLight is the light falling on level ground at p, as the grounds light it
fn afarLight(p: vec3<f32>) -> vec3<f32> {
    let sun = lightWay();
    var lit = 0.0;
    if sun.z > 0.0 {
        lit = groundShadeOf(p.xy).r;
    }
    var diffuse = max(sun.z, 0.0);
    if U.Bands > 0.5 {
        diffuse = afarBanded(diffuse, U.Bands);
    }
    var sunColor = U.LightColor;
    if U.Warmth > 0.0 {
        sunColor = mix(U.LightColor, U.LightColor * vec3<f32>(1.08, 0.92, 0.7), U.Warmth);
    }
    let shade = 1.0 - diffuse * lit;
    return U.Ambience * mix(vec3<f32>(1.0), U.ShadowTint, shade) +
        sunColor * diffuse * lit * U.LightStrength;
}

fn afarHazeDepth(p: vec3<f32>) -> f32 {
    if U.MeshHazeUp <= 0.0 {
        return distance(U.MeshEye, p);
    }
    return max(U.MeshHazeUp - p.z, 0.0) / max(-U.MeshHazeWay.z, 0.05);
}

// fs_main draws a pixel whose ground point lies along the piece, from its start up to its end
// but not at it, so the pieces of a line meet without drawing a pixel twice
@fragment
fn fs_main(s: Afar) -> AfarLaid {
    let depth = depthAt(s.clip.xy);
    let px = s.clip.xy - U.ViewAt;
    let w = U.Unproject * vec4<f32>(px.x / U.ViewSize.x * 2.0 - 1.0,
        1.0 - px.y / U.ViewSize.y * 2.0, depth, 1.0);
    let bent = w.xyz / w.w;
    let from = bent.xy - U.MeshEye.xy;
    let p = vec3<f32>(bent.xy, bent.z + U.MeshBend * dot(from, from));
    let ab = s.ends.zw - s.ends.xy;
    let t = dot(p.xy - s.ends.xy, ab) / max(dot(ab, ab), 1e-12);
    let d = distance(p.xy, s.ends.xy + ab * clamp(t, 0.0, 1.0));
    // world units a pixel across the piece, as the ground runs under the screen there
    let n = normalize(vec2<f32>(-ab.y, ab.x) + vec2<f32>(1e-9, 0.0));
    let rate = max(length(vec2<f32>(dot(dpdx(p.xy), n), dot(dpdy(p.xy), n))), 1e-6);
    let pixel = max(length(dpdx(p.xy)), length(dpdy(p.xy)));
    let rank = u32(s.look.w) & 3u;
    let scale = 1.0 / rate;
    var wide = max(2.0 * s.look.z * scale, U.LineFloor[rank]);
    let gone = U.LineGone[rank];
    if gone > 0.0 {
        wide *= clamp((scale - gone) / max(U.LineHeld[rank] - gone, 1e-6), 0.0, 1.0);
    }
    let off = d * scale;
    // the share of the pixel's width a line wide pixels across covers, off pixels from it
    let cover = clamp(min(off + 0.5, wide * 0.5) - max(off - 0.5, -wide * 0.5), 0.0, 1.0);
    if depth <= 0.0 || t < 0.0 || t >= 1.0 || cover < 0.002 {
        discard; // the sky; past the piece; or off the line
    }
    if afarOwn(p.xy) {
        discard; // no ground from afar there
    }
    let code = u32(s.look.w);
    let water = (code & 4u) != 0u;
    var paint = select(U.LineRoad, U.LineWater, water);
    if paint.a <= 0.0 {
        let kind = vec2<f32>(f32((code >> 3u) & 255u), 0.0);
        paint = vec4<f32>(textureLoad(image0, vec2<i32>(D.rect0.xy + kind), 0).rgb, 1.0);
    }
    if (code & 4096u) != 0u {
        let period = min(exp2(ceil(log2(2.0 * afarDash / scale))), afarAlong);
        let run = f32((code >> 13u) & 2047u) * 0.5 + t * length(ab);
        if fract(run / period) >= 0.5 {
            discard; // a gap
        }
        if U.LineUnder.a > 0.0 {
            paint = U.LineUnder;
        }
    }
    var rgb = paint.rgb * afarLight(p);
    if U.Cover > 0.0 && U.CloudsShadeGround > 0.5 {
        rgb *= 1.0 - cloudShade(cloudsShadeAt(p, pixel));
    }
    if U.Visibility > 0.0 {
        rgb = mix(rgb, U.Fog, 1.0 - exp(-afarHazeDepth(p) / U.Visibility));
    }
    let a = paint.a * cover;
    return AfarLaid(vec4<f32>(rgb * a, a), depth);
}
