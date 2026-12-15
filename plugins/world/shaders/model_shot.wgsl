// A model photographed into a sprite, a draw a photograph (world's shots), as a body is
// (body_shot.wgsl): its triangles thrown on the same picture, in its paint, lit in the bodies'
// tones under the photograph's own light, or the ways out of it, its depth alone, or its
// shining paints alone. A surface is seen from either side, the way out of it the one toward
// the eye. U.ShotPose holds in its x the row of the model's poses it is photographed in
// (image1).

struct ModelShot {
    @builtin(position) clip: vec4<f32>,
    @location(0) out: vec3<f32>,
    @location(1) uv: vec2<f32>,
    @location(2) colour: vec3<f32>,
    @location(3) @interpolate(flat) word: u32,
}

@vertex
fn vs_main(@location(0) a: vec4<u32>, @location(1) b: vec4<u32>, @location(2) c: u32)
    -> ModelShot {
    var m: ModelShot;
    let posed = modelPosed(modelAt(a), modelOut(a.w), b.w, c, U.ShotPose.x);
    m.clip = shotClip(posed.at, shotView(), U.ShotBody.y, U.ShotBody.z);
    m.out = posed.out;
    m.uv = modelUV(b.xyz);
    m.colour = modelColour(b.z);
    m.word = b.z;
    return m;
}

@fragment
fn fs_main(m: ModelShot) -> @location(0) vec4<f32> {
    let paint = modelPaint(m.colour, m.word, m.uv);
    if paint.a < 0.5 {
        discard;
    }
    let v = shotView();
    let takes = round(U.ShotFrom.z);
    let shines = modelShines(m.word);
    var out = normalize(m.out);
    if dot(out, v.way) > 0.0 {
        out = -out;
    }
    var rgb = paint.rgb;
    if takes == shotLit {
        let sun = normalize(v.right * shotLight.x + v.up * shotLight.y - v.way * shotLight.z);
        rgb *= shapeTone(dot(out, sun));
        if shines {
            rgb = max(rgb, paint.rgb);
        }
    } else if takes == shotWays {
        rgb = vec3<f32>(dot(out, v.right) * 0.5 + 0.5, dot(out, v.up) * 0.5 + 0.5,
            shapeWaysBlue(0.0, shines));
    } else if takes == shotDepth {
        return vec4<f32>(0.0);
    } else if takes == shotGlow && !shines {
        discard;
    }
    return vec4<f32>(min(rgb, vec3<f32>(1.0)), 1.0);
}
