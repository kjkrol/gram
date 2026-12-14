// The ground of a level's meshes (board/mapfile's ground.bin), a vertex three words: its place from
// the tile's corner U.MeshTile.xy in 1/128 m with its surface's kind, whose look is image0's column
// of that kind (its colour, then its detail's tile, the tile's side and how much what stands on it
// sways, then how much its still water shines, how much its running water does and how fast it
// runs, then how wide that ripples and how slow it runs at the least: mesh.Config.Kinds), and the
// shade it takes with whether it stands on the shore (meshShore) and on a painted line's edge
// (meshLine), its height in steps U.MeshTile.z over the mesh's base U.MeshTile.w and the way up off
// the ground, at a corner of running water the way it runs where it leans as far as meshToldWay
// says: normalize(w.x / 2, w.y / 2, 1), w its unit way downstream. A surface under the ground
// (meshUnder) is lit as under a roof (meshUnderLight), none of the sun's light nor the clouds'
// shadow reaching it. Drawn through U.MeshViewProj as the relief's mesh is (camera.Transform, sunk
// by U.MeshBend·d² off U.MeshEye), in the frame's light and air; the ground from afar
// (U.MeshSectors.w) only where no sector is drawn of its own (meshDrawn). How deep the sea lies is
// the level's image3 (meshDepthAt), the vertices at zero. A surface whose kind's colour is clear,
// its alpha under a half, is left out, what lies behind it showing.

struct Piece {
    @builtin(position) clip: vec4<f32>,
    @location(0) world: vec3<f32>,
    @location(1) normal: vec3<f32>,
    @location(2) @interpolate(flat) paint: vec3<f32>,
    @location(3) @interpolate(flat) taken: f32,
    // its detail's tile in GroundDetail from 1 (0 none), the tile's side, how much sways
    @location(4) @interpolate(flat) look: vec3<f32>,
    // the world units a shown pixel spans there square to the line of sight: the camera's scale
    @location(5) seen: f32,
    // how much its kind's still water shines, how much its running water does, 0 none, and
    // how fast that runs at a fall of 1 in 1, world units a second; of a surface under the
    // ground, where no water lies, how far it faces up, below zero in x (meshUnderLight)
    @location(6) @interpolate(flat) water: vec3<f32>,
    // 1 at a corner on the shore, 0 at one off it: in a triangle of the sea, the shore's mark
    @location(7) shore: f32,
    // how wide its kind's running water ripples, world units (0 as the lattice's), and the least
    // speed it runs at where its corners tell their way; of a step's face (meshWall), which no
    // water runs on, the level way along it
    @location(8) @interpolate(flat) ripple: vec2<f32>,
    // at a corner of running water the level part of its way up, and 1; 0 elsewhere: over a
    // triangle, xy / z is its running corners' way
    @location(9) way: vec3<f32>,
}

// render.Shines: a surface that takes no shade at all
const meshShines: u32 = 128u;

// the bit a step's face rides with in the float of the shade it takes, past a render.Taking's
// and the library's givesWay
const meshWall: u32 = 512u;

// the bit a surface whose kind's colour is clear rides with in the float of the shade it takes,
// past meshWall
const meshClear: u32 = 1024u;

// the bit of a vertex's shade telling it lies under the ground (board/mapfile's Under), one a
// render.Taking leaves free, and the bit it rides with in the float of the shade it takes, past
// meshClear
const meshUnder: u32 = 32u;
const meshBelow: u32 = 2048u;

// the bit of a vertex's shade telling it stands on the shore (board/mapfile's Shore), one a
// render.Taking leaves free
const meshShore: u32 = 16u;

// the bit of a vertex's shade telling it stands on a painted line's edge (board/mapfile's
// Line), its way up the way out across the line, and how far out the edge is drawn, shown
// pixels: a line of any width is wider than a pixel's diagonal, lost between no pixels
const meshLine: u32 = 64u;
const meshLineOut: f32 = 0.36;

// meshUpright is the way up n, but where it lies level, as a face between steps does, leaned up
// by meshWallLean towards the sky, so a wall reads as stone in the light: shaded turned from the
// sun, lit turned to it. A slope of the land, its z over meshWallFrom, stays as it is.
fn meshUpright(n: vec3<f32>) -> vec3<f32> {
    let lean = meshWallLean * (1.0 - smoothstep(meshWallUnder, meshWallFrom, n.z));
    if lean <= 0.0 {
        return n;
    }
    return normalize(n + vec3<f32>(0.0, 0.0, lean));
}

