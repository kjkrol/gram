// The roof of a building assembled along an outline, a triangle an instance: its three corners
// with its colour, the ground its building's storeys are counted from, whether it slopes, its
// building's seed and how high a storey is. Drawn and lit as the solids' roofs are, a slope in
// its tiles' courses; near, what lies over something uncovered gives way.

struct Roofed {
    @builtin(position) clip: vec4<f32>,
    @location(0) world: vec3<f32>,
    @location(1) @interpolate(flat) normal: vec3<f32>,
    // its colour, and whether it slopes
    @location(2) @interpolate(flat) tiles: vec4<f32>,
    // the lamps' light, and how much of the sun the relief and the clouds let through
    @location(3) lit: vec4<f32>,
    // how high over its building's ground it lies, and a storey
    @location(4) over: vec2<f32>,
}

@vertex
fn vs_main(
    @builtin(vertex_index) vid: u32,
    @location(0) a: vec4<f32>,
    @location(1) b: vec4<f32>,
    @location(2) c: vec4<f32>,
    @location(3) d: vec4<f32>,
) -> Roofed {
    var p = a.xyz;
    if vid % 3u == 1u {
        p = b.xyz;
    } else if vid % 3u == 2u {
        p = c.xyz;
    }
    var n = cross(b.xyz - a.xyz, c.xyz - a.xyz);
    if n.z < 0.0 {
        n = -n;
    }
    var s: Roofed;
    s.clip = clipOf(p);
    s.world = p;
    s.normal = normalize(n + vec3<f32>(0.0, 0.0, 1e-6));
    s.tiles = vec4<f32>(a.w, b.w, c.w, d.y);
    s.tiles = vec4<f32>(s.tiles.rgb * (0.92 + 0.16 * chance(vec3<f32>(d.z, 3.0, 1.0))), d.y);
    var reached = groundShadeAt(p.xy, max(p.z - d.x, 0.0), 0.25 * d.w);
    var lamps = vec3<f32>(0.0);
    if U.SolidFar < 0.5 {
        if U.Cover > 0.0 && U.CloudsShadeFigures > 0.5 {
            reached *= 1.0 - cloudShade(cloudsShadeAt(p, 4.0 * d.w));
        }
        lamps = lampLightAt(p);
    }
    s.lit = vec4<f32>(lamps, reached);
    s.over = vec2<f32>(p.z - d.x, d.w);
    return s;
}

@fragment
fn fs_main(s: Roofed) -> @location(0) vec4<f32> {
    if givenWay(s.clip.xy, s.clip.z) {
        discard;
    }
    let sun = lightWay();
    var day = 0.0;
    if sun.z > 0.0 {
        day = 1.0;
    }
    var rgb = s.tiles.rgb;
    if s.tiles.w > 0.5 {
        // the tiles' courses down the slope, faded where a pixel spans them
        let course = 0.12 * s.over.y;
        let span = fwidth(s.over.x) / max(course, 1e-3);
        let courses = 0.93 + 0.07 * step(0.5, fract(s.over.x / course));
        rgb *= mix(courses, 0.965, clamp(span, 0.0, 1.0));
    }
    let diffuse = max(dot(s.normal, sun), 0.0) * day;
    let light = U.Ambience + U.LightColor * diffuse * U.LightStrength * s.lit.w + s.lit.rgb;
    rgb = rgb * light;
    if U.SolidHaze.x > 0.0 {
        rgb = mix(rgb, U.Fog, 1.0 - exp(-hazeDepth(s.world) / U.SolidHaze.x));
    }
    if U.SolidSight.w > 0.0 {
        let far = distance(s.world.xy, U.SolidSight.xy);
        rgb = mix(rgb, U.Fog, smoothstep(U.SolidSight.z, U.SolidSight.w, far));
    }
    return vec4<f32>(rgb, 1.0);
}
