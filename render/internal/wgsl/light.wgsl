// The frame's light, in every shader: U.LightWay is the way towards the distant light,
// U.LightStrength how much it lights a surface facing it square on, U.LightColor and
// U.AmbientColor the colours of its light and of the ambient light, U.Ambience the light every
// surface gets anyway; the Lights image holds the picture's lamps (render's light.Grid), a grid
// of cells from U.LampGrid.xy, each U.LampGrid.z a side, naming the lamps that reach it, and
// under them the shelters' rows.

// shadowReach is how many times its caster's height a shadow reaches at most, whatever casts it
// (light.ShadowReach).
const shadowReach: f32 = 6.0;

// lightWay is the way towards the distant light, of length 1.
fn lightWay() -> vec3<f32> {
    return U.LightWay / max(length(U.LightWay), 1e-6);
}

const lampCells: i32 = 64;
const lampSlots: u32 = 6u;
const lampRow: u32 = 16u;
const lampRows: i32 = 64;
// how far past a cone's edge, in the cosine of the angle, its light fades out
const coneSoft: f32 = 0.15;

// lampTexel is the texel j of the lamp k (light.Grid's Pixels): where it stands, how high and
// how far it reaches, its colour, its way and its cone, the shelter it burns under.
fn lampTexel(k: u32, j: u32) -> vec4<f32> {
    let at = vec2<i32>(i32((k % lampRow) * 16u + j), lampCells + i32(k / lampRow));
    return textureLoad(Lights, at, 0);
}

// a texel's two bytes as the 16 bits they hold, in the grid's cells: 256 steps a cell
const lampFixed: vec2<f32> = vec2<f32>(0.99609375, 255.0);
// how many cells before the grid's start a lamp's place is written from
const lampBefore: f32 = 96.0;

// which lamps light a place, beside those burning under one shelter (its row and one more, 0 the
// open): every lamp, or those under any shelter
const lampsAll: i32 = -1;
const lampsIndoors: i32 = -2;

// lampsLight is the light at the world point p of the lamps of: each fading by the square of
// the share of its reach left, and past the edge of its cone.
fn lampsLight(p: vec3<f32>, of: i32) -> vec3<f32> {
    var sum = vec3<f32>(0.0);
    if U.LampGrid.z <= 0.0 {
        return sum;
    }
    let c = vec2<i32>(floor((p.xy - U.LampGrid.xy) / U.LampGrid.z));
    if c.x < 0 || c.y < 0 || c.x >= lampCells || c.y >= lampCells {
        return sum;
    }
    let n = u32(textureLoad(Lights, vec2<i32>(c.x * 4, c.y), 0).x * 255.0 + 0.5);
    for (var s = 0u; s < lampSlots; s = s + 1u) {
        if s >= n {
            break;
        }
        let t = textureLoad(Lights, vec2<i32>(c.x * 4 + 1 + i32(s / 2u), c.y), 0) * 255.0 + 0.5;
        var k = u32(t.x) + 256u * u32(t.y);
        if s % 2u == 1u {
            k = u32(t.z) + 256u * u32(t.w);
        }
        let place = lampTexel(k, 0u);
        let span = lampTexel(k, 1u);
        let at = vec3<f32>(
            U.LampGrid.xy + (vec2<f32>(dot(place.xy, lampFixed), dot(place.zw, lampFixed))
                - lampBefore) * U.LampGrid.z,
            U.LampLow + dot(span.xy, lampFixed) * U.LampGrid.z);
        let reach = dot(span.zw, lampFixed) * U.LampGrid.z;
        let d = distance(p, at);
        if d >= reach {
            continue;
        }
        if of != lampsAll {
            let under = i32(dot(lampTexel(k, 4u).xy, vec2<f32>(255.0, 65280.0)) + 0.5);
            if (of == lampsIndoors && under == 0) || (of >= 0 && under != of) {
                continue;
            }
        }
        let left = 1.0 - d / reach;
        var lit = left * left;
        let cone = lampTexel(k, 3u) * (255.0 / 127.0) - 128.0 / 127.0;
        let aim = length(cone.xyz);
        if aim > 0.5 && d > 0.0 {
            lit *= smoothstep(cone.w - coneSoft, cone.w, dot(p - at, cone.xyz) / (d * aim));
        }
        let color = lampTexel(k, 2u);
        sum += color.rgb * (color.a * 16.0 * lit);
    }
    return sum;
}

// lampLightAt is every lamp's light at the world point p.
fn lampLightAt(p: vec3<f32>) -> vec3<f32> {
    return lampsLight(p, lampsAll);
}

// lampLightUnder is the light at the world point p of the lamps burning under the shelter of
// row alone: no lamp of the open air shines through a wall.
fn lampLightUnder(p: vec3<f32>, row: u32) -> vec3<f32> {
    return lampsLight(p, i32(row) + 1);
}

// lampLightIndoors is the light at the world point p of the lamps burning under any shelter.
fn lampLightIndoors(p: vec3<f32>) -> vec3<f32> {
    return lampsLight(p, lampsIndoors);
}

