// The forests' trees far off: an instance a tree — where its foot stands, its kind's row in the
// kinds' table (image1: its body's width, height, the height its card leans about, how steeply an
// eye looks down for the one from above, then the rectangles on the world's atlas, image0, of its
// eight sides and of the one from above, image2 their mean colours) with its turn in whole turns,
// and how many times its size it is drawn — a card of its body's photograph from the side
// nearest the eye's way to it (world's Bodied.Card), standing on its foot facing the eye about
// the upright, leaning back as a body's card leans (shapeRow), or lying over its foot where the
// eye looks down so steeply that the one from above is truer; in the frame's light and the shade
// over its foot, its paint toned as the side of a ball facing the eye is on the mean, hazed as the
// ground is, small on the screen its photograph's mean colour. It does not sway and casts no
// shadow; it gives way to what the world uncovers as a tree does.

struct FarCard {
    @builtin(position) clip: vec4<f32>,
    @location(0) uv: vec2<f32>,
    @location(1) shade: f32,
    // its light toned, and how far it is turned to the Fog
    @location(2) @interpolate(flat) light: vec4<f32>,
    // its photograph's mean colour, and how much of the photograph itself is drawn
    @location(3) @interpolate(flat) mean: vec4<f32>,
}

// how many pixels a card spans on the screen where its photograph's mean colour begins to show,
// and where it is that colour whole
const farMeanFrom: f32 = 12.0;
const farMeanWhole: f32 = 5.0;

// farSpan is how many shown pixels the card standing at feet, tall high and wide across, spans
// on the screen at the most.
fn farSpan(feet: vec3<f32>, tall: f32, wide: f32) -> f32 {
    let a = farProject(feet);
    let b = farProject(feet + vec3<f32>(0.0, 0.0, tall));
    let c = farProject(feet + U.FarRight * wide);
    let na = a.xy / max(a.w, 1e-6);
    let up = abs(b.y / max(b.w, 1e-6) - na.y) * U.FarViewport.y;
    let across = abs(c.x / max(c.w, 1e-6) - na.x) * U.FarViewport.x;
    return 0.5 * max(up, across);
}

const farWhole: f32 = 6.2831853;

// farLift is how far towards the eye a card's depth is taken, world units: the topography's
// billboards' spriteLift, so a far card and an entity's meet the ground alike.
const farLift: f32 = 2.0;

// farTable is the float the kinds' table holds at col of row, its four bytes a texel.
fn farTable(col: f32, row: f32) -> f32 {
    let t = imageSrc1At(imageSrc1Origin() + vec2<f32>(col + 0.5, row + 0.5));
    return bitcast<f32>(pack4x8unorm(t));
}

// farProject is where the world point p goes in clip space, sunk as far off as it lies.
fn farProject(p: vec3<f32>) -> vec4<f32> {
    let off = p.xy - U.FarEye.xy;
    return U.FarViewProj * vec4<f32>(p.xy, p.z - U.FarBend * dot(off, off), 1.0);
}

// farUpright is where the line of sight through the card's point p meets the upright plane
// through its foot facing the eye: the depth a thing standing there has at p.
fn farUpright(p: vec3<f32>, base: vec3<f32>) -> vec3<f32> {
    if U.FarPerspective > 0.5 {
        let across = vec3<f32>((base - U.FarEye).xy, 0.0);
        let v = p - U.FarEye;
        if length(across) < 1e-3 || dot(v, across) <= 0.0 {
            return base;
        }
        return U.FarEye + v * (dot(base - U.FarEye, across) / dot(v, across));
    }
    let d = normalize(U.FarLook);
    let across = vec3<f32>(d.xy, 0.0);
    if length(across) < 1e-3 {
        return base;
    }
    return p - d * (dot(p - base, across) / dot(d, across));
}

// farSunShare is how much of the light on what faces up is the sun's.
fn farSunShare() -> f32 {
    let sky = dot(U.Ambience, vec3<f32>(1.0));
    let sun = dot(U.LightColor, vec3<f32>(1.0)) * U.LightStrength * max(lightWay().z, 0.0);
    if sky + sun <= 0.0 {
        return 0.0;
    }
    return sun / (sky + sun);
}

