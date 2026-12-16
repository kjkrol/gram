package world

import "testing"

func TestSmallerMeansByCover(t *testing.T) {
	// a red pixel painted whole beside three clear ones of another colour
	pix := []byte{
		200, 0, 0, 255, 0, 90, 0, 0,
		0, 90, 0, 0, 0, 90, 0, 0,
	}
	got := smaller(pix, 2, 2, 1, 1, true)
	if want := [4]byte{200, 0, 0, 64}; [4]byte(got) != want {
		t.Errorf("painted a quarter, the pixel is %v, want %v: the clear pixels' colour kept out",
			got, want)
	}
	got = smaller(pix, 2, 2, 1, 1, false)
	if want := [4]byte{50, 68, 0, 64}; [4]byte(got) != want {
		t.Errorf("plainly, the pixel is %v, want the mean %v", got, want)
	}
	if smaller(nil, 2, 2, 1, 1, false) != nil {
		t.Error("no image gave one")
	}
}
