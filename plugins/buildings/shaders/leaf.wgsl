// A door's leaf an instance: a slab hung on its jamb, swung off its wall a quarter turn at the
// most, out before it or into its room. Drawn as the buildings' solids are (solid.wgsl), near
// alone, giving way as they do; cut as low as its wall where its house stands open round its
// room (U.SolidOpen). The face it shows its room is lit as the room's walls are while it hangs
// shut, and by the light outside the further it swings out; one swinging in shows the light
// outside its other face, the less the further it swings.

struct Leaf {
    @builtin(position) clip: vec4<f32>,
    @location(0) world: vec3<f32>,
    @location(1) @interpolate(flat) normal: vec3<f32>,
    // along it off its middle and up over its floor
    @location(2) at: vec2<f32>,
    // half its width and its height whole, how far open it has swung and how strongly its
    // room's lamp burns
    @location(3) @interpolate(flat) size: vec4<f32>,
    // the lamps' light, and how much of the sun the relief and the clouds let through
    @location(4) lit: vec4<f32>,
    // 1 where it swings into its room
    @location(5) @interpolate(flat) inward: f32,
}

@vertex
fn vs_main(
    @builtin(vertex_index) vid: u32,
    @location(0) a: vec4<f32>, // its jamb, its floor and its height
    @location(1) b: vec4<f32>, // the way it runs shut, its width, how far open it has swung
    // a storey of its house, how strongly its room's lamp burns, whether it swings inward
    @location(2) c: vec4<f32>,
) -> Leaf {
    var across = array<f32, 6>(0.0, 1.0, 0.0, 1.0, 1.0, 0.0);
    var up = array<f32, 6>(0.0, 0.0, 1.0, 0.0, 1.0, 1.0);
    let u = across[vid % 6u];
    let v = up[vid % 6u];
    let run = b.xy;
    let out = vec2<f32>(-run.y, run.x);
    let angle = b.w * 1.5707963;
    let swung = run * cos(angle) + out * sin(angle);
    var tall = a.w;
    // swinging inward it runs the other way along its wall
    let side = 1.0 - 2.0 * c.z;
    if U.SolidOpen.x > 0.5 && side *
        facing(a.xy + run * 0.5 * b.z, vec2<f32>(0.0), run * 0.5 * b.z, a.z, a.z + a.w) > 0.0 {
        tall = min(tall, c.x * U.SolidOpen.y);
    }
    let p = vec3<f32>(a.xy + swung * u * b.z, a.z + v * tall);
    var s: Leaf;
    s.clip = clipOf(p);
    s.world = p;
    s.normal = vec3<f32>(out * cos(angle) - run * sin(angle), 0.0);
    s.at = vec2<f32>((u - 0.5) * b.z, v * tall);
    s.size = vec4<f32>(0.5 * b.z, a.w, b.w, c.y);
    s.inward = c.z;
    var reached = groundShadeAt(p.xy, v * tall, 0.25 * c.x);
    if U.Cover > 0.0 && U.CloudsShadeFigures > 0.5 {
        reached *= 1.0 - cloudShade(cloudsShadeAt(p, b.z));
    }
    s.lit = vec4<f32>(lampLightAt(p), reached);
    return s;
}

@fragment
fn fs_main(s: Leaf) -> @location(0) vec4<f32> {
    if givenWay(s.clip.xy, s.clip.z) {
        discard;
    }
    let sun = lightWay();
    var day = 0.0;
    if sun.z > 0.0 {
        day = 1.0;
    }
    // either face is seen: lit as the one the eye is on
    var n = s.normal;
    var inner = s.inward;
    if dot(n.xy, U.SolidEye.xy - s.world.xy) < 0.0 {
        n = -n;
        inner = mix(1.0 - s.size.z, s.size.z, s.inward);
    }
    var rgb = leaf(s.at.x, s.at.y, s.size.x, s.size.y);
    let diffuse = max(dot(n, sun), 0.0) * day;
    let bounce = 0.45 * max(sun.z, 0.0);
    let outside = U.Ambience + U.LightColor * (diffuse + bounce) * U.LightStrength * s.lit.w;
    // the room's own light, as its walls take it (interior.wgsl)
    let dusk = 1.0 - smoothstep(0.08, 0.2, dot(U.Ambience, vec3<f32>(0.3, 0.59, 0.11)));
    // by its wall, far from the plafond: what of the lamp's light is thrown round, and a little
    let room = U.Ambience * U.SolidIndoor.x + U.SolidLamp * s.size.w * dusk * 0.6 +
        U.LightColor * U.LightStrength * U.SolidIndoor.y * max(sun.z, 0.0);
    rgb = rgb * (mix(outside, room, inner) + s.lit.rgb);
    if U.SolidHaze.x > 0.0 {
        rgb = mix(rgb, U.Fog, 1.0 - exp(-hazeDepth(s.world) / U.SolidHaze.x));
    }
    if U.SolidSight.w > 0.0 {
        let far = distance(s.world.xy, U.SolidSight.xy);
        rgb = mix(rgb, U.Fog, smoothstep(U.SolidSight.z, U.SolidSight.w, far));
    }
    return vec4<f32>(rgb, 1.0);
}
