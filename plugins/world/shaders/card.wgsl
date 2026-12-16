// The cards of the kinds with a body (world.Bodied), registered for every shader: how high the
// cards' views look down from, how far a card reaches past its body, how it leans back and
// spreads for an eye looking steeper, and what the blue of a photograph of the ways out of a
// body says.

// how high over the level a card's views look down from, radians: the 2:1 view's (world's
// bodyElevation, the same)
const shapeElevation: f32 = 0.5235988;

// shapeSteepest is the steepest slope a standing card follows the eye to (shapeRow), 70° down:
// past it a card lies (world's steepest, the same).
const shapeSteepest: f32 = 2.7474774;

// shapeMargin is how far a body's card reaches under its foot and over its top: what the
// cards' eye climbs over half the body's width.
fn shapeMargin(wide: f32) -> f32 {
    return 0.5 * wide * tan(shapeElevation);
}

// shapeRow is where a step up the picture of a body's card goes, for an eye looking along d:
// how far back on the level, off the eye, and how far up. Seen no steeper than the cards'
// elevation it goes straight up; steeper, the card leans back by as much, the eye where its
// picture was taken from, and its rows spread as the outline of a ball squashed, wide across
// and reaching half over the height the card leans about, grows on an upright plane (world's
// grown, the same): on the screen what the card holds there as tall as ever, what stands under
// it going under the ground.
fn shapeRow(d: vec3<f32>, wide: f32, half: f32) -> vec2<f32> {
    let was = tan(shapeElevation);
    let slope = min(abs(d.z) / max(length(d.xy), 1e-3), shapeSteepest);
    if slope <= was {
        return vec2<f32>(0.0, 1.0);
    }
    let across = 0.25 * wide * wide;
    let up = max(half * half, 1e-3);
    let grown = sqrt((up + across * slope * slope) / (up + across * was * was));
    // the eye's elevation e and the cards' own: the card leans back by e less theirs, its
    // rows as long as show grown times as tall on the upright plane
    let e = vec2<f32>(1.0, slope) / sqrt(1.0 + slope * slope);
    let own = vec2<f32>(cos(shapeElevation), sin(shapeElevation));
    let back = e.y * own.x - e.x * own.y;
    let on = e.x * own.x + e.y * own.y;
    return vec2<f32>(back * sign(-d.z), on) * (grown * e.x / own.x);
}

// shapeWaysBlue is the blue of a photograph of the ways out of a body: how far up a cone in
// its lower half, a paint that shines whole (shapeWaysUp, shapeWaysShine).
fn shapeWaysBlue(up: f32, shines: bool) -> f32 {
    return select(0.5 * up, 1.0, shines);
}

// shapeWaysUp is how far up a cone the blue of a photograph of the ways says.
fn shapeWaysUp(blue: f32) -> f32 {
    return min(2.0 * blue, 1.0);
}

// shapeWaysGleam is the blue of a photograph of the ways out of a model: how glossy its surface
// is there and whether a metal, from the middle of its lower half down the glossier of none and
// up the glossier of a metal, so a texel between the two gleams less than either
// (shapeWaysGloss, shapeWaysMetal); a paint that shines whole.
fn shapeWaysGleam(gloss: f32, metal: f32, shines: bool) -> f32 {
    return select(0.25 + 0.2 * gloss * select(-1.0, 1.0, metal > 0.5), 1.0, shines);
}

// shapeWaysGloss is how glossy a model's surface is where the blue of a photograph of the ways
// says, and shapeWaysMetal whether a metal, 1 or 0.
fn shapeWaysGloss(blue: f32) -> f32 {
    return min(abs(blue - 0.25) * 5.0, 1.0) * step(blue, 0.6);
}

fn shapeWaysMetal(blue: f32) -> f32 {
    return step(0.25, blue);
}

// shapeWaysShine is whether the blue of a photograph of the ways says its paint shines.
fn shapeWaysShine(blue: f32) -> bool {
    return blue > 0.75;
}
