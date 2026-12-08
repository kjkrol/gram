// The mean colour of each of the kinds' photographs on the world's atlas (image0), a texel each
// in the order of the kinds' table (image1): a side a column, a kind a row; straight, weighed by
// how much of a texel is there.

struct FarMean {
    @builtin(position) clip: vec4<f32>,
}

// farMeanTable is the float the kinds' table holds at col of row, its four bytes a texel.
fn farMeanTable(col: f32, row: f32) -> f32 {
    let t = imageSrc1At(imageSrc1Origin() + vec2<f32>(col + 0.5, row + 0.5));
    return bitcast<f32>(pack4x8unorm(t));
}

@vertex
fn vs_main(@builtin(vertex_index) vid: u32) -> FarMean {
    var xs = array<f32, 6>(-1.0, 1.0, -1.0, 1.0, 1.0, -1.0);
    var ys = array<f32, 6>(-1.0, -1.0, 1.0, -1.0, 1.0, 1.0);
    var m: FarMean;
    m.clip = vec4<f32>(xs[vid], ys[vid], 0.0, 1.0);
    return m;
}

// how many samples a photograph is read at each way
const farMeanSamples: i32 = 24;

@fragment
fn fs_main(m: FarMean) -> @location(0) vec4<f32> {
    let side = floor(m.clip.x);
    let row = floor(m.clip.y);
    let r = vec4<f32>(farMeanTable(4.0 + 4.0 * side, row), farMeanTable(5.0 + 4.0 * side, row),
        farMeanTable(6.0 + 4.0 * side, row), farMeanTable(7.0 + 4.0 * side, row));
    var sum = vec4<f32>(0.0);
    for (var j = 0; j < farMeanSamples; j = j + 1) {
        for (var i = 0; i < farMeanSamples; i = i + 1) {
            let at = (vec2<f32>(f32(i), f32(j)) + 0.5) / f32(farMeanSamples);
            sum = sum + imageSrc0At(mix(r.xy, r.zw, at));
        }
    }
    if sum.a <= 0.0 {
        return vec4<f32>(0.0, 0.0, 0.0, 1.0);
    }
    return vec4<f32>(sum.rgb / sum.a, 1.0);
}
