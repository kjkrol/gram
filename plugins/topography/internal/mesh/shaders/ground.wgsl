// The ground of a level's meshes (board/mapfile's ground.bin), a vertex three words: its place from
// the tile's corner U.MeshTile.xy in 1/128 m with its surface's kind, whose look is image0's column
// of that kind (its colour, then its detail's tile, the tile's side and how much what stands on it
// sways, then how much its still water shines, how much its running water does and how fast it
// runs and how much of the photograph of the place it takes, image2 over the level, then how wide
// that ripples and how slow it runs at the least, then the colour it takes where steep and from
// how steep: mesh.Config.Kinds), and the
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
    // its detail's tile in GroundDetail from 1 (0 none), the tile's side, how much sways, how
    // much of the photograph it takes
    @location(4) @interpolate(flat) look: vec4<f32>,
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
    // how hard the gust blows over what sways there, at its corners: worked out a pixel at a
    // time, it cost the ground's shader Intel's SIMD16
    @location(10) gust: f32,
    // of the far picture (FAR): its kind, from 0, and whether it takes a steep colour and a
    // mottle, 1 each
    @location(11) @interpolate(flat) far: vec3<f32>,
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

// the degrees past a kind's steepness over which its steep colour comes in, as the lattice's
const meshSteepBlend: f32 = 5.0;

// the shown pixels a photograph's pixel spans where it is laid whole and where it is gone
const meshPhotoSharp: f32 = 3.0;
const meshPhotoBlurred: f32 = 10.0;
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
    var look = round(textureLoad(image0, vec2<i32>(D.rect0.xy + kind + vec2<f32>(0.0, 1.0)), 0)
        * 255.0);
    // the tile's top bit: whether its tier is mottled
    let mottled = look.r >= 128.0;
    look.r = look.r % 128.0;
    s.look = vec4<f32>(look.r, (look.g + 256.0 * look.b) / meshSideStep, look.a / 255.0, 0.0);
    let water = textureLoad(image0, vec2<i32>(D.rect0.xy + kind + vec2<f32>(0.0, 2.0)), 0);
    s.water = vec3<f32>(water.rg, water.b * meshFlowSpan);
    // the share of the photograph in 127ths, its top bit whether the kind takes a steep colour
    let shares = round(water.a * 255.0);
    if FAR {
        s.look.w = (shares % 128.0) / 127.0;
        s.far = vec3<f32>(kind.x, select(0.0, 1.0, shares >= 128.0), select(0.0, 1.0, mottled));
    }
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
    // only where its grain shows: at every corner of the ground far off it cost the frame
    if s.look.z > 0.0 && s.look.y >= grainFar * 0.5 * s.seen {
        s.gust = gustAt(at.xy, s.seen);
    }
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