// how far meshUpright leans a level way up; the z under which a way up is a face's, leaned
// wholly, and from which the land's, left as it is
const meshWallLean: f32 = 0.5;
const meshWallUnder: f32 = 0.01;
const meshWallFrom: f32 = 0.03;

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
    var n = vec3<f32>(nx, ny, max(1.0 - abs(nx) - abs(ny), 0.0));
    let told = w.y >> 24u;
    var t = told & ~(meshShore | meshUnder | meshLine);
    if t == 0u {
        t = takesRelief | takesBlocks | takesClouds | takesLamps;
    } else if (t & meshShines) != 0u {
        t = 0u;
    }
    if (told & meshUnder) != 0u {
        t = (t & ~takesClouds) | meshBelow;
    }
    var s: Piece;
    var at = p;
    var from = at.xy - U.MeshEye.xy;
    s.clip = U.MeshViewProj * vec4<f32>(at.xy, at.z - U.MeshBend * dot(from, from), 1.0);
    s.seen = s.clip.w * U.MeshPixel;
    if (told & meshLine) != 0u {
        at = vec3<f32>(p.xy + normalize(n).xy * meshLineOut * s.seen, p.z);
        from = at.xy - U.MeshEye.xy;
        s.clip = U.MeshViewProj * vec4<f32>(at.xy, at.z - U.MeshBend * dot(from, from), 1.0);
        n = vec3<f32>(0.0, 0.0, 1.0);
    }
    s.world = at;
    s.normal = normalize(n + vec3<f32>(0.0, 0.0, 1e-6));
    let kind = vec2<f32>(f32(w.x >> 24u), 0.0);
    let colour = textureLoad(image0, vec2<i32>(D.rect0.xy + kind), 0);
    s.paint = colour.rgb;
    let look = round(textureLoad(image0, vec2<i32>(D.rect0.xy + kind + vec2<f32>(0.0, 1.0)), 0)
        * 255.0);
    s.look = vec3<f32>(look.r, (look.g + 256.0 * look.b) / meshSideStep, look.a / 255.0);
    // through an eye, where its tile is too small to see whole there, the tile is laid meshNear
    // times wider, meshRungs times over at the most: its side told below zero then, and nothing
    // swaying. From above the ground far off is its kinds' colours alone, as a map's.
    let rung = clamp(ceil(log2(detailNear * detailWhole * max(s.seen, 1e-6)
        / max(s.look.y, 1e-6)) / meshNearBits), 0.0, meshRungs);
    if rung > 0.0 && U.MeshPerspective > 0.5 {
        s.look = vec3<f32>(s.look.x, -s.look.y * exp2(meshNearBits * rung), 0.0);
    }
    let water = textureLoad(image0, vec2<i32>(D.rect0.xy + kind + vec2<f32>(0.0, 2.0)), 0);
    s.water = vec3<f32>(water.rg, water.b * meshFlowSpan);
    if water.g > 0.0 || water.b > 0.0 {
        let run = round(textureLoad(image0, vec2<i32>(D.rect0.xy + kind + vec2<f32>(0.0, 3.0)),
            0) * 255.0);
        s.ripple = vec2<f32>((run.r + 256.0 * run.g) / meshRippleStep,
            (run.b + 256.0 * run.a) / 65535.0 * meshFlowSpan);
        s.way = vec3<f32>(s.normal.xy, 1.0);
        // running water lies level, whatever its way up tells
        s.normal = vec3<f32>(0.0, 0.0, 1.0);
    }
    if s.normal.z < meshWallUnder && water.r <= 0.0 {
        t |= meshWall;
        s.ripple = normalize(vec2<f32>(-s.normal.y, s.normal.x));
        s.look.z = 0.0;
    }
    s.normal = meshUpright(s.normal);
    if (told & meshUnder) != 0u {
        s.water.x = -max(s.normal.z, 0.01);
    }
    if colour.a < 0.5 {
        t |= meshClear;
    }
    s.taken = f32(t);
    s.shore = f32((told & meshShore) / meshShore);
    return s;
}

