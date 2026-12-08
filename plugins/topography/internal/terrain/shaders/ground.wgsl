// What the ground's shaders share with the sea's over it (mesh.wgsl, sea.wgsl): the board
// painted flat as a level reads it and the air before it; the light falling on it is the
// topography's grounds' (the painter's grounds.wgsl).

// levelAlbedo is albedo at p from the board painted flat as the level reads it, U.AlbedoPx
// pixels a cell: shrunk at the strategic levels, so far off a cell's pattern does not shimmer.
fn levelAlbedo(p: vec2<f32>) -> vec3<f32> {
    return imageSrc1Linear(imageSrc1Origin() + p / U.Cell * U.AlbedoPx).rgb;
}

// how many pixels a cell spans at least for the shore's swell and surf to be read
const shoreFrom: f32 = 3.0;

// hazeDepth is how much air lies between the eye and the ground point p, world units: its
// distance from U.Eye, or seen from above (U.HazeUp) the air over p up to that height, along the
// lines of sight U.HazeWay.
fn hazeDepth(p: vec3<f32>) -> f32 {
    if U.HazeUp <= 0.0 {
        return distance(U.Eye, p);
    }
    return max(U.HazeUp - p.z, 0.0) / max(-U.HazeWay.z, 0.05);
}