// fs_main is the ground's colour at its point, its kind's mottled by its middle tier's patches
// (detailPatchOf), turned to its steep colour as steep as it lies and to the photograph's as far
// as it takes it where its pixels span but a few shown pixels, grained by its detail where seen
// (meshGrain), a kind's still water turned to the shallows as the sea there is shallow (water's
// SeaShallows, U.MeshShallows all but 1/e gone U.MeshShoal deep) where the level tells it, in
// the sun's light as the frame's shade lets it reach and the lamps' where it takes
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
    // the grain before the light: so its reads are not held through the lamps', in Intel's SIMD16
    var paint = s.paint;
    if FAR && s.far.z > 0.5 && U.DetailPx > 0.0 {
        // the tier's reads and its noise's, none waiting on another: the tile's side the kind's
        let header = detailHeader(s.look.x);
        let keep = detailMottleOf(s.look.x).a;
        let tiles = max(floor(header.a * 255.0 + 0.5) % 8.0, 1.0);
        paint *= detailPatchFrom(s.look.x, tiles, keep, s.look.y, s.world.xy);
    }
    if FAR && s.far.y > 0.5 {
        // a pixel at a time: the corners far off outnumber the pixels; a step's face, its way up
        // leaned, is steep still
        let steep = textureLoad(image0, vec2<i32>(D.rect0.xy + vec2<f32>(s.far.x, 4.0)), 0);
        let from = (floor(steep.a * 255.0 + 0.5) - 1.0) * 0.5;
        let slope = degrees(acos(clamp(normalize(s.normal).z, -1.0, 1.0)));
        paint = mix(paint, steep.rgb, smoothstep(from, from + meshSteepBlend, slope));
    }
    if FAR && s.look.w > 0.0 && U.MeshPhoto.x > 0.0 {
        // from afar alone, where its pixels span but a few shown pixels: nearer, a blur
        let px = 1.0 / (U.MeshPhoto.x * max(s.seen, 1e-6));
        let afar = 1.0 - smoothstep(meshPhotoSharp, meshPhotoBlurred, px);
        let photo = imageSrc2Linear(D.rect2.xy + s.world.xy * U.MeshPhoto).rgb;
        paint = mix(paint, photo, s.look.w * afar);
    }
    if s.look.x > 0.5 && U.DetailPx > 0.0 {
        var at = s.world.xy;
        if wall {
            // from above a face is a line, and its grain read there one row of the tile drawn
            // out up it
            at = vec2<f32>(dot(s.world.xy, s.ripple), s.world.z);
        }
        // interleaved gradient noise over the screen's pixels (Jimenez 2014)
        let dither = fract(52.9829189 * fract(dot(floor(s.clip.xy),
            vec2<f32>(0.06711056, 0.00583715))));
        paint = meshGrain(at, s.look.xyz, s.seen, pixel, s.gust, dither, paint);
    }
    var up = normalize(s.normal);
    if s.water.y > 0.0 || s.water.z > 0.0 {
        up = vec3<f32>(0.0, 0.0, 1.0);
    }
    var light = lightOn(up, sun, s.world, lit, takes(s.taken, takesLamps));
    if below {
        light += meshUnderLight(-s.water.x);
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

// of a tile, how far its grain shifts at a full lean; how much lighter what sways wholly is
// under a gust's middle in a full wind; the gust a band of the light begins at
const meshSwayShift: f32 = 0.05;
const meshSwaySheen: f32 = 0.3;
const meshSwayBand: f32 = 0.15;

// meshGrain is the colour the detail look tells (its middle tier's first tile, its side, how
// much sways) lays over the ground's colour ground at p, where a shown pixel spans seen world
// units square to the line of sight and a drawn one pixel over the ground at its widest: the
// tier laid as the lattice lays it (painter's detailLaid), its tiles' variants in patches none
// seen repeating, each a tile's own colours over the ground's, read from the copy its texels
// span a drawn pixel in, whole while a tile spans grainNear shown pixels and gone under
// grainFar, so alike over every slope and every layer of the picture; a tile blown up under a
// close tier held as the lattice holds it. Where CLOSE has it, the close tier is laid in the
// middle one's place as often as it shows, a pixel at a time by dither (0 to 1, the pixel's).
// Where what stands sways, the grain leans with the wind and lightens under its gusts (gust,
// how hard it blows there), in bands as the light is.
fn meshGrain(p: vec2<f32>, look: vec3<f32>, seen: f32, pixel: f32, gust: f32, dither: f32,
    ground: vec3<f32>) -> vec3<f32> {
    // the side the kind's column tells, in tenths of a metre, before the sheet is read for it
    if look.y < grainFar * seen {
        return ground;
    }
    var k = look.x;
    var header = detailHeader(k);
    var side = detailSideOf(header);
    let shown = side / max(seen, 1e-6);
    var show = smoothstep(grainFar, grainNear, shown);
    var from = 0.0;
    var held = header.b > 0.0;
    if CLOSE && held {
        let over = floor(header.b * 255.0 + 0.5);
        let close = detailHeader(over);
        let near = detailSideOf(close);
        // one tier a pixel: the close one wholly, as often as the lattice would show it over the
        // middle one, its noise another stretch of the noise tile
        if smoothstep(grainFar, grainNear, near / max(seen, 1e-6)) > dither {
            k = over;
            header = close;
            side = near;
            show = 1.0;
            from = 0.5 * noisePx;
            held = false;
        }
    }
    let tiles = max(floor(header.a * 255.0 + 0.5) % 8.0, 1.0);
    var level = clamp(log2(detailPx * max(pixel, 1e-6) / side), 0.0, detailChainLevels - 1.0);
    if held {
        level = max(level, min(round(detailHoldOf(header)), detailChainLevels - 1.0)
            * smoothstep(holdFrom, holdTo, shown / detailPx));
    }
    var lean = vec2<f32>(0.0);
    var sheen = 0.0;
    if look.z > 0.0 {
        lean = windLeanUnder(look.z, gust) * meshSwayShift;
        sheen = gust * windStrength() * look.z * meshSwaySheen;
        if U.Bands > 0.5 {
            sheen = step(meshSwayBand, gust * windStrength()) * look.z * meshSwaySheen;
        }
    }
    // one copy a read: the next blended in costs the shader Intel's SIMD16
    let laid = detailLaid(k, tiles, side, p + lean * side, from, level, false, ground).rgb;
    return mix(ground, laid * (1.0 + sheen), show);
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
