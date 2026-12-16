// The shadows of the blocks standing as shapes, baked over the relief's in a min blend that keeps
// the darkest: an instance a block, as the blocks' shader takes it, a vertex a corner of its
// shape's triangles thrown along the light onto the ground, told the triangle's other two, and
// drawn out past its sides by the penumbra there, in which the light fades in as past a block's
// edge. Red, alpha and blue as the blocks'.


struct Thrown {
    @builtin(position) clip: vec4<f32>,
    @location(0) world: vec2<f32>,
    @location(1) @interpolate(flat) pair: vec4<f32>,
    @location(2) @interpolate(flat) third: vec2<f32>,
    // how high the shape's top is over each corner, and the penumbra at each
    @location(3) @interpolate(flat) under: vec3<f32>,
    @location(4) @interpolate(flat) soft: vec3<f32>,
}

// how many times the penumbra a corner is drawn out at the most, where two sides meet sharply
const shapeMitre: f32 = 3.0;

@vertex
fn vs_main(
    @location(0) own: vec4<u32>,
    @location(1) others: vec4<u32>,
    @location(2) last: u32,
    @location(3) at: vec4<f32>,
    @location(4) size: vec4<f32>,
) -> Thrown {
    let c = bitcast<vec3<f32>>(own.xyz);
    let next = vec3<f32>(bitcast<f32>(own.w), bitcast<vec2<f32>>(others.xy));
    let prev = vec3<f32>(bitcast<vec2<f32>>(others.zw), bitcast<f32>(last));
    let sun = lightWay();
    let a = thrown(c, at, size.z, sun);
    let second = thrown(next, at, size.z, sun);
    let third = thrown(prev, at, size.z, sun);
    let b = second.xy;
    let d = third.xy;
    // the ways out of the triangle across its sides, whichever way round it lies thrown
    let round = sign((b.x - a.x) * (d.y - a.y) - (b.y - a.y) * (d.x - a.x));
    let n0 = sideOut(a.xy, b, round);
    let n2 = sideOut(d, a.xy, round);
    // half a pixel of the shade at the least, so a side is no stair
    let least = U.BakeCell / 16.0;
    let soft = max(a.z * shadowSoft, least);
    var w = a.xy;
    let out = n0 + n2;
    let long = length(out);
    if round != 0.0 && long > 1e-4 {
        w += out / long * min(2.0 / long, shapeMitre) * soft;
    }
    let s = (w - U.Strip.xy) / U.Strip.zw;
    var t: Thrown;
    t.clip = vec4<f32>(s.x * 2.0 - 1.0, 1.0 - s.y * 2.0, 0.0, 1.0);
    t.under = vec3<f32>(size.w - size.z) - vec3<f32>(c.z, next.z, prev.z);
    t.world = w;
    t.soft = max(vec3<f32>(a.z, second.z, third.z) * shadowSoft, vec3<f32>(least));
    t.pair = vec4<f32>(a.xy, b);
    t.third = d;
    return t;
}

// thrown is where the shadow of the corner c of the shape of the block at, its foot foot high,
// falls on the ground, and how far along the light's way it is thrown
fn thrown(c: vec3<f32>, at: vec4<f32>, foot: f32, sun: vec3<f32>) -> vec3<f32> {
    let from = at.xy + at.zw * c.x + vec2<f32>(-at.w, at.z) * c.y;
    let far = thrownFar(from, foot, c.z, sun);
    return vec3<f32>(from - sun.xy * far, far);
}

// sideOut is the way out of a triangle lying round across its side from a to b, of length 1;
// none of a side with no length
fn sideOut(a: vec2<f32>, b: vec2<f32>, round: f32) -> vec2<f32> {
    let along = b - a;
    let long = length(along);
    if long < 1e-6 {
        return vec2<f32>(0.0, 0.0);
    }
    return vec2<f32>(along.y, -along.x) * round / long;
}

// thrownFar is how far along the light's way, sun, the shadow of a corner rise over its shape's
// foot at from, foot high, falls: where the line from it meets the ground, found in two rounds
// from the foot's level, and never so far that it and the penumbra there pass shadowReach times
// rise (light.ShadowReach in Go).
fn thrownFar(from: vec2<f32>, foot: f32, rise: f32, sun: vec3<f32>) -> f32 {
    let z = max(sun.z, 1e-3);
    var most = 1e30;
    let across = length(sun.xy);
    if across > 1e-6 {
        most = shadowReach * max(rise, 0.0) / (across + shadowSoft);
    }
    var far = clamp(rise / z, 0.0, most);
    for (var k = 0; k < 2; k++) {
        far = clamp((foot + rise - bakedHeight(from - sun.xy * far)) / z, 0.0, most);
    }
    return far;
}

// what lies under a corner's shadow stands in it as high as the shape's top is over the corner;
// past the triangle's sides the light fades in over the penumbra
@fragment
fn fs_main(t: Thrown) -> @location(0) vec4<f32> {
    let past = pastTriangle(t.world, t.pair.xy, t.pair.zw, t.third);
    let by = sharesIn(t.world, t.pair.xy, t.pair.zw, t.third);
    let lit = clamp(past / max(dot(by, t.soft), 1e-4), 0.0, 1.0);
    let under = max(dot(by, t.under), 0.0) * (1.0 - lit);
    return vec4<f32>(lit, 1.0, 1.0 - sqrt(clamp(under / U.ShadeSpan, 0.0, 1.0)), lit);
}

// pastTriangle is how far p lies outside the triangle a, b, c, whichever way round it lies;
// under 0 within it
fn pastTriangle(p: vec2<f32>, a: vec2<f32>, b: vec2<f32>, c: vec2<f32>) -> f32 {
    let e0 = b - a;
    let e1 = c - b;
    let e2 = a - c;
    let v0 = p - a;
    let v1 = p - b;
    let v2 = p - c;
    let q0 = v0 - e0 * clamp(dot(v0, e0) / max(dot(e0, e0), 1e-12), 0.0, 1.0);
    let q1 = v1 - e1 * clamp(dot(v1, e1) / max(dot(e1, e1), 1e-12), 0.0, 1.0);
    let q2 = v2 - e2 * clamp(dot(v2, e2) / max(dot(e2, e2), 1e-12), 0.0, 1.0);
    let round = sign(e0.x * e2.y - e0.y * e2.x);
    let near = min(min(dot(q0, q0), dot(q1, q1)), dot(q2, q2));
    let within = min(min(round * (v0.x * e0.y - v0.y * e0.x), round * (v1.x * e1.y - v1.y * e1.x)),
        round * (v2.x * e2.y - v2.y * e2.x));
    return -sqrt(near) * sign(within);
}

// sharesIn is how much of each corner of the triangle a, b, c the point p is, none under 0 and
// 1 together: of the point of it nearest where p lies outside
fn sharesIn(p: vec2<f32>, a: vec2<f32>, b: vec2<f32>, c: vec2<f32>) -> vec3<f32> {
    let e0 = b - a;
    let e1 = c - a;
    let v = p - a;
    let whole = e0.x * e1.y - e0.y * e1.x;
    if abs(whole) < 1e-12 {
        return vec3<f32>(1.0, 0.0, 0.0);
    }
    let u = (v.x * e1.y - v.y * e1.x) / whole;
    let w = (e0.x * v.y - e0.y * v.x) / whole;
    let by = max(vec3<f32>(1.0 - u - w, u, w), vec3<f32>(0.0));
    return by / (by.x + by.y + by.z);
}
