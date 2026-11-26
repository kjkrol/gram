// The ground as triangles, an instance each: its three corners in the world, a channel of its
// colour riding with each, and the way up off the ground at each, the first with the shade its
// kind takes (render.Taking). Drawn through U.MosaicViewProj as the relief's mesh is
// (camera.Transform, sunk by U.MosaicBend·d² off U.MosaicEye), flat in the frame's light and air:
// the plane's where it stands, the ground told from afar elsewhere it is seen (mosaicDrawn).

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
    // asked before a fragment may be let go: what follows needs no derivative
    let pixel = max(length(dpdx(s.world.xy)), length(dpdy(s.world.xy)));
    if U.MosaicParts.x > 0.0 && !mosaicDrawn(s.world.xy, U.MosaicParts.w > 0.5) {
        discard;
    }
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

// the band either side of a part's edge the plane and the ground from afar both stand in, so
// no line of sight slips between their edges: metres
const mosaicBand = 16.0;

// mosaicDrawn reports whether the plane (afar false) or the ground told from afar stands at p:
// the plane in the parts it is laid in, the ground from afar in the others seen, each a band
// past their edge (image0, a pixel a part of U.MosaicParts.z a side, U.MosaicParts.xy across
// and down: red the plane laid, green seen, blue the neighbours laid, a bit each, W E N S NW NE
// SW SE).
fn mosaicDrawn(p: vec2<f32>, afar: bool) -> bool {
    let side = U.MosaicParts.z;
    let cell = clamp(floor(p / side), vec2<f32>(0.0), U.MosaicParts.xy - 1.0);
    let held = textureLoad(image0, vec2<i32>(D.rect0.xy + cell), 0);
    let at = p - cell * side;
    var near = 0u;
    if at.x < mosaicBand {
        near |= 1u;
    }
    if at.x > side - mosaicBand {
        near |= 2u;
    }
    if at.y < mosaicBand {
        near |= 4u;
    }
    if at.y > side - mosaicBand {
        near |= 8u;
    }
    near |= select(0u, 16u, (near & 5u) == 5u) | select(0u, 32u, (near & 6u) == 6u) |
        select(0u, 64u, (near & 9u) == 9u) | select(0u, 128u, (near & 10u) == 10u);
    let laid = u32(round(held.b * 255.0));
    if afar {
        return held.g > 0.5 && (held.r < 0.5 || (~laid & near) != 0u);
    }
    return held.r > 0.5 || (laid & near) != 0u;
}
