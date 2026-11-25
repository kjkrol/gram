// The ground as triangles, an instance each: its three corners in the world, a channel of its
// colour riding with each, and the way up off the ground at each, the first with the shade its
// kind takes (render.Taking). Drawn through U.MosaicViewProj as the relief's mesh is
// (camera.Transform, sunk by U.MosaicBend·d² off U.MosaicEye), flat in the frame's light and air.

struct Piece {
    @builtin(position) clip: vec4<f32>,
    @location(0) world: vec3<f32>,
    @location(1) normal: vec3<f32>,
    @location(2) @interpolate(flat) paint: vec3<f32>,
    @location(3) @interpolate(flat) taken: f32,
}

@vertex
fn vs_main(
    @builtin(vertex_index) vid: u32,
    @location(0) a: vec4<f32>,
    @location(1) b: vec4<f32>,
    @location(2) c: vec4<f32>,
    @location(3) na: vec4<f32>,
    @location(4) nb: vec4<f32>,
    @location(5) nc: vec4<f32>,
) -> Piece {
    var p = a.xyz;
    var n = na.xyz;
    if vid == 1u {
        p = b.xyz;
        n = nb.xyz;
    } else if vid == 2u {
        p = c.xyz;
        n = nc.xyz;
    }
    var s: Piece;
    let from = p.xy - U.MosaicEye.xy;
    s.clip = U.MosaicViewProj * vec4<f32>(p.xy, p.z - U.MosaicBend * dot(from, from), 1.0);
    s.world = p;
    s.normal = normalize(n + vec3<f32>(0.0, 0.0, 1e-6));
    s.paint = vec3<f32>(a.w, b.w, c.w);
    s.taken = na.w;
    return s;
}

// fs_main is the ground's colour at its point in the sun's light, the lamps' where its kind takes
// theirs, darkened as much as the clouds over it take of the sun where it takes their shadow
// (the atmosphere's, cast while U.Cover is over 0), turned to the Fog as far off as the air
// hazes it (U.Visibility, 0 clear).
@fragment
fn fs_main(s: Piece) -> @location(0) vec4<f32> {
    let sun = lightWay();
    var day = 0.0;
    if sun.z > 0.0 {
        day = 1.0;
    }
    let diffuse = max(dot(normalize(s.normal), sun), 0.0) * day;
    var light = U.Ambience + U.LightColor * diffuse * U.LightStrength;
    if takes(s.taken, takesLamps) {
        light += lampLightAt(s.world);
    }
    var rgb = s.paint * light;
    // a pixel at a time: the triangles outnumber the pixels, so their corners would cost more
    if U.Cover > 0.0 && U.CloudsShadeGround > 0.5 {
        let pixel = max(length(dpdx(s.world.xy)), length(dpdy(s.world.xy)));
        if takes(s.taken, takesClouds) {
            rgb *= 1.0 - cloudShade(cloudsShadeAt(s.world, pixel));
        }
    }
    if U.Visibility > 0.0 {
        rgb = mix(rgb, U.Fog, 1.0 - exp(-hazeDepth(s.world) / U.Visibility));
    }
    return vec4<f32>(rgb, 1.0);
}

// hazeDepth is how much air lies between the eye and the ground point p, world units: its
// distance from U.MosaicEye, or seen from above (U.MosaicHazeUp) the air over p up to that height
// along the lines of sight U.MosaicHazeWay.
fn hazeDepth(p: vec3<f32>) -> f32 {
    if U.MosaicHazeUp <= 0.0 {
        return distance(U.MosaicEye, p);
    }
    return max(U.MosaicHazeUp - p.z, 0.0) / max(-U.MosaicHazeWay.z, 0.05);
}
