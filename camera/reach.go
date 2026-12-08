package camera

// Reaching is a camera that bounds the boxes Visible shows, so a grid of them is asked of those
// within its reach alone. Reach is the rectangle every box of the world no larger than w by h it
// shows meets, or a copy of it a world away, and of a row of such boxes side by side in a world
// that does not wrap it shows one run; false while the camera cannot tell.
type Reaching interface {
	Reach(w, h float32) (AABB, bool)
}

// ReachOf is cam's reach for boxes no larger than w by h, false for a camera that is not
// Reaching or cannot tell.
func ReachOf(cam Camera, w, h float32) (AABB, bool) {
	if r, ok := cam.(Reaching); ok {
		return r.Reach(w, h)
	}
	return AABB{}, false
}
