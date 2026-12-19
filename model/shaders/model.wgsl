// A Mesh's vertices (model.Mesh), for whatever draws meshes to register with its shaders. A
// vertex is ten words (Mesh.Buffers): where it lies in the model's own frame, x ahead, y deep
// and z up off the middle of its foot, in world units; the way out of the surface there; where
// its paint is read on the model's image (image0); its colour with, in the byte over it,
// whether it shines, whether it is painted from the image at all, from its nearest pixel or
// blended between its pixels, and the alpha under which it is cut out; the joints it hangs on,
// a byte each, and their weights in 255ths, none for a vertex nothing moves; its gloss and its
// metal, a byte each, with, in the byte over them, whether its image has a surface of its own
// and a glow, and whether its material is marked (modelMark). The poses of a mesh that moves
// are its table (image1, Buffers.Poses): a row a
// pose, twelve texels a joint, each a float32 in its four bytes, three rows of what puts a
// vertex hanging on the joint. Its surface (image2, Buffers.Surface) lies as its image does:
// the way out bent across and down the image in the red and the green, how rough it is in the
// blue and of what metal in the alpha, shares of its vertices' own; so does its glow (image3,
// Buffers.Glow).

const modelEmits: u32 = 1u;
const modelTextured: u32 = 2u;
const modelNearest: u32 = 4u;

const modelSurfaced: u32 = 1u;
const modelGlows: u32 = 2u;
const modelMarked: u32 = 4u;
const modelHung: u32 = 8u;
const modelGlazed: u32 = 16u;

// modelAt is where the vertex whose first words are a lies.
fn modelAt(a: vec4<u32>) -> vec3<f32> {
    return vec3<f32>(bitcast<f32>(a.x), bitcast<f32>(a.y), bitcast<f32>(a.z));
}

// modelOut is the way out of the surface the word holds: a point of an octahedron folded flat,
// sixteen bits each way.
fn modelOut(word: u32) -> vec3<f32> {
    let e = vec2<f32>(f32(word & 0xffffu), f32(word >> 16u)) / 65535.0 * 2.0 - 1.0;
    var n = vec3<f32>(e, 1.0 - abs(e.x) - abs(e.y));
    let t = max(-n.z, 0.0);
    n.x += select(t, -t, n.x >= 0.0);
    n.y += select(t, -t, n.y >= 0.0);
    return normalize(n);
}

// modelUV is where on the model's image the vertex whose last words are b is painted from.
fn modelUV(b: vec3<u32>) -> vec2<f32> {
    return vec2<f32>(bitcast<f32>(b.x), bitcast<f32>(b.y));
}

// modelColour is the colour the word holds.
fn modelColour(word: u32) -> vec3<f32> {
    return vec3<f32>(f32(word & 0xffu), f32((word >> 8u) & 0xffu), f32((word >> 16u) & 0xffu))
        / 255.0;
}

// modelShines is whether the paint of the vertex of that word shines.
fn modelShines(word: u32) -> bool {
    return ((word >> 24u) & modelEmits) != 0u;
}

// modelPaint is the paint of a surface of colour at uv, by its vertices' word: the colour, by
// the model's image where it is painted from one, and 0 in the alpha where it is cut out.
fn modelPaint(colour: vec3<f32>, word: u32, uv: vec2<f32>) -> vec4<f32> {
    if ((word >> 24u) & modelTextured) == 0u {
        return vec4<f32>(colour, 1.0);
    }
    var t = textureSampleLevel(image0, linear, fract(uv), 0.0);
    if ((word >> 24u) & modelNearest) != 0u {
        t = textureSampleLevel(image0, nearest, fract(uv), 0.0);
    }
    let cut = f32(word >> 27u) / 31.0;
    return vec4<f32>(colour * t.rgb, select(0.0, 1.0, t.a >= cut));
}

// modelMark is how much of a colour of the drawer's own the surface at uv takes, by its
// vertices' paint word and their last: none of one unmarked; of one marked, what its image's
// alpha leaves clear, and all of one painted from no image.
fn modelMark(last: u32, word: u32, uv: vec2<f32>) -> f32 {
    if ((last >> 24u) & modelMarked) == 0u {
        return 0.0;
    }
    if ((word >> 24u) & modelTextured) == 0u {
        return 1.0;
    }
    if ((word >> 24u) & modelNearest) != 0u {
        return 1.0 - textureSampleLevel(image0, nearest, fract(uv), 0.0).a;
    }
    return 1.0 - textureSampleLevel(image0, linear, fract(uv), 0.0).a;
}

// ModelSurface is a surface at a pixel beside its paint: the way out of it, how rough it is, 0
// a mirror, of what metal by a share, and what it glows with of itself.
struct ModelSurface {
    out: vec3<f32>,
    rough: f32,
    metal: f32,
    glow: vec3<f32>,
}

