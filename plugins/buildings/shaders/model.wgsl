// A building standing as a model (model.Mesh, its vertices model's model.wgsl takes apart), an
// instance a building: its middle, its foot and how tall it is; the way its front looks and the
// row its door's leaf is posed in; the wash its marked materials take (modelMark) and the room
// of its plan its door opens from; how strongly its rooms' lamps burn, a nibble a room. Posed
// in the row U.SolidPose of its poses (image1), painted from its image (image0), lit as the
// solids are, a vertex's share of the sun and the lamps serving its face, and hazed as they
// are; near, what lies over something uncovered gives way. What lies in a room of its plan
// (modelRoom) is lit as a room is: by a share of the day and, as the sky's light goes, by the
// lamp hanging there (modelLamp, the rooms' lamps from the row U.SolidLamps); its door's leaf
// so on the face it shows that room, the outside's light on the other the less the further it
// swings in. Its panes (modelGlass) are dark by day and lit as its lamps burn: painted whole
// where U.SolidPainted says, else every other pixel of them, the house seen into by the rest;
// seen from behind, gone before an eye among its rooms (U.SolidRoomsFrom to U.SolidRoomsTo in
// the model's frame) and the day beyond them (beyondPane) before one outside.
// Open round a room (U.SolidOpen, the room's box in the model's frame from U.SolidRoomFrom to
// U.SolidRoomTo), it is cut away as a house open round its room is: nothing over the room,
// what lies on or past a side of it showing the eye its outer face as low as U.SolidOpen.y of
// the room, a roof's eaves outside the rooms gone, its leaf whole; a wall seen from behind
// through the cut is its section, lit as the outside from above.

// how many rooms the floats of an instance tell the lamps of, a nibble each, as many a float as
// it holds whole, and how many shares of its light a lamp burns with at the most (buildings'
// lampsOf)
const lampRooms: u32 = 32u;
const lampNibble: u32 = 6u;
const lampLevels: f32 = 15.0;

// lampBits are the nibbles of the float k of the instance's lamps, a and b in turn
fn lampBits(a: vec4<f32>, b: vec4<f32>, k: u32) -> u32 {
    var v = a.x;
    switch k {
        case 1u: { v = a.y; }
        case 2u: { v = a.z; }
        case 3u: { v = a.w; }
        case 4u: { v = b.x; }
        case 5u: { v = b.y; }
        default: {}
    }
    return u32(v);
}

// lampShare is the share of its light the lamp of the room numbered room burns with, as the
// instance's lamps a and b pack it; of none, a pane between them, the strongest's
fn lampShare(a: vec4<f32>, b: vec4<f32>, room: u32) -> f32 {
    if room > 0u {
        let k = min(room - 1u, lampRooms - 1u);
        return f32((lampBits(a, b, k / lampNibble) >> (4u * (k % lampNibble))) & 15u)
            / lampLevels;
    }
    var most = 0u;
    for (var k = 0u; k < lampRooms; k++) {
        most = max(most, (lampBits(a, b, k / lampNibble) >> (4u * (k % lampNibble))) & 15u);
    }
    return f32(most) / lampLevels;
}

struct Stood {
    @builtin(position) clip: vec4<f32>,
    @location(0) world: vec3<f32>,
    @location(1) out: vec3<f32>,
    @location(2) uv: vec2<f32>,
    @location(3) colour: vec3<f32>,
    @location(4) @interpolate(flat) word: u32,
    // the lamps' light, and how much of the sun the relief and the clouds let through
    @location(5) lit: vec4<f32>,
    @location(6) @interpolate(flat) last: u32,
    // its wash, and how strongly its lamps burn
    @location(7) @interpolate(flat) wash: vec4<f32>,
    // where the lamp of the room it lies in hangs, and how high over that room's floor: 0 of a
    // room with none, under 0 outside every room
    @location(8) @interpolate(flat) lamp: vec4<f32>,
    // where it lies in the model's own frame; of a model open round a room, the sides of that
    // room showing the eye their outer faces, a bit each as wallOf numbers them, and past them
    // (eyeWithin) whether the eye stands among its rooms; how much of its room's light it takes
    @location(9) local: vec3<f32>,
    @location(10) @interpolate(flat) near: u32,
    @location(11) indoor: f32,
}

// the bit of Stood.near telling that the eye stands in the box of the model's rooms
const eyeWithin: u32 = 4u;

