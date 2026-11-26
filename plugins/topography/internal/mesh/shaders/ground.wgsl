// The ground of a level's meshes (board/mapfile's ground.bin), a vertex three words: its place
// from the tile's corner U.MeshTile.xy in 1/128 m with its surface's kind, whose colour is
// image0's texel, and the shade it takes, its height in steps U.MeshTile.z over the mesh's base
// U.MeshTile.w and the way up off the ground. Drawn through U.MeshViewProj as the relief's mesh
// is (camera.Transform, sunk by U.MeshBend·d² off U.MeshEye), flat in the frame's light and air;
// the ground from afar (U.MeshSectors.w) only where no sector is drawn of its own (meshDrawn).

struct Piece {
    @builtin(position) clip: vec4<f32>,
    @location(0) world: vec3<f32>,
    @location(1) normal: vec3<f32>,
    @location(2) @interpolate(flat) paint: vec3<f32>,
    @location(3) @interpolate(flat) taken: f32,
}

// render.Shines: a surface that takes no shade at all
const meshShines: u32 = 128u;

@vertex
fn vs_main(@location(0) w: vec3<u32>) -> Piece {
    // the places' 24 bits signed, by a shift up and back
    let x = f32(bitcast<i32>(w.x << 8u) >> 8u) / 128.0;
    let y = f32(bitcast<i32>(w.y << 8u) >> 8u) / 128.0;
    let p = vec3<f32>(U.MeshTile.xy + vec2<f32>(x, y),
        (U.MeshTile.w + f32(w.z & 0xffffu)) * U.MeshTile.z);
    // the octahedron unfolded over a square turned by an eighth: (x + y, x − y), a byte each
    let a = f32((w.z >> 16u) & 255u) / 255.0 * 2.0 - 1.0;
    let b = f32(w.z >> 24u) / 255.0 * 2.0 - 1.0;
    let nx = (a + b) * 0.5;
    let ny = (a - b) * 0.5;
    let n = vec3<f32>(nx, ny, max(1.0 - abs(nx) - abs(ny), 0.0));
    var t = w.y >> 24u;
    if t == 0u {
        t = takesRelief | takesBlocks | takesClouds | takesLamps;
    } else if (t & meshShines) != 0u {
        t = 0u;
    }
    var s: Piece;
    let from = p.xy - U.MeshEye.xy;
    s.clip = U.MeshViewProj * vec4<f32>(p.xy, p.z - U.MeshBend * dot(from, from), 1.0);
    s.world = p;
    s.normal = normalize(n + vec3<f32>(0.0, 0.0, 1e-6));
    let kind = vec2<f32>(f32(w.x >> 24u), 0.0);
    s.paint = textureLoad(image0, vec2<i32>(D.rect0.xy + kind), 0).rgb;
    s.taken = f32(t);
    return s;
}

// fs_main is the ground's colour at its point in the sun's light, the lamps' where it takes
// theirs, darkened as much as the clouds over it take of the sun where it takes their shadow
// (the atmosphere's, cast while U.Cover is over 0), turned to the Fog as far off as the air
// hazes it (U.Visibility, 0 clear). A step's face is drawn from either side, lit as its way up
// says.
@fragment
fn fs_main(s: Piece) -> @location(0) vec4<f32> {
    // asked before a fragment may be let go: what follows needs no derivative
    let pixel = max(length(dpdx(s.world.xy)), length(dpdy(s.world.xy)));
    if U.MeshSectors.w > 0.5 && !meshDrawn(s.world.xy) {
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
        rgb = mix(rgb, U.Fog, 1.0 - exp(-meshHazeDepth(s.world) / U.Visibility));
    }
    return vec4<f32>(rgb, 1.0);
}

// meshHazeDepth is how much air lies between the eye and the ground point p, world units: its
// distance from U.MeshEye, or seen from above (U.MeshHazeUp) the air over p up to that height
// along the lines of sight U.MeshHazeWay.
fn meshHazeDepth(p: vec3<f32>) -> f32 {
    if U.MeshHazeUp <= 0.0 {
        return distance(U.MeshEye, p);
    }
    return max(U.MeshHazeUp - p.z, 0.0) / max(-U.MeshHazeWay.z, 0.05);
}

// the band past a sector's edge its own meshes and the ground from afar both stand in, so no
// line of sight slips between them: metres
const meshBand = 16.0;

// meshDrawn reports whether the ground from afar stands at p: in a sector seen and drawn of no
// mesh of its own, and a band into one that is (image1, a pixel a sector of U.MeshSectors.z a
// side, U.MeshSectors.xy across and down: red drawn of its own, green seen, blue the
// neighbours drawn of their own, a bit each, W E N S NW NE SW SE).
fn meshDrawn(p: vec2<f32>) -> bool {
    let side = U.MeshSectors.z;
    let cell = clamp(floor(p / side), vec2<f32>(0.0), U.MeshSectors.xy - 1.0);
    let held = textureLoad(image1, vec2<i32>(D.rect1.xy + cell), 0);
    if held.g < 0.5 {
        return false;
    }
    if held.r < 0.5 {
        return true;
    }
    let at = p - cell * side;
    var near = 0u;
    if at.x < meshBand {
        near |= 1u;
    }
    if at.x > side - meshBand {
        near |= 2u;
    }
    if at.y < meshBand {
        near |= 4u;
    }
    if at.y > side - meshBand {
        near |= 8u;
    }
    near |= select(0u, 16u, (near & 5u) == 5u) | select(0u, 32u, (near & 6u) == 6u) |
        select(0u, 64u, (near & 9u) == 9u) | select(0u, 128u, (near & 10u) == 10u);
    let own = u32(round(held.b * 255.0));
    return (~own & near) != 0u;
}