// The roofs over the world (render.Shelter), a row each of the frame's Lights image under its
// lamps, a float32
// a texel in its four bytes: the shelter's floor, its shares of the sky's light and of the sun's
// thrown round, its lamp's light and whether it burns by day, how many openings it has, where
// its lamp hangs and how high over the floor (0: nowhere, its light even), then each opening's
// line from A to B and its bottom and top over the floor. A thing drawn under one
// carries its row and one more past the bits of its Taking and of givesWay (shelterOf).
const shelterOpenings: u32 = 32u;
const shelterHead: u32 = 12u;
// how many texels a shelter's row holds, and how many rows a column of them holds under the
// lamps, the next row the first of the column beside it
const shelterTexels: u32 = 204u;
const shelterColumn: u32 = 8064u;
// how much of a hung lamp's light a surface gets whichever way it faces, thrown round, and how
// much straight from it right under it
const hungRound: f32 = 0.35;
const hungUnder: f32 = 0.9;

// hungLamp is the share of the light of a lamp hung at at, over above the floor, that a surface
// at p facing n takes: all of it, evenly, where it hangs nowhere (over 0).
fn hungLamp(p: vec3<f32>, n: vec3<f32>, at: vec3<f32>, over: f32) -> f32 {
    if over <= 0.0 {
        return 1.0;
    }
    let to = at - p;
    let d = max(length(to), 1e-3);
    let far = d / over;
    return hungRound + hungUnder * max(dot(n, to / d), 0.0) * 2.0 / (1.0 + far * far);
}
const shelterBit: u32 = 512u;

fn shelterFloat(row: u32, k: u32) -> f32 {
    let at = vec2<i32>(i32((row / shelterColumn) * shelterTexels + k),
        lampCells + lampRows + i32(row % shelterColumn));
    return bitcast<f32>(pack4x8unorm(textureLoad(Lights, at, 0)));
}

// shelterOf is the shelter the float t of a Taking's bits names, its row and one more: 0 in the
// open.
fn shelterOf(t: f32) -> u32 {
    return u32(t + 0.5) / shelterBit;
}

// sunThrough is 1 where the way from p toward the distant light, way, leaves the shelter of row
// by one of its n openings over its floor, else 0: a wall or the roof stops it. A shelter is
// taken for convex: what leaves it by one opening crosses no other wall.
fn sunThrough(p: vec3<f32>, row: u32, floor: f32, n: u32, way: vec3<f32>) -> f32 {
    for (var k = 0u; k < shelterOpenings; k = k + 1u) {
        if k >= n {
            break;
        }
        let at = shelterHead + 6u * k;
        let a = vec2<f32>(shelterFloat(row, at), shelterFloat(row, at + 1u));
        let run = vec2<f32>(shelterFloat(row, at + 2u), shelterFloat(row, at + 3u)) - a;
        let den = way.x * run.y - way.y * run.x;
        if abs(den) < 1e-6 {
            continue;
        }
        let to = a - p.xy;
        let t = (to.x * run.y - to.y * run.x) / den;
        let on = (to.x * way.y - to.y * way.x) / den;
        if t <= 0.0 || on < 0.0 || on > 1.0 {
            continue;
        }
        let h = p.z + t * way.z - floor;
        if h >= shelterFloat(row, at + 4u) && h <= shelterFloat(row, at + 5u) {
            return 1.0;
        }
    }
    return 0.0;
}

// shelteredLight is the light on a surface facing up at the world point p under the shelter of
// row, lamps the frame's lamps' on it: the distant light's where its way leaves the shelter by
// an opening, the shelter's share of the sky's and of the distant light's thrown round, and its
// own lamp as the sky's light goes (as a lit window, the moon's light as strong as a low sun's),
// or by day too.
fn shelteredLight(p: vec3<f32>, row: u32, lamps: vec3<f32>) -> vec3<f32> {
    let floor = shelterFloat(row, 0u);
    let way = lightWay();
    var sun = vec3<f32>(0.0);
    if way.z > 0.0 {
        let through = sunThrough(p, row, floor, u32(shelterFloat(row, 7u)), way);
        sun = U.LightColor * U.LightStrength * way.z * (through + shelterFloat(row, 2u));
    }
    let lamp = vec3<f32>(shelterFloat(row, 3u), shelterFloat(row, 4u), shelterFloat(row, 5u));
    let burns = shelterBurns(shelterFloat(row, 6u) > 0.5);
    let over = shelterFloat(row, 10u);
    let hung = vec3<f32>(shelterFloat(row, 8u), shelterFloat(row, 9u), floor + over);
    return lamps + U.Ambience * shelterFloat(row, 1u) + sun +
        lamp * burns * hungLamp(p, vec3<f32>(0.0, 0.0, 1.0), hung, over);
}

// shelterBurns is how much a shelter's own lamp burns: as the sky's light goes, as a lit window
// does, or wholly where it burns by day too.
fn shelterBurns(byDay: bool) -> f32 {
    if byDay {
        return 1.0;
    }
    return 1.0 - smoothstep(0.08, 0.2, dot(U.Ambience, vec3<f32>(0.3, 0.59, 0.11)));
}
