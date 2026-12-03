// What lies under the ground from inside: a stretch of a structure an instance, from a to b
// along its floor, half its width either side and its room up to its roof, drawn through
// U.TubeViewProj as the ground's mesh is (camera.Transform, sunk by U.TubeBend·d² off
// U.TubeEye). The faces of a stretch, six vertices each: its floor, its roof, the wall on its
// left and on its right going from a to b, and the walls closing it at a and at b; faces says
// which of the four walls stand, a bit each, and past them whether it is the frame round a
// mouth, in the light of the day, whether it is a chamber's wall across a way in at a, drawn in
// four pieces round the doorway of the tunnel coming in, past that the look of its kind, an
// index into U.TubeLooks, past that how far its roof sinks under its room at a and at b, each
// in sinkSteps of it, and past that whether a face of it seen from outside is drawn as its
// cover, concrete in the day's light, so where the ground lies lower than its roof it stands
// covered. Where a stretch turns into another at b its left wall ends c.z short of b and its
// right wall as far past it, and where one turns into it at a its left wall begins c.w past a
// and its right wall as far before it, so the two meet on the plane between them. Where
// U.TubeFloored says the level's ground lays the floors, a stretch stands without its own.

struct Tube {
    @builtin(position) clip: vec4<f32>,
    @location(0) world: vec3<f32>,
    @location(1) @interpolate(flat) face: u32,
    // along the stretch and across it or up its wall, in world units
    @location(2) at: vec2<f32>,
    @location(3) @interpolate(flat) room: vec2<f32>, // how wide and how high the stretch is
    @location(4) @interpolate(flat) frame: f32,
    @location(5) @interpolate(flat) look: u32,
    // the way out of its face where it is seen from outside (frame 2)
    @location(6) @interpolate(flat) away: vec3<f32>,
}

const faceFloor = 0u;
const faceRoof = 1u;
const faceAcross = 4u;

const framedBit = 16u;
const doorwayBit = 32u;
const lookShift = 6u;
const lookBits = 7u;
const sinkShift = 9u;
const sinkWidth = 7u;
const sinkSteps = 127u;
const outerBit = 8388608u;

