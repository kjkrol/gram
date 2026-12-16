// A building standing as a model (model.Mesh, its vertices model's model.wgsl takes apart), an
// instance a building: its middle, its foot and how tall it is; the way its front looks; the
// wash its marked materials take (modelMark). Posed
// in the row U.SolidPose of its poses (image1), painted from its image (image0), lit as the
// solids are, a vertex's share of the sun and the lamps serving its face, and hazed as they
// are; near, what lies over something uncovered gives way.

struct Stood {
    @builtin(position) clip: vec4<f32>,
    @location(0) world: vec3<f32>,
    @location(1) out: vec3<f32>,
    @location(2) uv: vec2<f32>,
    @location(3) colour: vec3<f32>,
    @location(4) @interpolate(flat) word: u32,
    // the lamps' light, and how much of the sun the relief and the clouds let through
    @location(5) lit: vec4<f32>,
    @location(6) @interpolate(flat) last: u32,
    @location(7) @interpolate(flat) wash: vec3<f32>,
}

@vertex
fn vs_main(
    @location(0) a: vec4<u32>,
    @location(1) b: vec4<u32>,
    @location(2) c: vec2<u32>,
    @location(3) at: vec4<f32>,
    @location(4) way: vec4<f32>,
    @location(5) wash: vec4<f32>,
) -> Stood {
    let posed = modelPosed(modelAt(a), modelOut(a.w), b.w, c.x, U.SolidPose);
    let along = way.xy;
    let side = vec2<f32>(-along.y, along.x);
    var s: Stood;
    s.world = vec3<f32>(at.xy + along * posed.at.x + side * posed.at.y, at.z + posed.at.z);
    s.clip = clipOf(s.world);
    s.out = vec3<f32>(along * posed.out.x + side * posed.out.y, posed.out.z);
    s.uv = modelUV(b.xyz);
    s.colour = modelColour(b.z);
    s.word = b.z;
    s.last = c.y;
    s.wash = wash.rgb;
    var reached = groundShadeAt(s.world.xy, max(posed.at.z, 0.0), 0.25 * at.w);
    if U.Cover > 0.0 && U.CloudsShadeFigures > 0.5 {
        reached *= 1.0 - cloudShade(cloudsShadeAt(s.world, at.w));
    }
    s.lit = vec4<f32>(lampLightAt(s.world), reached);
    return s;
}

@fragment
fn fs_main(s: Stood) -> @location(0) vec4<f32> {
    let surface = modelSurface(s.last, s.word, s.uv, s.world, normalize(s.out));
    let drawn = modelPaint(s.colour, s.word, s.uv);
    if drawn.a < 0.5 {
        discard;
    }
    let paint = mix(drawn.rgb, drawn.rgb * s.wash, modelMark(s.last, s.word, s.uv));
    if givenWay(s.clip.xy, s.clip.z) {
        discard;
    }
    let sun = lightWay();
    var day = 0.0;
    if sun.z > 0.0 {
        day = 1.0;
    }
    let out = surface.out;
    let diffuse = max(dot(out, sun), 0.0) * day;
    // what the lit ground throws back up a wall
    let bounce = 0.45 * (1.0 - abs(out.z)) * max(sun.z, 0.0);
    let light = U.Ambience + U.LightColor * (diffuse + bounce) * U.LightStrength * s.lit.w
        + s.lit.rgb;
    let toward = normalize(U.SolidEye - s.world);
    let gleam = modelGleam(surface, paint, toward, sun);
    var rgb = paint * light * (1.0 - modelMirror(surface))
        + gleam * U.LightColor * U.LightStrength * s.lit.w * day
        + modelMirrored(surface, paint, toward, vec3<f32>(0.0, 0.0, 1.0), modelSky(),
            modelGround());
    if modelShines(s.word) {
        rgb = max(rgb, paint);
    }
    // its glow its windows': lit as the sky's light goes, as a solid's are
    let dusk = 1.0 - smoothstep(0.08, 0.2, dot(U.Ambience, vec3<f32>(0.3, 0.59, 0.11)));
    rgb = max(rgb, surface.glow * dusk);
    if U.SolidHaze.x > 0.0 {
        rgb = mix(rgb, U.Fog, 1.0 - exp(-hazeDepth(s.world) / U.SolidHaze.x));
    }
    if U.SolidSight.w > 0.0 {
        let far = distance(s.world.xy, U.SolidSight.xy);
        rgb = mix(rgb, U.Fog, smoothstep(U.SolidSight.z, U.SolidSight.w, far));
    }
    return vec4<f32>(rgb, 1.0);
}