// modelSurface is the surface at uv of the vertices whose paint's word is word and whose last
// word is last: it lies at at, a place in whatever frame out, the unit way out of it there, is
// told in. Asked before anything of the pixel is discarded: it reads how at and uv go across
// the screen.
fn modelSurface(last: u32, word: u32, uv: vec2<f32>, at: vec3<f32>, out: vec3<f32>)
    -> ModelSurface {
    let ax = dpdx(at);
    let ay = dpdy(at);
    let ux = dpdx(uv);
    let uy = dpdy(uv);
    var s: ModelSurface;
    s.out = out;
    s.rough = 1.0 - f32(last & 0xffu) / 255.0;
    s.metal = f32((last >> 8u) & 0xffu) / 255.0;
    s.glow = vec3<f32>(0.0);
    let near = ((word >> 24u) & modelNearest) != 0u;
    if ((last >> 24u) & modelSurfaced) != 0u {
        var t = textureSampleLevel(image2, linear, fract(uv), 0.0);
        if near {
            t = textureSampleLevel(image2, nearest, fract(uv), 0.0);
        }
        s.rough *= t.b;
        s.metal *= t.a;
        let bend = (t.rg * 255.0 - 128.0) / 127.0;
        // the ways the image runs across and down over the surface
        let px = cross(ay, out);
        let py = cross(out, ax);
        let hand = sign(dot(out, cross(ax, ay)));
        let across = (px * ux.x + py * uy.x) * hand;
        let down = (px * ux.y + py * uy.y) * hand;
        if dot(bend, bend) > 1e-5 && dot(across, across) > 0.0 && dot(down, down) > 0.0 {
            // a normal map's green is up its image
            s.out = normalize(normalize(across) * bend.x - normalize(down) * bend.y
                + out * sqrt(max(1.0 - dot(bend, bend), 0.0)));
        }
    }
    if ((last >> 24u) & modelGlows) != 0u {
        s.glow = textureSampleLevel(image3, linear, fract(uv), 0.0).rgb;
        if near {
            s.glow = textureSampleLevel(image3, nearest, fract(uv), 0.0).rgb;
        }
    }
    return s;
}

// how bright the gleam of a mirror of no metal is, and how many times its paint a metal's
const modelGleamPlain: f32 = 0.35;
const modelGleamMetal: f32 = 4.0;

// modelGleam is the light the surface s of that paint throws back at the eye, of the light
// coming from sun: toward is the unit way to the eye. The rougher the surface the broader and
// the fainter, none of a matt one; a metal's is of its paint's colour.
fn modelGleam(s: ModelSurface, paint: vec3<f32>, toward: vec3<f32>, sun: vec3<f32>)
    -> vec3<f32> {
    let gloss = 1.0 - s.rough;
    let facing = dot(s.out, sun);
    if gloss <= 0.0 || facing <= 0.0 {
        return vec3<f32>(0.0);
    }
    let half = normalize(toward + sun);
    let spread = max(s.rough * s.rough, 0.03);
    let gleam = pow(max(dot(s.out, half), 0.0), 2.0 / (spread * spread) - 2.0);
    return mix(vec3<f32>(modelGleamPlain * gloss * gloss), paint * (modelGleamMetal * gloss),
        s.metal) * gleam * smoothstep(0.0, 0.1, facing);
}

// how bright the sky a mirror shows is against the light it gives a matt surface, how much of
// the distant light's it is brighter by day, and how much of the light falling on it the ground
// a mirror shows throws back
const modelSkyBright: f32 = 1.2;
const modelSkyDay: f32 = 0.5;
const modelGroundPaint: f32 = 0.3;

// modelMirror is how much of the surface s is a mirror, showing what lies round it in place
// of its paint's own tone: a metal's, the less the rougher.
fn modelMirror(s: ModelSurface) -> f32 {
    return s.metal * (1.0 - s.rough);
}

// modelMirrored is what the surface s of that paint, as much a mirror as modelMirror says,
// throws back at the eye of what lies round it: the colour sky where the unit way toward the
// eye leaves it upward, up the unit way up, the colour ground where downward, in its paint's
// colour, the rougher the more of both at once.
fn modelMirrored(s: ModelSurface, paint: vec3<f32>, toward: vec3<f32>, up: vec3<f32>,
    sky: vec3<f32>, ground: vec3<f32>) -> vec3<f32> {
    let mirror = modelMirror(s);
    if mirror <= 0.0 {
        return vec3<f32>(0.0);
    }
    let back = reflect(-toward, s.out);
    let blur = mix(0.08, 0.7, s.rough);
    return paint * mix(ground, sky, smoothstep(-blur, blur, dot(back, up))) * mirror;
}