// fs_main is the ground's colour at its point, its kind's grained by its detail where seen
// (meshGrain), a kind's still water turned to the shallows as the sea there is shallow
// (water's SeaShallows, U.MeshShallows all but 1/e gone U.MeshShoal deep) where the level tells
// it, in the sun's light as the frame's shade lets it reach and the lamps' where it takes
// theirs (lightOn), running water lit as lying level, the sea's glint and waves over a kind's
// still water and the ripples of a kind's running water as wide as its kind says carried the
// way it runs (meshRunAt) while U.MeshWater says the water is alive (water's SeaGlintAt and
// RunningWaterOf, the lattice's), darkened as much as the clouds over it take of the sun where
// it takes their shadow (the atmosphere's, cast while U.Cover is over 0), turned to the Fog as
// far off as the air hazes it (U.Visibility, 0 clear). A step's face is drawn from either side,
// lit as its way up says (meshUpright), its grain laid along it and up it, still.
// Near the shore the sea's swell turns to it and breaks (meshShoreAt).
@fragment
fn fs_main(s: Piece) -> @location(0) vec4<f32> {
    // asked before a fragment may be let go: what follows needs no derivative. Besides the
    // world's x and y, of the shore's mark over the sea and of the height elsewhere
    let sea = s.water.x > 0.0;
    let dx = dpdx(vec3<f32>(s.world.xy, select(s.world.z, s.shore, sea)));
    let dy = dpdy(vec3<f32>(s.world.xy, select(s.world.z, s.shore, sea)));
    let wall = takes(s.taken, meshWall);
    var pixel = max(length(dx.xy), length(dy.xy));
    if wall {
        pixel = max(length(dx), length(dy));
    }
    if takes(s.taken, meshClear) || U.MeshSectors.w > 0.5 && !meshDrawn(s.world.xy) {
        discard;
    }
    // what the water's shading takes (custom: the shore from the sea, how fast running water
    // runs) worked out here, so the derivatives are not held through the light on the land
    let wets = (s.water.x > 0.0 || s.water.y > 0.0) && U.MeshWater > 0.5;
    var custom = vec4<f32>(0.0);
    if wets {
        let rise = meshRiseOf(dx, dy);
        if sea {
            if s.shore > 0.0 {
                custom = meshShoreAt(s.shore, rise);
            }
        } else {
            var way = vec2<f32>(0.0);
            if s.way.z > 0.0 {
                way = s.way.xy / s.way.z;
            }
            custom = vec4<f32>(meshRunAt(s.water.z, way, s.ripple.y, rise), 0.0, 0.0);
        }
    }
    let below = takes(s.taken, meshBelow);
    let sun = lightWay();
    var lit = 0.0;
    if sun.z > 0.0 && !below {
        lit = 1.0;
        if takes(s.taken, takesRelief) || takes(s.taken, takesBlocks) {
            lit = groundShadeOf(s.world.xy).r;
        }
    }
    var up = normalize(s.normal);
    if s.water.y > 0.0 || s.water.z > 0.0 {
        up = vec3<f32>(0.0, 0.0, 1.0);
    }
    var light = lightOn(up, sun, s.world, lit, takes(s.taken, takesLamps));
    if below {
        light += meshUnderLight(-s.water.x);
    }
    var paint = s.paint;
    if s.look.x > 0.5 && U.DetailPx > 0.0 {
        var at = s.world.xy;
        if wall {
            // from above a face is a line, and its grain read there one row of the tile drawn
            // out up it
            at = vec2<f32>(dot(s.world.xy, s.ripple), s.world.z);
        }
        paint *= meshGrain(at, s.look, s.seen, pixel);
    }
    if s.water.x > 0.0 && U.MeshSea.x > 0.0 {
        paint = SeaShallows(paint, U.MeshShallows, meshDepthAt(s.world.xy), U.MeshShoal);
    }
    var rgb = paint * light;
    // a pixel at a time: the triangles outnumber the pixels, so their corners would cost more
    var cover = 0.0;
    if U.Cover > 0.0 && U.CloudsShadeGround > 0.5 {
        if takes(s.taken, takesClouds) {
            cover = cloudsShadeAt(s.world, pixel);
        }
    }
    if wets {
        var toward = U.Toward;
        if U.MeshPerspective > 0.5 {
            toward = normalize(U.MeshEye - s.world);
        }
        var wet = vec4<f32>(0.0);
        if sea {
            wet = SeaGlintAt(s.world.xy, s.water.x, lit * (1.0 - cover), custom, pixel, toward,
                gustAt(s.world.xy, pixel));
        } else {
            wet = RunningWaterOf(s.world.xy, s.water.y, lit * (1.0 - cover), custom, pixel,
                toward, s.ripple.x);
        }
        rgb = wet.rgb + rgb * (1.0 - wet.a);
    }
    if cover > 0.0 {
        rgb *= 1.0 - cloudShade(cover);
    }
    if U.Visibility > 0.0 {
        rgb = mix(rgb, U.Fog, 1.0 - exp(-meshHazeDepth(s.world) / U.Visibility));
    }
    return vec4<f32>(rgb, 1.0);
}

