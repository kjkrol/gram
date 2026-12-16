// The world's models whole in relief (topography's sprites, world.BodyLook): a draw a model,
// its vertices its own (model's model.wgsl) and an instance an entity, as a body whole has
// (body.wgsl) — where its foot stands and how tall it is; how wide, the row of its poses it
// is in (image1) and how it is turned about its foot, radians; the light it is drawn in and
// how hazed it is; how much of the light is the sun's, the ground under its foot, the shade it
// takes (render.Taking) and how much it sways in the wind; how the ground it rests on rises a
// unit along x and y, which it leans with, and the row its hung part is posed by. A triangle
// is seen from either side, lit in the bodies' tones by the way out of it toward the eye, leant
// with the wind's gusts as high as it stands; one giving way is left out where it lies nearer
// than something uncovered.

struct ModelWhole {
    @builtin(position) clip: vec4<f32>,
    @location(0) out: vec3<f32>,
    @location(1) uv: vec2<f32>,
    @location(2) colour: vec3<f32>,
    // where it lies in the world, unbent
    @location(3) at: vec3<f32>,
    // the light on it in the shade it stands in, and how far it is turned to the Fog
    @location(4) light: vec4<f32>,
    @location(5) @interpolate(flat) word: u32,
    // the light of the open air on it unshaded, and what it takes
    @location(6) @interpolate(flat) open: vec4<f32>,
    @location(7) @interpolate(flat) last: u32,
}

@vertex
fn vs_main(
    @location(0) a: vec4<u32>,
    @location(1) b: vec4<u32>,
    @location(2) c: vec2<u32>,
    @location(3) foot: vec4<f32>,
    @location(4) kind: vec4<f32>,
    @location(5) light: vec4<f32>,
    @location(6) ground: vec4<f32>,
    @location(7) rest: vec4<f32>,
) -> ModelWhole {
    var m: ModelWhole;
    let turn = vec2<f32>(cos(kind.z), sin(kind.z));
    let back = vec2<f32>(turn.x, -turn.y);
    let posed = modelPosed(modelAt(a), modelOut(a.w), b.w, c.x,
        modelRow(c.y, kind.y, rest.z));
    var p = posed.at;
    var out = posed.out;
    // as tall as its instance says: its own height, or its entity's where it is stretched
    if U.ModelTall > 0.0 {
        p.z *= foot.w / U.ModelTall;
    }
    // what lies is drawn out over its rectangle: so many times as long and as broad as made
    if kind.w > 0.0 && rest.w > 0.0 {
        p = vec3<f32>(p.x * kind.w, p.y * rest.w, p.z);
        out = normalize(vec3<f32>(out.x / kind.w, out.y / rest.w, out.z));
    }
    p += shapeTurned(vec3<f32>(windLean(ground.w, foot.xy), 0.0), back) * p.z;
    m.at = foot.xyz + modelLeant(shapeTurned(p, turn), rest.xy);
    m.clip = project(m.at);
    m.out = modelLeant(shapeTurned(out, turn), rest.xy);
    m.uv = modelUV(b.xyz);
    m.colour = modelColour(b.z);
    m.word = b.z;
    m.last = c.y;
    // the shade it stands in, between its foot's and its top's as a body's is
    let up = clamp(p.z / max(foot.w, 1e-3), 0.0, 1.0);
    let shade = mix(shaded(foot, ground.y, 0.1, ground.x, kind.x, ground.z),
        shaded(foot, ground.y, 1.0, ground.x, kind.x, ground.z), up);
    m.light = vec4<f32>(light.rgb * shade, light.w);
    m.open = vec4<f32>(light.rgb, ground.z);
    return m;
}

@fragment
fn fs_main(m: ModelWhole) -> @location(0) vec4<f32> {
    var toward = -U.Look;
    if U.Perspective > 0.5 {
        toward = U.Eye - m.at;
    }
    toward = normalize(toward);
    var out = normalize(m.out);
    if dot(out, toward) < 0.0 {
        out = -out;
    }
    let surface = modelSurface(m.last, m.word, m.uv, m.at, out);
    let paint = modelPaint(m.colour, m.word, m.uv);
    if paint.a < 0.5 {
        discard;
    }
    if givenWay(m.open.w, m.clip.xy, m.clip.z) {
        discard;
    }
    var lit = m.light.rgb;
    var sky = modelSky();
    var ground = modelGround();
    let shelter = shelterOf(m.open.w);
    if shelter > 0u {
        lit = shelteredLight(m.at, shelter - 1u, m.open.rgb);
        // under a roof a mirror shows what the light that gets in lights
        sky = lit * modelGroundPaint;
        ground = sky;
    }
    var rgb = (paint.rgb * shapeTone(dot(surface.out, lightWay())) * (1.0 - modelMirror(surface))
        + modelGleam(surface, paint.rgb, toward, lightWay())) * lit
        + modelMirrored(surface, paint.rgb, toward, vec3<f32>(0.0, 0.0, 1.0), sky, ground);
    if modelShines(m.word) {
        rgb = max(rgb, paint.rgb);
    }
    rgb = max(rgb, surface.glow);
    return vec4<f32>(mix(rgb, U.Fog, m.light.a), 1.0);
}