@vertex
fn vs_main(
    @builtin(vertex_index) vid: u32,
    @location(0) a: vec4<f32>, // where it begins on its floor, and half its width
    @location(1) b: vec4<f32>, // where it ends on its floor, and its room up to its roof
    // its faces, how far along its line it begins, its mitres at b and at a; a wall across a
    // way in: its faces, half its doorway's width, the doorway's floor and roof over a's
    @location(2) c: vec4<f32>,
) -> Tube {
    var across = array<f32, 6>(0.0, 1.0, 0.0, 1.0, 1.0, 0.0);
    var up = array<f32, 6>(0.0, 0.0, 1.0, 0.0, 1.0, 1.0);
    let face = vid / 6u;
    let u = across[vid % 6u];
    let v = up[vid % 6u];
    let run = b.xyz - a.xyz;
    let length = max(length(run.xy), 1e-6);
    let d = run.xy / length;
    let n = vec2<f32>(-d.y, d.x);
    let half = a.w;
    let clear = b.w;
    let faces = u32(c.x);
    // the roof's height over the floor at a and at b
    let sunk = vec2<f32>(f32((faces >> sinkShift) & sinkSteps),
        f32((faces >> (sinkShift + sinkWidth)) & sinkSteps)) / f32(sinkSteps);
    let roofs = clear * (vec2<f32>(1.0) - sunk);
    var p = a.xyz;
    var at = vec2<f32>(0.0);
    var stands = true;
    var shade = face;
    switch face {
        case 0u, 1u: { // the floor, the roof
            let side = v * 2.0 - 1.0;
            let cut = side * (c.w * (1.0 - u) - c.z * u);
            p = a.xyz + run * u + vec3<f32>(n * side * half + d * cut, 0.0);
            if face == 1u {
                p.z += mix(roofs.x, roofs.y, u);
            }
            at = vec2<f32>(c.y + u * length + cut, side * half);
            stands = face == 1u || U.TubeFloored < 0.5 || (faces & framedBit) != 0u;
        }
        case 2u, 3u: { // the walls along it
            let side = 5.0 - 2.0 * f32(face); // 1 on its left, -1 on its right
            let cut = side * (c.w * (1.0 - u) - c.z * u);
            let roof = mix(roofs.x, roofs.y, u);
            p = a.xyz + run * u + vec3<f32>(n * side * half + d * cut, v * roof);
            at = vec2<f32>(c.y + u * length + cut, v * roof);
            stands = (faces & (1u << (face - 2u))) != 0u;
        }
        default: { // the walls closing it
            let roof = select(roofs.x, roofs.y, face == 5u);
            p = a.xyz + run * f32(face - 4u) + vec3<f32>(n * (u * 2.0 - 1.0) * half, v * roof);
            at = vec2<f32>((u * 2.0 - 1.0) * half, v * roof);
            stands = (faces & (1u << (face - 2u))) != 0u;
        }
    }
    if (faces & doorwayBit) != 0u {
        // beside the doorway either side, over it and under it, across at a: the chamber's side,
        // and the tunnel's end where it reaches over the chamber's roof or under its floor, each
        // piece from one height to the other whichever is higher
        var lo = vec2<f32>(-half, 0.0);
        var hi = vec2<f32>(half, clear);
        switch face {
            case 0u: {
                hi.x = -c.y;
            }
            case 1u: {
                lo.x = c.y;
            }
            case 2u: {
                lo = vec2<f32>(-c.y, c.w);
                hi = vec2<f32>(c.y, clear);
            }
            default: {
                lo = vec2<f32>(-c.y, c.z);
                hi = vec2<f32>(c.y, 0.0);
            }
        }
        at = mix(lo, hi, vec2<f32>(u, v));
        p = a.xyz + vec3<f32>(n * at.x, at.y);
        stands = face < 4u;
        shade = faceAcross;
    }
    var t: Tube;
    let off = p.xy - U.TubeEye.xy;
    t.clip = U.TubeViewProj * vec4<f32>(p.xy, p.z - U.TubeBend * dot(off, off), 1.0);
    if !stands {
        t.clip = vec4<f32>(2.0, 2.0, 2.0, 1.0); // off the picture
    }
    t.world = p;
    t.face = shade;
    t.at = at;
    t.room = vec2<f32>(2.0 * half, clear);
    t.frame = f32((faces & framedBit) / framedBit);
    t.away = vec3<f32>(0.0);
    if (faces & outerBit) != 0u && stands && t.frame < 0.5 {
        // the way out of the face, its floor and roof leaning as they climb and sink along it
        let across = vec3<f32>(n, 0.0);
        var out = -cross(run, across);
        switch shade {
            case 1u: {
                out = cross(run + vec3<f32>(0.0, 0.0, roofs.y - roofs.x), across);
            }
            case 2u: {
                out = across;
            }
            case 3u: {
                out = -across;
            }
            case 4u: {
                out = vec3<f32>(-d, 0.0);
            }
            case 5u: {
                out = vec3<f32>(d, 0.0);
            }
            default: {}
        }
        // the camera on its outer side: its eye, or in a parallel projection (no w row) the way
        // the depth grows
        let m = U.TubeViewProj;
        var toward = U.TubeEye - p;
        if abs(m[0].w) + abs(m[1].w) + abs(m[2].w) < 1e-9 {
            toward = vec3<f32>(m[0].z, m[1].z, m[2].z);
        }
        if dot(out, toward) > 0.0 {
            t.frame = 2.0;
            t.away = normalize(out);
        }
    }
    t.look = (faces >> lookShift) & lookBits;
    return t;
}

// how far apart the lamps hang under the roof, in rooms' heights, and how far each lights
const lampEvery = 6.0;

// a look's vec4s in U.TubeLooks: its walls and whether they are rough, its floor and whether a
// road's lines run on it, its roof and whether sets stand round the stretch, its frame, its lines
const lookVec4s = 5u;

// how far apart a look's sets stand, in rooms' heights, and how thick each is
const setEvery = 1.0;
const setThick = 0.09;

// outside is the light falling on a face of a stretch seen from outside at p, its way out n,
// as on the ground: the distant light where the frame's shade lets it reach, the ambient light
// and the lamps'.
fn outside(p: vec3<f32>, n: vec3<f32>) -> vec3<f32> {
    let sun = lightWay();
    var lit = 0.0;
    if sun.z > 0.0 {
        lit = groundShadeOf(p.xy).r;
    }
    return U.Ambience + U.LightColor * max(dot(n, sun), 0.0) * lit * U.LightStrength +
        lampLightAt(p);
}