// farShaded is how much of its light reaches the point up its height tall over its foot: the
// shadows the ground holds take some of the sun's, the clouds some of all.
fn farShaded(feet: vec3<f32>, tall: f32, up: f32, wide: f32) -> f32 {
    let over = up * tall;
    let soft = 0.25 * tall;
    let reached = min(groundShadeAt(feet.xy, over, soft), standingShadeAt(feet.xy, over, soft));
    var clouds = 1.0;
    if U.Cover > 0.0 && U.CloudsShadeFigures > 0.5 {
        clouds = 1.0 - cloudShade(cloudsShadeAt(vec3<f32>(feet.xy, feet.z + over), wide));
    }
    return (1.0 - farSunShare() * (1.0 - reached)) * clouds;
}

// farTone is the mean tone of the half of a ball facing the eye (shapeTone), the way toward the
// light told across the picture, up it and toward its eye: a quarter of it its middle's, the
// rest a ring's.
fn farTone(sun: vec3<f32>) -> f32 {
    var ring = 0.0;
    for (var k = 0; k < 6; k = k + 1) {
        let a = f32(k) * farWhole / 6.0;
        ring = ring + shapeTone(dot(vec3<f32>(0.8 * cos(a), 0.8 * sin(a), 0.6), sun));
    }
    return 0.25 * shapeTone(sun.z) + 0.75 * ring / 6.0;
}

// farHazeDepth is how much air lies between the eye and p, as the ground's shader has it.
fn farHazeDepth(p: vec3<f32>) -> f32 {
    if U.FarHaze.y <= 0.0 {
        return distance(U.FarEye, p);
    }
    return max(U.FarHaze.y - p.z, 0.0) / max(-U.FarHazeWay.z, 0.05);
}

@vertex
fn vs_main(
    @builtin(vertex_index) vid: u32,
    @location(0) at: vec4<f32>,
    @location(1) more: vec4<f32>,
) -> FarCard {
    var across = array<f32, 6>(0.0, 1.0, 0.0, 1.0, 1.0, 0.0);
    var down = array<f32, 6>(0.0, 0.0, 1.0, 0.0, 1.0, 1.0);
    let a = across[vid];
    let up = 1.0 - down[vid];
    var c: FarCard;
    c.clip = vec4<f32>(2.0, 2.0, 2.0, 1.0);
    let grow = more.x;
    if grow <= 0.0 {
        return c; // off the picture
    }
    let row = floor(at.w);
    let turn = (at.w - row) * farWhole;
    let feet = at.xyz;
    let wide = farTable(0.0, row) * grow;
    let tall = farTable(1.0, row) * grow;
    let top = farTable(2.0, row) * grow;
    let steep = farTable(3.0, row);
    let mid = feet + vec3<f32>(0.0, 0.0, top);
    var d = normalize(U.FarLook);
    if U.FarPerspective > 0.5 {
        d = normalize(mid - U.FarEye);
    }
    let lies = steep > 0.0 && d.z < 0.0 && d.z * d.z > steep * dot(d.xy, d.xy);
    // the side nearest the eye's way, the first looking along the body's x
    var side = f32(8);
    if !lies {
        let eighth = farWhole / 8.0;
        side = modulo(floor(atan2(d.y, d.x) / eighth - turn / eighth + 0.5), 8.0);
    }
    let rect = vec4<f32>(farTable(4.0 + 4.0 * side, row), farTable(5.0 + 4.0 * side, row),
        farTable(6.0 + 4.0 * side, row), farTable(7.0 + 4.0 * side, row));
    let toward = lightWay();
    var p: vec3<f32>;
    var q: vec3<f32>;
    var sun: vec3<f32>;
    if lies {
        var ahead = vec2<f32>(U.FarRight.y, -U.FarRight.x);
        if dot(d.xy, d.xy) > 1e-6 {
            ahead = normalize(d.xy);
        }
        let right = vec2<f32>(-ahead.y, ahead.x);
        let east = vec2<f32>(cos(turn), sin(turn));
        let on = (east * (a - 0.5) + vec2<f32>(east.y, -east.x) * (up - 0.5)) * wide;
        p = mid + vec3<f32>(right * dot(on, right), 0.0)
            + vec3<f32>(ahead * -d.z, length(d.xy)) * dot(on, ahead);
        q = p;
        sun = vec3<f32>(dot(toward.xy, east), dot(toward.xy, vec2<f32>(east.y, -east.x)),
            toward.z);
        c.shade = mix(farShaded(feet, tall, 0.1, wide), farShaded(feet, tall, 1.0, wide),
            clamp(top / max(tall, 1e-3), 0.0, 1.0));
    } else {
        let margin = shapeMargin(wide);
        let leans = shapeRow(d, wide, tall - top);
        let pictured = tall + 2.0 * margin;
        let over = up * pictured - top - margin;
        let back = vec2<f32>(U.FarRight.y, -U.FarRight.x) * (over * leans.x);
        p = feet + U.FarRight * ((a - 0.5) * wide) + vec3<f32>(back, top + over * leans.y);
        q = farUpright(p, feet);
        let ahead = vec2<f32>(U.FarRight.y, -U.FarRight.x);
        let e = vec2<f32>(cos(shapeElevation), sin(shapeElevation));
        sun = vec3<f32>(dot(toward, U.FarRight), dot(toward, vec3<f32>(ahead * e.y, e.x)),
            dot(toward, vec3<f32>(-ahead * e.x, e.y)));
        c.shade = farShaded(feet, tall, mix(0.1, 1.0, up), wide);
    }
    var toEye = -U.FarLook;
    if U.FarPerspective > 0.5 {
        toEye = U.FarEye - q;
    }
    let deep = farProject(q + normalize(toEye) * farLift);
    c.clip = farProject(p);
    c.clip.z = deep.z / max(deep.w, 1e-6) * c.clip.w;
    if farProject(feet).w <= 0.0 {
        c.clip = vec4<f32>(0.0, 0.0, -1.0, 1.0); // its foot behind the eye: none of it
    }
    c.uv = mix(rect.xy, rect.zw, vec2<f32>(a, down[vid]));
    let mean = imageSrc2At(imageSrc2Origin() + vec2<f32>(side + 0.5, row + 0.5)).rgb;
    c.mean = vec4<f32>(mean, smoothstep(farMeanWhole, farMeanFrom, farSpan(feet, tall, wide)));
    var haze = 0.0;
    if U.FarHaze.x > 0.0 {
        haze = 1.0 - exp(-farHazeDepth(mid) / U.FarHaze.x);
    }
    if U.FarSight.w > 0.0 {
        let fog = smoothstep(U.FarSight.z, U.FarSight.w, distance(mid.xy, U.FarSight.xy));
        haze = 1.0 - (1.0 - haze) * (1.0 - fog);
    }
    c.light = vec4<f32>(U.FarLight * farTone(sun), haze);
    return c;
}