// modelSky is the sky as a mirror shows it under the frame's light, and modelGround the ground
// lit by it.
fn modelSky() -> vec3<f32> {
    let day = U.LightColor * U.LightStrength * max(lightWay().z, 0.0);
    return (U.Ambience + day * modelSkyDay) * modelSkyBright;
}

fn modelGround() -> vec3<f32> {
    let day = U.LightColor * U.LightStrength * max(lightWay().z, 0.0);
    return (U.Ambience + day) * modelGroundPaint;
}

// ModelPosed is a vertex as a pose puts it: where it lies and the way out of the surface there.
struct ModelPosed {
    at: vec3<f32>,
    out: vec3<f32>,
}

fn modelNumber(x: i32, row: i32) -> f32 {
    let texel = textureLoad(image1, vec2<i32>(x, row), 0);
    let word = pack4x8unorm(texel);
    return bitcast<f32>(word);
}

// modelPut is the vertex at p, the way out of it out, as the joint of that number puts it in
// the pose of that row.
fn modelPut(joint: u32, row: i32, p: vec3<f32>, out: vec3<f32>) -> ModelPosed {
    let x = i32(joint) * 12;
    var m: ModelPosed;
    for (var r = 0; r < 3; r++) {
        let line = vec4<f32>(modelNumber(x + 4 * r, row), modelNumber(x + 4 * r + 1, row),
            modelNumber(x + 4 * r + 2, row), modelNumber(x + 4 * r + 3, row));
        m.at[r] = dot(line, vec4<f32>(p, 1.0));
        m.out[r] = dot(line.xyz, out);
    }
    return m;
}

// modelGlass reports whether the vertex of the last word last is of a pane (Mesh.Glazed).
fn modelGlass(last: u32) -> bool {
    return ((last >> 24u) & modelGlazed) != 0u;
}

// modelRoom is the number of the room of the mesh's plan the vertex of the last word last lies
// in, from 1; 0 where it lies in none.
fn modelRoom(last: u32) -> u32 {
    return (last >> 16u) & 0xffu;
}

// modelLamp is where the lamp of the room of that number hangs, off the middle of the mesh's
// foot, its w how high over the room's floor; zeros of a room with none. The rooms' lamps
// begin at the row first.
fn modelLamp(room: u32, first: f32) -> vec4<f32> {
    let row = i32(first) + i32(room) - 1;
    return vec4<f32>(modelNumber(0, row), modelNumber(1, row), modelNumber(2, row),
        modelNumber(3, row));
}

// modelRow is the row of the table a vertex of the last word last is posed by: pose, or bent
// where it is of the mesh's part hung on a hinge.
fn modelRow(last: u32, pose: f32, bent: f32) -> f32 {
    if ((last >> 24u) & modelHung) != 0u {
        return bent;
    }
    return pose;
}

// modelLeant is v, of a model standing level, as the model stands on ground that rises lean
// a unit along x and y: turned the shortest way that takes up to the way out of that ground.
fn modelLeant(v: vec3<f32>, lean: vec2<f32>) -> vec3<f32> {
    let up = normalize(vec3<f32>(-lean, 1.0));
    let k = 1.0 / (1.0 + up.z);
    return vec3<f32>(
        v.x * (1.0 - up.x * up.x * k) - v.y * up.x * up.y * k + v.z * up.x,
        -v.x * up.x * up.y * k + v.y * (1.0 - up.y * up.y * k) + v.z * up.y,
        -v.x * up.x - v.y * up.y + v.z * up.z);
}

// modelPosed is the vertex at p, the way out of it out, hanging on the joints of the word
// joints by the word weights, in the pose of the table: its row pose, or between that row and
// the next by the part of pose past a whole number. A vertex of no weight stays where it is.
fn modelPosed(p: vec3<f32>, out: vec3<f32>, joints: u32, weights: u32, pose: f32)
    -> ModelPosed {
    var m: ModelPosed;
    m.at = p;
    m.out = out;
    if weights == 0u {
        return m;
    }
    let row = i32(floor(pose));
    let on = pose - floor(pose);
    m.at = vec3<f32>(0.0);
    m.out = vec3<f32>(0.0);
    for (var k = 0u; k < 4u; k++) {
        let w = f32((weights >> (8u * k)) & 0xffu) / 255.0;
        if w == 0.0 {
            continue;
        }
        let joint = (joints >> (8u * k)) & 0xffu;
        var put = modelPut(joint, row, p, out);
        if on > 0.0 {
            let next = modelPut(joint, row + 1, p, out);
            put.at = mix(put.at, next.at, on);
            put.out = mix(put.out, next.out, on);
        }
        m.at += w * put.at;
        m.out += w * put.out;
    }
    if dot(m.out, m.out) < 1e-12 {
        m.out = out;
    }
    m.out = normalize(m.out);
    return m;
}
