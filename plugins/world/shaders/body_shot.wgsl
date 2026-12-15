// A body photographed into a sprite, a draw a photograph (world's shots): U.ShotBody its row in
// the bodies' table, how wide and how tall it is and how many parts it has; U.ShotFrom the way
// the eye looks, radians against the clock off the body's x, how high over the level it looks
// down from, what the photograph takes, and whether it is taken from straight above. From the
// side the picture is the body thrown along the lines of sight on the upright plane through its
// foot, across the look: as wide as the body, and from under its foot to over its top by what
// the lines climb over half its width (world's shotMargin). From above it is the body's square.
// It takes the body in its tones under the photograph's own light, its paint alone, the ways
// out of it — across and up the picture, in the red and the green, the third toward the eye, and
// in the blue how far up a cone or that its paint shines (shapeWaysBlue) — its depth alone, or
// its shining paints alone where the depth taken before says nothing of it hides them.

@vertex
fn vs_main(@builtin(vertex_index) vid: u32) -> ShapeCard {
    var c: ShapeCard;
    c.clip = vec4<f32>(0.0, 0.0, -1.0, 1.0);
    let row = U.ShotBody.x;
    let wide = U.ShotBody.y;
    let tall = U.ShotBody.z;
    let slot = f32(vid / 6u);
    if slot >= U.ShotBody.w {
        return c;
    }
    let col = shapeRowTexels + shapePartTexels * slot;
    let t0 = shapeTexel(col, row);
    let t1 = shapeTexel(col + 1.0, row);
    let t2 = shapeTexel(col + 2.0, row);
    if round(t2.x * 255.0) < 0.5 {
        return c;
    }
    let a = shapePoint(t0, wide, tall);
    let b = shapePoint(t1, wide, tall);
    let v = shotView();
    let p = shapeCardOf(&c, vid, a, b, t0.w * wide, t1.w * wide, t2, row, wide, v.way,
        vec3<f32>(0.0), true, slot * 7.31);
    c.clip = shotClip(p, v, wide, tall);
    c.deep = vec2<f32>(c.clip.z, 1.0);
    c.lit.w = -1.0 / shotReach(wide, tall);
    c.dots.w = 0.0;
    c.light = vec4<f32>(1.0, 1.0, 1.0, 0.0);
    return c;
}

struct Shot {
    @location(0) color: vec4<f32>,
    @builtin(frag_depth) depth: f32,
}

@fragment
fn fs_main(c: ShapeCard) -> Shot {
    let m = shapeMet(c, true);
    if m.far < 0.0 {
        discard;
    }
    let v = shotView();
    let takes = round(U.ShotFrom.z);
    let lies = clamp(c.deep.x + m.far * c.lit.w, 0.0, 1.0);
    let shines = shapeShines(c);
    let paint = shapeColour(c, m);
    var rgb = paint;
    if takes == shotLit {
        let sun = normalize(v.right * shotLight.x + v.up * shotLight.y - v.way * shotLight.z);
        rgb *= shapeTone(shapeFacing(m, sun));
        if shines {
            rgb = max(rgb, paint);
        }
    } else if takes == shotWays {
        rgb = vec3<f32>(dot(m.out, v.right) * 0.5 + 0.5, dot(m.out, v.up) * 0.5 + 0.5,
            shapeWaysBlue(m.up, shines));
    } else if takes == shotDepth {
        return Shot(vec4<f32>(0.0), lies);
    } else if takes == shotGlow && !shines {
        discard;
    }
    return Shot(vec4<f32>(min(rgb, vec3<f32>(1.0)), 1.0), lies);
}