// modelHangs reports whether the vertex of the last word last is of the leaf hung on a hinge.
fn modelHangs(last: u32) -> bool {
    return ((last >> 24u) & modelHung) != 0u;
}

@vertex
fn vs_main(
    @location(0) a: vec4<u32>,
    @location(1) b: vec4<u32>,
    @location(2) c: vec2<u32>,
    @location(3) at: vec4<f32>,
    @location(4) way: vec4<f32>,
    @location(5) wash: vec4<f32>,
    @location(6) lamps: vec4<f32>,
    @location(7) more: vec4<f32>,
) -> Stood {
    let posed = modelPosed(modelAt(a), modelOut(a.w), b.w, c.x,
        modelRow(c.y, U.SolidPose, way.z));
    let along = way.xy;
    let side = vec2<f32>(-along.y, along.x);
    var s: Stood;
    // a bay of a wall is stretched along it to fill it
    var wide = 1.0;
    if way.w > 0.0 {
        wide = way.w;
    }
    s.world = vec3<f32>(at.xy + along * posed.at.x * wide + side * posed.at.y,
        at.z + posed.at.z);
    s.clip = clipOf(s.world);
    s.out = vec3<f32>(along * posed.out.x + side * posed.out.y, posed.out.z);
    s.uv = modelUV(b.xyz);
    s.colour = modelColour(b.z);
    s.word = b.z;
    s.last = c.y;
    s.local = posed.at;
    var room = modelRoom(c.y);
    let leaf = modelHangs(c.y);
    if leaf {
        room = u32(wash.w + 0.5);
    }
    s.wash = vec4<f32>(wash.rgb, lampShare(lamps, more, room));
    s.lamp = vec4<f32>(0.0, 0.0, 0.0, -1.0);
    s.indoor = 0.0;
    if room > 0u {
        s.lamp.w = 0.0;
        s.indoor = 1.0;
        if U.SolidLamps > 0.0 {
            let hung = modelLamp(room, U.SolidLamps);
            s.lamp = vec4<f32>(at.xy + along * hung.x + side * hung.y, at.z + hung.z, hung.w);
        }
        if leaf {
            // the face toward its room's lamp lit as the room, the other as much less of it as
            // it faces away
            s.indoor = 0.0;
            if s.lamp.w > 0.0 {
                let toward = s.lamp.xy - s.world.xy;
                s.indoor = clamp(1.0 + dot(s.out.xy, toward) / max(length(toward), 1e-3),
                    0.0, 1.0);
            }
        }
    }
    s.near = 0u;
    let eye = U.SolidEye - vec3<f32>(at.xy, at.z);
    let stood = vec3<f32>(dot(eye.xy, along), dot(eye.xy, side), eye.z);
    if all(stood > U.SolidRoomsFrom.xyz) && all(stood < U.SolidRoomsTo.xyz) {
        s.near |= 1u << eyeWithin;
    }
    if U.SolidOpen.x > 0.5 {
        let from = U.SolidRoomFrom.xy;
        let to = U.SolidRoomTo.xy;
        let mid = 0.5 * (from + to);
        let centre = at.xy + along * mid.x + side * mid.y;
        for (var j = 0u; j < 4u; j++) {
            if shows(wallOf(j, along, 0.5 * (to - from)), centre, at.z + U.SolidRoomFrom.z,
                at.z + U.SolidRoomTo.z) {
                s.near |= 1u << j;
            }
        }
    }
    var reached = groundShadeAt(s.world.xy, max(posed.at.z, 0.0), 0.25 * at.w);
    if U.Cover > 0.0 && U.CloudsShadeFigures > 0.5 {
        reached *= 1.0 - cloudShade(cloudsShadeAt(s.world, at.w));
    }
    s.lit = vec4<f32>(lampLightAt(s.world), reached);
    return s;
}

