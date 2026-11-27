// The ground of a level's meshes (board/mapfile's ground.bin), a vertex three words: its place
// from the tile's corner U.MeshTile.xy in 1/128 m with its surface's kind, whose look is
// image0's column of that kind (its colour, then its detail's tile, the tile's side and how much
// what stands on it sways: mesh.Config.Kinds), and the shade it takes, its height in steps
// U.MeshTile.z over the mesh's base U.MeshTile.w and the way up off the ground. Drawn through
// U.MeshViewProj as the relief's mesh is (camera.Transform, sunk by U.MeshBend·d² off
// U.MeshEye), in the frame's light and air; the ground from afar (U.MeshSectors.w) only where
// no sector is drawn of its own (meshDrawn).

struct Piece {
    @builtin(position) clip: vec4<f32>,
    @location(0) world: vec3<f32>,
    @location(1) normal: vec3<f32>,
    @location(2) @interpolate(flat) paint: vec3<f32>,
    @location(3) @interpolate(flat) taken: f32,
    // its detail's tile in GroundDetail from 1 (0 none), the tile's side, how much sways
    @location(4) @interpolate(flat) look: vec3<f32>,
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
    let look = round(textureLoad(image0, vec2<i32>(D.rect0.xy + kind + vec2<f32>(0.0, 1.0)), 0)
        * 255.0);
    s.look = vec3<f32>(look.r, (look.g + 256.0 * look.b) / meshSideStep, look.a / 255.0);
    s.taken = f32(t);
    return s;
}

// fs_main is the ground's colour at its point, its kind's grained by its detail where seen
// (meshGrain), in the sun's light as the frame's shade lets it reach and the lamps' where it
// takes theirs (lightOn), darkened as much as the clouds over it take of the sun where it takes
// their shadow (the atmosphere's, cast while U.Cover is over 0), turned to the Fog as far off as
// the air hazes it (U.Visibility, 0 clear). A step's face is drawn from either side, lit as its
// way up says.
@fragment
fn fs_main(s: Piece) -> @location(0) vec4<f32> {
    // asked before a fragment may be let go: what follows needs no derivative; a pixel's
    // ground across and down the screen
    let across = vec2<f32>(length(dpdx(s.world.xy)), length(dpdy(s.world.xy)));
    let pixel = max(across.x, across.y);
    if U.MeshSectors.w > 0.5 && !meshDrawn(s.world.xy) {
        discard;
    }
    let sun = lightWay();
    var lit = 0.0;
    if sun.z > 0.0 {
        lit = 1.0;
        if takes(s.taken, takesRelief) || takes(s.taken, takesBlocks) {
            lit = groundShadeOf(s.world.xy).r;
        }
    }
    let light = lightOn(normalize(s.normal), sun, s.world, lit, takes(s.taken, takesLamps));
    var paint = s.paint;
    if s.look.x > 0.5 && U.DetailPx > 0.0 {
        paint *= meshGrain(s.world.xy, s.look, pixel, sqrt(across.x * across.y));
    }
    var rgb = paint * light;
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

// the steps a tile's side is told in, a kind's column (mesh.SideStep): a tenth of a world unit
const meshSideStep: f32 = 10.0;

// how many times finer a detail's near octave is than its far one (painter.Detail)
const meshNear: f32 = 8.0;

// of an octave's tile, how far its grain shifts at a full lean; how much lighter what sways
// wholly is under a gust's middle in a full wind; the gust a band of the light begins at
const meshSwayShift: f32 = 0.05;
const meshSwaySheen: f32 = 0.3;
const meshSwayBand: f32 = 0.15;

// meshGrain is what the detail look tells (its tile, the tile's side, how much sways) makes of
// the ground's colour at p, where a pixel spans pixel world units at its widest and fine on
// the mean of its two ways: the tile's tone, doubled round a half, in two octaves, the far one
// seen as its texel comes to span two pixels, none where a pixel spans more, the near one a
// meshNear of its side laid over it as its texel comes to span a fine pixel; where what stands
// sways, the grain leans with the wind and lightens under its gusts, in bands as the light is.
// 1 where neither octave is seen.
fn meshGrain(p: vec2<f32>, look: vec3<f32>, pixel: f32, fine: f32) -> vec3<f32> {
    let side = look.y;
    let texel = side / U.DetailPx;
    let far = smoothstep(1.0, 2.0, texel / max(pixel, 1e-6));
    if far <= 0.0 {
        return vec3<f32>(1.0);
    }
    let near = smoothstep(0.5, 1.0, texel / meshNear / max(fine, 1e-6));
    var lean = vec2<f32>(0.0);
    var sheen = 0.0;
    if look.z > 0.0 {
        let gust = gustAt(p, pixel);
        lean = windLeanUnder(look.z, gust) * meshSwayShift;
        sheen = gust * windStrength() * look.z * meshSwaySheen;
        if U.Bands > 0.5 {
            sheen = step(meshSwayBand, gust * windStrength()) * look.z * meshSwaySheen;
        }
    }
    let tile = detailTile(look.x - 1.0);
    var tone = vec3<f32>(0.0);
    if near < 1.0 {
        tone = meshOctave(tile, p + lean * side, side);
    }
    if near > 0.0 {
        let small = side / meshNear;
        tone = mix(tone, meshOctave(tile, p + lean * small, small), near);
    }
    return mix(vec3<f32>(1.0), tone * 2.0 * (1.0 + sheen), far);
}

// meshOctave is the tone at p of the detail's tile at tile in GroundDetail laid side a side,
// blended by the sampler, the tile's border carrying it across the seam.
fn meshOctave(tile: vec2<f32>, p: vec2<f32>, side: f32) -> vec3<f32> {
    let size = vec2<f32>(textureDimensions(GroundDetail));
    let at = tile + 0.5 + fract(p / side) * U.DetailPx;
    return textureSampleLevel(GroundDetail, linear, at / size, 0.0).rgb;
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