// meshUnderLight is what a surface under the ground facing up as far as up says, as under its
// roof (light.Shelter), takes besides lightOn's light with none of the sun: the roof's own lamp
// as it burns now (U.MeshUnder.xyz), falling from over it, so a kerb's face takes less of it
// than the pavement on top; and of the sky's light in the shade the share alone that gets in
// (U.MeshUnder.w). The lamps are lightOn's alone and the burning is worked out ahead: either
// here, the fragment shader no longer fits Intel's SIMD16.
fn meshUnderLight(up: f32) -> vec3<f32> {
    return U.MeshUnder.xyz * up - U.Ambience * U.ShadowTint * (1.0 - U.MeshUnder.w);
}

// meshShoreAt is the shore from a point of the sea where the shore's mark stands at mark and
// rises along the world's x and y as rise says, as water's Shore tells it: the way to it, how far
// it lies, world units, and how near, 1 on it down to 0 U.MeshShoreReach off; no shore at all
// where that is 0, the sea open water to the coast. The mark is linear over a triangle, so the
// shore is where it is 1: the line through a triangle's two corners on it, exactly; none where
// the mark is even over the triangle, three corners on the shore or none.
fn meshShoreAt(mark: f32, rise: vec2<f32>) -> vec4<f32> {
    let l = length(rise);
    if l < 1e-6 || U.MeshShoreReach <= 0.0 {
        return vec4<f32>(0.0);
    }
    let far = (1.0 - mark) / l;
    return vec4<f32>(rise / l, far, clamp(1.0 - far / U.MeshShoreReach, 0.0, 1.0));
}

// meshDepthAt is how deep the sea lies at p, world units: the level's depths, image3's red a
// corner every U.MeshSea.x and U.MeshSea.y deep at full, blended between its pixels by the
// GPU's filter, held at its edge
fn meshDepthAt(p: vec2<f32>) -> f32 {
    return imageSrc3Linear(D.rect3.xy + p / U.MeshSea.x + 0.5).r * U.MeshSea.y;
}

// meshRunAt is how fast water running at flow at a fall of 1 in 1 runs over a triangle rising
// along x and y as rise says, world units a second along x and y: the way its corners tell where
// it is longer than meshToldWay, flow·√fall as the triangle falls along it and never slower than
// least, else down its slope (meshFlowAt).
fn meshRunAt(flow: f32, way: vec2<f32>, least: f32, rise: vec2<f32>) -> vec2<f32> {
    let told = length(way);
    if told <= meshToldWay {
        return meshFlowAt(flow, rise);
    }
    let along = way / told;
    let fall = max(-dot(rise, along), 0.0);
    return along * max(flow * sqrt(fall), least);
}

// meshFlowAt is how fast water running at flow at a fall of 1 in 1 runs down a triangle rising
// along x and y as rise says, world units a second along x and y: flow·√fall down its slope, as
// the lattice's ways run, none where it lies level.
fn meshFlowAt(flow: f32, rise: vec2<f32>) -> vec2<f32> {
    let fall = length(rise);
    if fall < 1e-4 {
        return vec2<f32>(0.0);
    }
    return -rise / fall * flow * sqrt(fall);
}

// meshRiseOf is how what steps dx and dy across a pixel, the world's x and y and then itself,
// rises along x and y, none where the pixel spans none of the world
fn meshRiseOf(dx: vec3<f32>, dy: vec3<f32>) -> vec2<f32> {
    let det = dx.x * dy.y - dx.y * dy.x;
    if abs(det) < 1e-12 {
        return vec2<f32>(0.0);
    }
    return vec2<f32>(dy.y * dx.z - dx.y * dy.z, dx.x * dy.z - dy.x * dx.z) / det;
}

// how far off the upright a running water's corner's way up leans where it tells the way the
// water runs: its level part's length (a told way's is 1/√5)
const meshToldWay: f32 = 0.2;

// the fastest a kind's running water is told to run at a fall of 1 in 1 (water.FlowSpan), world
// units a second
const meshFlowSpan: f32 = 64.0;

// the steps a kind's running water's ripples' width is told in, a kind's column
// (mesh.RippleStep): a hundredth of a world unit
const meshRippleStep: f32 = 100.0;

// the steps a tile's side is told in, a kind's column (mesh.SideStep): a tenth of a world unit
const meshSideStep: f32 = 10.0;

// how many times finer a detail's near octave is than its far one (painter.Detail)
const meshNear: f32 = 8.0;