// farGivesWay reports whether the card's pixel px at depth gives way, within the rectangle of the
// target the uncovered lie in (U.FarUncoveredIn).
fn farGivesWay(px: vec2<f32>, depth: f32) -> bool {
    if U.FarUncovering < 0.5 || px.x < U.FarUncoveredIn.x || px.y < U.FarUncoveredIn.y ||
        px.x > U.FarUncoveredIn.z || px.y > U.FarUncoveredIn.w {
        return false;
    }
    return givesWayAt(px, depth);
}

// fs_main is the card's photograph over the pixel in its light, turned to the Fog as hazed as
// it is; what is less than half there is left out. The photograph is many texels a pixel far
// off: four of the GPU's blends of four spread over the pixel's span of it, so a pixel shows
// what the card holds there on the mean, not one speck of it.
@fragment
fn fs_main(c: FarCard) -> @location(0) vec4<f32> {
    // the span before the first discard: fwidth runs in uniform flow alone
    let span = 0.25 * max(fwidth(c.uv), vec2<f32>(1.0));
    if farGivesWay(c.clip.xy, c.clip.z) {
        discard;
    }
    let t = 0.25 * (imageSrc0Linear(c.uv + vec2<f32>(-span.x, -span.y))
        + imageSrc0Linear(c.uv + vec2<f32>(span.x, -span.y))
        + imageSrc0Linear(c.uv + vec2<f32>(-span.x, span.y))
        + imageSrc0Linear(c.uv + vec2<f32>(span.x, span.y)));
    if t.a < 0.5 {
        discard;
    }
    // small, it reads its photograph's mean colour, not its bright specks
    let rgb = mix(c.mean.rgb * t.a, t.rgb, c.mean.a);
    return vec4<f32>(mix(rgb * c.light.rgb * c.shade, U.Fog * t.a, c.light.a), t.a);
}
