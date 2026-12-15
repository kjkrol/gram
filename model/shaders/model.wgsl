// A Mesh's vertices (model.Mesh), for whatever draws meshes to register with its shaders. A
// vertex is nine words (Mesh.Buffers): where it lies in the model's own frame, x ahead, y deep
// and z up off the middle of its foot, in world units; the way out of the surface there; where
// its paint is read on the model's image (image0); its colour with, in the byte over it,
// whether it shines, whether it is painted from the image at all, from its nearest pixel or
// blended between its pixels, and the alpha under which it is cut out; the joints it hangs on,
// a byte each, and their weights in 255ths, none for a vertex nothing moves. The poses of a
// mesh that moves are its table (image1, Buffers.Poses): a row a pose, twelve texels a joint,
// each a float32 in its four bytes, three rows of what puts a vertex hanging on the joint.

const modelEmits: u32 = 1u;
const modelTextured: u32 = 2u;
const modelNearest: u32 = 4u;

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
