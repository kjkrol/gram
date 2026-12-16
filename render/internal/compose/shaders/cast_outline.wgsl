// The shadows of what stands over an outline, laid over the ground the frame drew as cast.wgsl's
// are, an instance a cast: its caster's middle (x, y) and the way away from the light (z, w); how
// far off the caster it begins, how long it is drawn out, how far in it fades and how dark it is;
// the rectangle of the viewport it may cover, pixels; the eight corners of the outline off the
// middle, round from x towards y, one told again where it has fewer. A pixel's ground point lies
// in the shadow where the outline, moved along the light's way by any share of the length, holds
// it: within every side of the shape so drawn out, each worked out once a cast as a line of the
// world (its way out over the fade, and how far along it the line lies).

struct Shade {
    @builtin(position) clip: vec4<f32>,
    @location(0) @interpolate(flat) s0: vec3<f32>,
    @location(1) @interpolate(flat) s1: vec3<f32>,
    @location(2) @interpolate(flat) s2: vec3<f32>,
    @location(3) @interpolate(flat) s3: vec3<f32>,
    @location(4) @interpolate(flat) s4: vec3<f32>,
    @location(5) @interpolate(flat) s5: vec3<f32>,
    @location(6) @interpolate(flat) s6: vec3<f32>,
    @location(7) @interpolate(flat) s7: vec3<f32>,
    @location(8) @interpolate(flat) near: vec3<f32>,
    @location(9) @interpolate(flat) far: vec3<f32>,
    @location(10) @interpolate(flat) veil: f32,
}

@vertex
fn vs_main(
    @builtin(vertex_index) vid: u32,
    @location(0) at: vec4<f32>,
    @location(1) drawn: vec4<f32>,
    @location(2) rect: vec4<f32>,
    @location(3) a: vec4<f32>,
    @location(4) b: vec4<f32>,
    @location(5) c: vec4<f32>,
    @location(6) d: vec4<f32>,
) -> Shade {
    var across = array<f32, 6>(0.0, 1.0, 0.0, 1.0, 1.0, 0.0);
    var down = array<f32, 6>(0.0, 0.0, 1.0, 0.0, 1.0, 1.0);
    let px = mix(rect.xy, rect.zw, vec2<f32>(across[vid], down[vid]));
    var s: Shade;
    s.clip = vec4<f32>(px.x / U.ViewSize.x * 2.0 - 1.0, 1.0 - px.y / U.ViewSize.y * 2.0, 0.0, 1.0);
    let way = at.zw;
    let from = at.xy + way * drawn.x;
    s.s0 = sideOf(a.xy, a.zw, from, way, drawn);
    s.s1 = sideOf(a.zw, b.xy, from, way, drawn);
    s.s2 = sideOf(b.xy, b.zw, from, way, drawn);
    s.s3 = sideOf(b.zw, c.xy, from, way, drawn);
    s.s4 = sideOf(c.xy, c.zw, from, way, drawn);
    s.s5 = sideOf(c.zw, d.xy, from, way, drawn);
    s.s6 = sideOf(d.xy, d.zw, from, way, drawn);
    s.s7 = sideOf(d.zw, a.xy, from, way, drawn);
    // the sides the corners draw as they move: as wide across the way as the outline
    let over = vec2<f32>(-way.y, way.x);
    let o1 = vec4<f32>(dot(a.xy, over), dot(a.zw, over), dot(b.xy, over), dot(b.zw, over));
    let o2 = vec4<f32>(dot(c.xy, over), dot(c.zw, over), dot(d.xy, over), dot(d.zw, over));
    let lo = min(min(min(o1.x, o1.y), min(o1.z, o1.w)), min(min(o2.x, o2.y), min(o2.z, o2.w)));
    let hi = max(max(max(o1.x, o1.y), max(o1.z, o1.w)), max(max(o2.x, o2.y), max(o2.z, o2.w)));
    let fade = max(drawn.z, 1e-3);
    let off = dot(from, over);
    s.near = vec3<f32>(-over, -(off + lo)) / fade;
    s.far = vec3<f32>(over, off + hi) / fade;
    s.veil = drawn.w;
    return s;
}

// sideOf is the outline's side from a to b once the outline, standing round from, has moved
// drawn.y along way: the way out of it and how far along that way it lies in the world, both
// over the fade drawn.z; a side of no length holds everything.
fn sideOf(a: vec2<f32>, b: vec2<f32>, from: vec2<f32>, way: vec2<f32>,
    drawn: vec4<f32>) -> vec3<f32> {
    let e = b - a;
    let l = length(e);
    if l < 1e-4 {
        return vec3<f32>(0.0, 0.0, 1e9);
    }
    let out = vec2<f32>(e.y, -e.x) / l;
    let lies = dot(out, a + from) + drawn.y * max(dot(out, way), 0.0);
    return vec3<f32>(out, lies) / max(drawn.z, 1e-3);
}

struct Laid {
    @location(0) color: vec4<f32>,
    @builtin(frag_depth) depth: f32,
}

@fragment
fn fs_main(s: Shade) -> Laid {
    let depth = depthAt(s.clip.xy);
    if depth <= 0.0 {
        discard; // nothing drawn there
    }
    let px = s.clip.xy - U.ViewAt;
    let w = U.Unproject * vec4<f32>(px.x / U.ViewSize.x * 2.0 - 1.0,
        1.0 - px.y / U.ViewSize.y * 2.0, depth, 1.0);
    let p = w.xy / w.w;
    var in = min(s.near.z - dot(s.near.xy, p), s.far.z - dot(s.far.xy, p));
    in = min(in, min(s.s0.z - dot(s.s0.xy, p), s.s1.z - dot(s.s1.xy, p)));
    in = min(in, min(s.s2.z - dot(s.s2.xy, p), s.s3.z - dot(s.s3.xy, p)));
    in = min(in, min(s.s4.z - dot(s.s4.xy, p), s.s5.z - dot(s.s5.xy, p)));
    in = min(in, min(s.s6.z - dot(s.s6.xy, p), s.s7.z - dot(s.s7.xy, p)));
    let a = s.veil * smoothstep(0.0, 1.0, clamp(in, 0.0, 1.0));
    if a < 0.002 {
        discard;
    }
    return Laid(vec4<f32>(0.0, 0.0, 0.0, a), depth);
}
