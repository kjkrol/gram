// The cells' lines over a level's meshes: an instance a piece of a cell's edge, from (x, y) to
// (z, w), world units, the ground's heights at its ends the second vec4's x and y. Its quad
// lies along it on the screen, through U.MeshViewProj as the meshes are drawn, wide enough to
// hold the line however the ground runs between its ends; every pixel of it finds the ground
// point drawn there from the depth the ground left (depthAt, through U.Unproject, the viewport
// U.ViewSize pixels from U.ViewAt on the target) and, as near the piece as half of
// U.MeshLineWidth pixels, draws the line U.MeshLine, premultiplied, lying at the ground's depth.

struct Lined {
    @builtin(position) clip: vec4<f32>,
    @location(0) @interpolate(flat) ends: vec4<f32>,
}

// how much higher or lower than its ends the ground may lie along a piece, metres: a kerb's
// step and the bend of a slope over pieceLength
const lineRise = 0.3;

// the most pixels that rise widens a piece's quad by: a piece beside the picture near the
// eye's plane, in the perspective, would be told a rise as wide as the screen
const lineRiseMost = 16.0;

// lineClip is where p is drawn, as the meshes draw the ground there
fn lineClip(p: vec3<f32>) -> vec4<f32> {
    let from = p.xy - U.MeshEye.xy;
    return U.MeshViewProj * vec4<f32>(p.xy, p.z - U.MeshBend * dot(from, from), 1.0);
}

// linePixel is the pixel of the viewport a clip position falls on
fn linePixel(c: vec4<f32>) -> vec2<f32> {
    let n = c.xy / c.w;
    return vec2<f32>((n.x + 1.0) * 0.5 * U.ViewSize.x, (1.0 - n.y) * 0.5 * U.ViewSize.y);
}

@vertex
fn vs_main(@builtin(vertex_index) vid: u32, @location(0) ends: vec4<f32>,
    @location(1) heights: vec4<f32>) -> Lined {
    var s: Lined;
    s.ends = ends;
    let c0 = lineClip(vec3<f32>(ends.xy, heights.x));
    let c1 = lineClip(vec3<f32>(ends.zw, heights.y));
    if c0.w <= 0.0 || c1.w <= 0.0 {
        s.clip = vec4<f32>(2.0, 2.0, 0.0, 1.0); // behind the eye: nothing
        return s;
    }
    let a = linePixel(c0);
    let b = linePixel(c1);
    let up = linePixel(lineClip(vec3<f32>(ends.xy, heights.x + lineRise)));
    let pad = U.MeshLineWidth * 0.5 + 1.5 + min(distance(up, a), lineRiseMost);
    var way = vec2<f32>(1.0, 0.0);
    let long = distance(a, b);
    if long > 1e-3 {
        way = (b - a) / long;
    }
    let across = vec2<f32>(-way.y, way.x);
    var along = array<f32, 6>(0.0, 1.0, 0.0, 1.0, 1.0, 0.0);
    var side = array<f32, 6>(-1.0, -1.0, 1.0, -1.0, 1.0, 1.0);
    let px = a + way * (along[vid] * (long + 2.0 * pad) - pad) + across * (side[vid] * pad);
    s.clip = vec4<f32>(px.x / U.ViewSize.x * 2.0 - 1.0, 1.0 - px.y / U.ViewSize.y * 2.0, 0.0,
        1.0);
    return s;
}

struct Laid {
    @location(0) color: vec4<f32>,
    @builtin(frag_depth) depth: f32,
}

// fs_main draws a pixel whose ground point lies along the piece, from its start up to its end
// but not at it, so the pieces of an edge meet without drawing a pixel twice
@fragment
fn fs_main(s: Lined) -> Laid {
    let depth = depthAt(s.clip.xy);
    let px = s.clip.xy - U.ViewAt;
    let w = U.Unproject * vec4<f32>(px.x / U.ViewSize.x * 2.0 - 1.0,
        1.0 - px.y / U.ViewSize.y * 2.0, depth, 1.0);
    let p = w.xy / w.w;
    let ab = s.ends.zw - s.ends.xy;
    let t = dot(p - s.ends.xy, ab) / max(dot(ab, ab), 1e-12);
    let d = distance(p, s.ends.xy + ab * clamp(t, 0.0, 1.0));
    // how far that is in pixels, as the ground runs under the screen there across the piece:
    // the distance's own derivative is none on a pixel's edge the line runs along
    let n = normalize(vec2<f32>(-ab.y, ab.x) + vec2<f32>(1e-9, 0.0));
    let rate = length(vec2<f32>(dot(dpdx(p), n), dot(dpdy(p), n)));
    let pixels = d / max(rate, 1e-6);
    let cover = 1.0 - smoothstep(U.MeshLineWidth * 0.5 - 0.5, U.MeshLineWidth * 0.5 + 0.5,
        pixels);
    if depth <= 0.0 || t < 0.0 || t >= 1.0 || cover < 0.002 {
        discard; // nothing drawn there, the sky; past the piece; or off the line
    }
    return Laid(U.MeshLine * cover, depth);
}
