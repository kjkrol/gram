// The shadows of the blocks standing as shapes, baked over the relief's in a min blend that keeps
// the darkest: an instance a block, as the blocks' shader takes it, a vertex a corner of its
// shape's triangles thrown along the light onto the ground. Red, alpha and blue as the blocks'.

struct Thrown {
    @builtin(position) clip: vec4<f32>,
    @location(0) under: f32,
}

@vertex
fn vs_main(
    @location(0) corner: vec3<u32>,
    @location(1) at: vec4<f32>,
    @location(2) size: vec4<f32>,
) -> Thrown {
    let c = bitcast<vec3<f32>>(corner);
    let sun = lightWay();
    let from = at.xy + at.zw * c.x + vec2<f32>(-at.w, at.z) * c.y;
    let w = from - sun.xy * thrownFar(from, size.z, c.z, sun);
    let s = (w - U.Strip.xy) / U.Strip.zw;
    var t: Thrown;
    t.clip = vec4<f32>(s.x * 2.0 - 1.0, 1.0 - s.y * 2.0, 0.0, 1.0);
    t.under = size.w - size.z - c.z;
    return t;
}

// thrownFar is how far along the light's way, sun, the shadow of a corner rise over its shape's
// foot at from, foot high, falls: where the line from it meets the ground, found in two rounds
// from the foot's level, and never past shadowReach times rise (light.ShadowReach in Go).
fn thrownFar(from: vec2<f32>, foot: f32, rise: f32, sun: vec3<f32>) -> f32 {
    let z = max(sun.z, 1e-3);
    var most = 1e30;
    let across = length(sun.xy);
    if across > 1e-6 {
        most = shadowReach * max(rise, 0.0) / across;
    }
    var far = clamp(rise / z, 0.0, most);
    for (var k = 0; k < 2; k++) {
        far = clamp((foot + rise - bakedHeight(from - sun.xy * far)) / z, 0.0, most);
    }
    return far;
}

// what lies under a corner's shadow stands in it as high as the shape's top is over the corner
@fragment
fn fs_main(t: Thrown) -> @location(0) vec4<f32> {
    return vec4<f32>(0.0, 1.0, 1.0 - sqrt(clamp(t.under / U.ShadeSpan, 0.0, 1.0)), 0.0);
}