// meshNear's binary logarithm, and how many times over a tile is laid meshNear times wider
// where it is too small to see whole
const meshNearBits: f32 = 3.0;
const meshRungs: f32 = 3.0;

// of an octave's tile, how far its grain shifts at a full lean; how much lighter what sways
// wholly is under a gust's middle in a full wind; the gust a band of the light begins at
const meshSwayShift: f32 = 0.05;
const meshSwaySheen: f32 = 0.3;
const meshSwayBand: f32 = 0.15;

// meshGrain is what the detail look tells (its tile, the tile's side, how much sways) makes of
// the ground's colour at p, where a shown pixel spans seen world units square to the line of
// sight and a drawn one pixel over the ground at its widest: the tile's tone, doubled round a
// half, in two octaves each seen as the lattice's detail is by how many shown pixels its tile
// spans at the camera's scale (whole from detailNear·detailWhole, gone under
// detailFar·detailWhole), so alike over every slope and every layer of the picture, and read as
// finely as its span over the ground in drawn pixels lets it; the near one, a meshNear of the
// far one's side, laid over the far one round its half, so the far one keeps the near one's
// tile from repeating; where what stands sways, the grain leans with the wind and lightens under
// its gusts, in bands as the light is. A side told below zero is of a tile laid wider than its
// own, where its own is too small to see whole through an eye (vs_main): the pair is then the
// wider and the one before it, the wider giving way as the finer comes whole, so a mountainside
// far off before a walker is no flat colour. 1 where neither octave is seen.
fn meshGrain(p: vec2<f32>, look: vec3<f32>, seen: f32, pixel: f32) -> vec3<f32> {
    let side = abs(look.y);
    let spans = side / max(seen, 1e-6);
    let near = smoothstep(detailFar * detailWhole, detailNear * detailWhole, spans / meshNear);
    // an octave wider than the tile's own gives way as the finer one comes whole
    let far = smoothstep(detailFar * detailWhole, detailNear * detailWhole, spans)
        * (1.0 - near * step(look.y, -1e-6));
    if far + near <= 0.0 {
        return vec3<f32>(1.0);
    }
    let over = side / max(pixel, 1e-6);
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
    var tone = mix(vec3<f32>(1.0),
        meshOctave(look.x - 1.0, (p + lean * side) / side, over) * 2.0 * (1.0 + sheen), far);
    if near > 0.0 {
        let small = side / meshNear;
        let fine = meshOctave(look.x - 1.0, (p + lean * small) / small, over / meshNear) * 2.0;
        tone *= mix(vec3<f32>(1.0), fine, near);
    }
    return tone;
}

// the cell of a tile's copies in image2 and the levels it holds (painter.CopiesWidth,
// CopiesHeight, CopiesLevels)
const meshCopiesWidth: f32 = 968.0;
const meshCopiesHeight: f32 = 514.0;
const meshCopiesTop: f32 = 3.0;

// whether two copies a read are blended, the one under the pixel's span and the next
const meshCopiesBlend: bool = false;

// meshOctave is the tone at q, in tiles, of tile k (from 0) laid spans pixels a side, read
// from image2's copy of it whose texels span a pixel to two (painter.DetailCopies), blended by
// the sampler, the copy's border carrying it across the seam.
fn meshOctave(k: f32, q: vec2<f32>, spans: f32) -> vec3<f32> {
    // the image's width comes a hair under its pixels: by itself the last cell went uncounted
    let cols = max(floor((D.rect2.z + 0.5) / meshCopiesWidth), 1.0);
    let cell = vec2<f32>(k - floor(k / cols) * cols, floor(k / cols))
        * vec2<f32>(meshCopiesWidth, meshCopiesHeight);
    let level = log2(max(U.DetailPx / max(spans, 1e-3), 1.0));
    let first = min(floor(level), meshCopiesTop);
    var tone = meshCopy(cell, first, fract(q));
    if meshCopiesBlend && first < meshCopiesTop {
        tone = mix(tone, meshCopy(cell, first + 1.0, fract(q)), level - first);
    }
    return tone;
}

// meshCopy is the tone at uv of the copy at level of the tile whose cell begins at cell
fn meshCopy(cell: vec2<f32>, level: f32, uv: vec2<f32>) -> vec3<f32> {
    let side = U.DetailPx / exp2(level);
    // painter.CopyX: each copy before it its side and two of border on
    let x = 1.0 + (2.0 * U.DetailPx - 2.0 * side) + 2.0 * level;
    let at = cell + vec2<f32>(x, 1.0) + 0.5 + uv * side;
    return imageSrc2Linear(imageSrc2Origin() + at).rgb;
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