@fragment
fn fs_main(s: Stood) -> @location(0) vec4<f32> {
    let surface = modelSurface(s.last, s.word, s.uv, s.world, normalize(s.out));
    let drawn = modelPaint(s.colour, s.word, s.uv);
    if drawn.a < 0.5 {
        discard;
    }
    let paint = mix(drawn.rgb, drawn.rgb * s.wash.rgb, modelMark(s.last, s.word, s.uv));
    let glass = modelGlass(s.last);
    var section = false;
    if U.SolidOpen.x > 0.5 && !modelHangs(s.last) {
        let from = U.SolidRoomFrom;
        let to = U.SolidRoomTo;
        let q = s.local;
        // how far in of its sides a face still lies on them
        let by = to.w;
        var cut = q.z > to.z - by;
        let low = from.z + U.SolidOpen.y * (to.z - from.z);
        let past = vec4<bool>(q.y > to.y - by, q.y < from.y + by, q.x > to.x - by,
            q.x < from.x + by);
        for (var j = 0u; j < 4u; j++) {
            cut = cut || (((s.near >> j) & 1u) == 1u && past[j] && q.z > low);
        }
        // a roof's eaves hanging under the room's top outside its walls
        cut = cut || (modelRoom(s.last) == 0u && normalize(s.out).z > 0.3 &&
            q.z > 0.5 * (from.z + to.z));
        if cut {
            discard;
        }
        section = !glass && dot(s.out, U.SolidEye - s.world) < 0.0;
    }
    // a pane seen into: every other pixel of it the glass, the room behind it in the rest;
    // seen out by from within, none of it; from behind by an eye outside, the day beyond it
    let px = vec2<u32>(s.clip.xy);
    var beyond = false;
    if glass && U.SolidPainted < 0.5 {
        if dot(s.out, U.SolidEye - s.world) < 0.0 {
            if ((s.near >> eyeWithin) & 1u) == 1u {
                discard;
            }
            beyond = true;
        } else if ((px.x + px.y) & 1u) == 0u {
            discard;
        }
    }
    if givenWay(s.clip.xy, s.clip.z) {
        discard;
    }
    let sun = lightWay();
    var day = 0.0;
    if sun.z > 0.0 {
        day = 1.0;
    }
    let out = surface.out;
    let diffuse = max(dot(out, sun), 0.0) * day;
    // what the lit ground throws back up a wall
    let bounce = 0.45 * (1.0 - abs(out.z)) * max(sun.z, 0.0);
    let light = U.Ambience + U.LightColor * (diffuse + bounce) * U.LightStrength * s.lit.w
        + s.lit.rgb;
    let toward = normalize(U.SolidEye - s.world);
    let gleam = modelGleam(surface, paint, toward, sun);
    var rgb = paint * light * (1.0 - modelMirror(surface))
        + gleam * U.LightColor * U.LightStrength * s.lit.w * day
        + modelMirrored(surface, paint, toward, vec3<f32>(0.0, 0.0, 1.0), modelSky(),
            modelGround());
    if modelShines(s.word) {
        rgb = max(rgb, paint);
    }
    // its glow its windows': lit as the sky's light goes, as a solid's are
    let dusk = 1.0 - smoothstep(0.08, 0.2, dot(U.Ambience, vec3<f32>(0.3, 0.59, 0.11)));
    rgb = max(rgb, surface.glow * dusk);
    if s.lamp.w >= 0.0 {
        // in a room: what of the day falls in thrown round it, and its own lamp
        var indoors = lampLightIndoors(s.world) + U.Ambience * U.SolidIndoor.x
            + U.LightColor * U.LightStrength * U.SolidIndoor.y * max(sun.z, 0.0) * s.lit.w;
        if s.lamp.w > 0.0 {
            indoors += U.SolidLamp * s.wash.w * dusk * hungLamp(s.world, out, s.lamp.xyz,
                s.lamp.w);
        }
        rgb = mix(rgb, paint * indoors, s.indoor);
    }
    if section {
        // the wall's section in its outer colour, lit from above as the outside is
        rgb = drawn.rgb * s.wash.rgb * (U.Ambience + U.LightColor * U.LightStrength * s.lit.w *
            max(sun.z, 0.0) * day + s.lit.rgb);
    }
    if glass {
        rgb = mix(rgb, U.SolidLamp * 1.15, dusk * s.wash.w);
    }
    if beyond {
        rgb = beyondPane();
    }
    if U.SolidHaze.x > 0.0 {
        rgb = mix(rgb, U.Fog, 1.0 - exp(-hazeDepth(s.world) / U.SolidHaze.x));
    }
    if U.SolidSight.w > 0.0 {
        let far = distance(s.world.xy, U.SolidSight.xy);
        rgb = mix(rgb, U.Fog, smoothstep(U.SolidSight.z, U.SolidSight.w, far));
    }
    return vec4<f32>(rgb, 1.0);
}