// rough is how much of the light a face of rock throws back at the point p of the world, its
// room tall high: blotches a third of that across, and finer grain in them; a wall takes its
// way along the ground and its height, the floor and the roof their place, so the rock runs on
// from stretch to stretch
fn rough(p: vec3<f32>, face: u32, tall: f32) -> f32 {
    var q = p.xy;
    if face >= 2u {
        q = vec2<f32>(p.x + p.y, p.z);
    }
    q /= 0.33 * tall;
    return 0.7 + 0.4 * noise(q) + 0.2 * noise(q * 3.7 + vec2<f32>(5.2, 1.3));
}

// fs_main is the stretch's face in the light under the ground: none of the sun's, a share of
// the air's, the frame's lamps, and the structure's own lamps under its roof, a strip every
// lampEvery heights of its room, warm, each lighting the floor and the walls about it.
@fragment
fn fs_main(t: Tube) -> @location(0) vec4<f32> {
    let k = lookVec4s * t.look;
    let wallsOf = U.TubeLooks[k];
    let floorOf = U.TubeLooks[k + 1u];
    let roofOf = U.TubeLooks[k + 2u];
    let sets = roofOf.w > 0.5;
    if t.frame > 1.5 {
        // its cover from outside: the frame's concrete
        return vec4<f32>(U.TubeLooks[k + 3u].rgb * outside(t.world, t.away), 1.0);
    }
    if t.frame > 0.5 {
        // a mouth's frame in the day's light, its top the lightest
        var shade = 0.75;
        if t.face == faceRoof {
            shade = 1.0;
        }
        let day = U.Ambience + vec3<f32>(0.35) + lampLightAt(t.world);
        return vec4<f32>(U.TubeLooks[k + 3u].rgb * shade * day, 1.0);
    }
    var rgb = wallsOf.rgb;
    let period = lampEvery * t.room.y;
    let along = t.at.x / period;
    let near = abs(fract(along) - 0.5) * 2.0; // 0 under a lamp, 1 halfway between two
    var glow = 0.0;
    if t.face == faceFloor {
        rgb = floorOf.rgb;
        if floorOf.w > 0.5 {
            // a road runs on through: a broken line down its middle, a line by each wall
            let off = abs(t.at.y) / t.room.x;
            let dash = step(fract(t.at.x / (t.room.y * 1.5)), 0.5);
            let middle = (1.0 - smoothstep(0.012, 0.024, off)) * dash;
            let edge = smoothstep(0.42, 0.432, off) * (1.0 - smoothstep(0.448, 0.46, off));
            rgb = mix(rgb, U.TubeLooks[k + 4u].rgb, max(middle, edge));
        }
    } else if t.face == faceRoof {
        rgb = roofOf.rgb;
        // the lamp itself: a strip across the roof, a lamp hung on a set narrower
        var reach = 0.25;
        if sets {
            reach = 0.06;
        }
        let strip = 1.0 - smoothstep(0.02, 0.05, near);
        let wide = 1.0 - smoothstep(reach, reach + 0.05, abs(t.at.y) / t.room.x);
        glow = strip * wide;
    }
    if wallsOf.w > 0.5 {
        rgb *= rough(t.world, t.face, t.room.y);
    }
    if sets && t.face < 4u {
        // a set: a post up each wall and a cap across the roof
        let s = fract(t.at.x / (setEvery * t.room.y));
        let on = 1.0 - smoothstep(setThick * 0.5, setThick * 0.5 + 0.02, min(s, 1.0 - s));
        let grain = 0.85 + 0.15 * noise(vec2<f32>(t.world.x + t.world.y, t.world.z) * 6.0 /
            t.room.y);
        if t.face != faceFloor {
            rgb = mix(rgb, U.TubeLooks[k + 3u].rgb * grain, on);
        }
    }
    let own = U.TubeLamp * (0.25 + 0.75 * (1.0 - near) * (1.0 - near));
    let light = U.Ambience * U.TubeSky + own + lampLightAt(t.world);
    rgb = rgb * light + vec3<f32>(1.0, 0.92, 0.75) * glow;
    return vec4<f32>(rgb, 1.0);
}
