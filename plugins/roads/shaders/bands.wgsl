// A network's roads over a flat board (roads' bands.go): triangles lying at the ground's
// height, a vertex its place in the world as two floats' bits and its colour, drawn through
// U.RoadViewProj.

struct RoadPiece {
    @builtin(position) clip: vec4<f32>,
    @location(0) @interpolate(flat) colour: vec4<f32>,
}

@vertex
fn vs_main(@location(0) w: vec3<u32>) -> RoadPiece {
    var out: RoadPiece;
    out.clip = U.RoadViewProj * vec4<f32>(bitcast<f32>(w.x), bitcast<f32>(w.y), 0.0, 1.0);
    out.colour = unpack4x8unorm(w.z);
    return out;
}

@fragment
fn fs_main(in: RoadPiece) -> @location(0) vec4<f32> {
    return vec4<f32>(in.colour.rgb * in.colour.a, in.colour.a);
}
