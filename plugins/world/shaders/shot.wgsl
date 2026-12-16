// What the photographs of a body share, whatever it is made of (body_shot.wgsl,
// model_shot.wgsl): what a photograph takes, the light it is lit by, its eye and where a point
// of the body lies in it. U.ShotBody holds how wide and how tall the body is in its y and z,
// U.ShotFrom the way the eye looks, radians against the clock off the body's x, how high over
// the level it looks down from, what the photograph takes, and whether it is taken from
// straight above.

const shotLit: f32 = 0.0;
const shotPaint: f32 = 1.0;
const shotWays: f32 = 2.0;
const shotDepth: f32 = 3.0;
const shotGlow: f32 = 4.0;

// the light a body is photographed in for a picture lit once: from the left, over and before
// the picture
const shotLight: vec3<f32> = vec3<f32>(-0.5, 0.62, 0.6);

// ShotView is the eye of a photograph, in the body's frame, whose y runs south as the world's
// does: the way it looks, the picture's way across and the way up it.
struct ShotView {
    way: vec3<f32>,
    right: vec3<f32>,
    up: vec3<f32>,
}

fn shotView() -> ShotView {
    var v: ShotView;
    if U.ShotFrom.w > 0.5 {
        v.way = vec3<f32>(0.0, 0.0, -1.0);
        v.right = vec3<f32>(1.0, 0.0, 0.0);
        v.up = vec3<f32>(0.0, -1.0, 0.0);
        return v;
    }
    let ahead = vec2<f32>(cos(U.ShotFrom.x), sin(U.ShotFrom.x));
    let e = U.ShotFrom.y;
    v.way = vec3<f32>(ahead * cos(e), -sin(e));
    v.right = vec3<f32>(-ahead.y, ahead.x, 0.0);
    v.up = vec3<f32>(ahead * sin(e), cos(e));
    return v;
}

// shotReach is how far along the eye's way a photograph of a body wide and tall tells depths
// apart.
fn shotReach(wide: f32, tall: f32) -> f32 {
    return 2.0 * (wide + tall);
}

// shotClip is where the point p of a body wide and tall, in the body's frame, lies in the
// photograph v takes, and how deep: nearer the eye the greater, a half at the body's foot.
fn shotClip(p: vec3<f32>, v: ShotView, wide: f32, tall: f32) -> vec4<f32> {
    let reach = shotReach(wide, tall);
    var x = p.x / (0.5 * wide);
    var y = -p.y / (0.5 * wide);
    // from above, what lies fills the picture with its own rectangle
    if U.ShotFrom.w > 0.5 && U.ShotFrom.x > 0.0 {
        x = p.x / (0.5 * U.ShotFrom.x);
        y = -p.y / (0.5 * U.ShotFrom.y);
    }
    var deep = 0.5 + p.z / reach;
    if U.ShotFrom.w < 0.5 {
        let ahead = vec3<f32>(v.way.xy / max(length(v.way.xy), 1e-6), 0.0);
        let far = dot(p, ahead) / max(dot(v.way, ahead), 1e-6);
        let on = p - v.way * far;
        let margin = 0.5 * wide * tan(U.ShotFrom.y);
        x = dot(on, v.right) / (0.5 * wide);
        y = (on.z + margin) / (tall + 2.0 * margin) * 2.0 - 1.0;
        deep = 0.5 - far / reach;
    }
    return vec4<f32>(x, y, deep, 1.0);
}

