// The models of kinds (world.Model), registered for every shader: for what photographs them
// (model_shot.wgsl) and for a Look standing them in relief. A vertex is seven words (world's
// Model.words): where it lies in the model's own frame, x ahead, y deep and z up off the middle
// of its foot, in world units; the way out of the surface there; where its paint is read on
// the model's image (image0); and its colour with, in the byte over it, whether it shines,
// whether it is painted from the image at all, from its nearest pixel or blended between its
// pixels, and the alpha under which it is cut out.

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
