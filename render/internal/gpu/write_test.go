package gpu

import "testing"

func TestWritePixels_ABigPartLandsInPlaceAndLeavesTheRest(t *testing.T) {
	needGPU(t)
	const w, h = 300, 300
	tex := NewTexture(w, h)
	all := make([]byte, 4*w*h)
	for i := range w * h {
		all[4*i], all[4*i+3] = byte(i%200), 255
	}
	tex.WritePixels(0, 0, w, h, all)
	const pw, ph, px, py = 260, 260, 20, 20
	if pw*ph <= maxPut {
		t.Fatalf("%dx%d pixels go by the draws' uniforms; the test wants the queue's write", pw, ph)
	}
	part := make([]byte, 4*pw*ph)
	for i := range pw * ph {
		part[4*i+1], part[4*i+3] = byte(i%100), 255
	}
	tex.WritePixels(px, py, pw, ph, part)
	got := make([]byte, 4*w*h)
	tex.ReadPixels(got)
	for y := range h {
		for x := range w {
			want := [4]byte{byte((y*w + x) % 200), 0, 0, 255}
			if x >= px && x < px+pw && y >= py && y < py+ph {
				want = [4]byte{0, byte(((y-py)*pw + x - px) % 100), 0, 255}
			}
			if p := pixel(got, w, x, y); p != want {
				t.Fatalf("pixel (%d, %d) is %v, want %v", x, y, p, want)
			}
		}
	}
}

func TestWritePixels_TwoTexturesWrittenWholeInARowBothLand(t *testing.T) {
	needGPU(t)
	const w, h = 300, 300
	var texs [2]*Texture
	for k := range texs {
		texs[k] = NewTexture(w, h)
		all := make([]byte, 4*w*h)
		for i := range w * h {
			all[4*i+k], all[4*i+3] = byte(i%250), 255
		}
		texs[k].WritePixels(0, 0, w, h, all)
	}
	for k, tex := range texs {
		got := make([]byte, 4*w*h)
		tex.ReadPixels(got)
		for i := range w * h {
			want := [4]byte{0, 0, 0, 255}
			want[k] = byte(i % 250)
			if p := pixel(got, w, i%w, i/w); p != want {
				t.Fatalf("texture %d pixel %d is %v, want %v", k, i, p, want)
			}
		}
	}
}

// the texture's pixels drawn, not written: on Vulkan a queue's write once began from an
// undefined layout and lost them
func TestWritePixels_ABigPartOverDrawnPixelsLeavesTheRest(t *testing.T) {
	needGPU(t)
	const w, h = 300, 300
	tex := NewTexture(w, h)
	Fill(Image{Texture: tex}, 0, 0, 1, 1)
	const pw, ph, px, py = 260, 260, 30, 10
	part := make([]byte, 4*pw*ph)
	for i := range pw * ph {
		part[4*i+1], part[4*i+3] = byte(i%100), 255
	}
	tex.WritePixels(px, py, pw, ph, part)
	got := make([]byte, 4*w*h)
	tex.ReadPixels(got)
	for y := range h {
		for x := range w {
			want := [4]byte{0, 0, 255, 255}
			if x >= px && x < px+pw && y >= py && y < py+ph {
				want = [4]byte{0, byte(((y-py)*pw + x - px) % 100), 0, 255}
			}
			if p := pixel(got, w, x, y); p != want {
				t.Fatalf("pixel (%d, %d) is %v, want %v", x, y, p, want)
			}
		}
	}
}

// the topography's sheet of 31 tiles, 71.9 MB staged: past wgpu's 64 MiB staging buffer
func TestWritePixels_AnImagePastAStagingBufferLandsAndSoDoesTheNextBufferWrite(t *testing.T) {
	needGPU(t)
	const w, h = 5808, 3085
	if alignUp(4*w, 256)*h <= 64<<20 {
		t.Fatalf("%dx%d pixels fit one staging buffer; the test wants more", w, h)
	}
	tex := NewTexture(w, h)
	defer tex.Release()
	pix := make([]byte, 4*w*h)
	for y := range h {
		for x := range w {
			i := 4 * (y*w + x)
			pix[i], pix[i+1], pix[i+2], pix[i+3] = byte(y), byte(y>>8), byte(x), 255
		}
	}
	tex.WritePixels(0, 0, w, h, pix)
	tex.ReadPixels(pix)
	for y := range h {
		for x := range w {
			want := [4]byte{byte(y), byte(y >> 8), byte(x), 255}
			if p := pixel(pix, w, x, y); p != want {
				t.Fatalf("pixel (%d, %d) is %v, want %v", x, y, p, want)
			}
		}
	}
	pix = nil
	// a queue write of a batch of its own, after which wgpu frees the big write's staging: a
	// Queue.WriteBuffer copying from what that write left behind crashed
	small := NewTexture(4, 4)
	Fill(Image{Texture: small}, 0, 1, 0, 1)
	got := make([]byte, 64)
	small.ReadPixels(got)
	Fill(Image{Texture: small}, 0, 1, 0, 1)
	Submit()
	layout := NewLayout([]Uniform{{"Color", 4}})
	p := NewMesh("test after a big write", layout.Fields, `
struct Out { @builtin(position) clip: vec4<f32> }
@vertex
fn vs_main(@builtin(vertex_index) vid: u32) -> Out {
    var corners = array<vec2<f32>, 4>(
        vec2<f32>(-1.0, -1.0),
        vec2<f32>(1.0, -1.0),
        vec2<f32>(-1.0, 1.0),
        vec2<f32>(1.0, 1.0),
    );
    var o: Out;
    o.clip = vec4<f32>(corners[vid], 0.5, 1.0);
    return o;
}
@fragment
fn fs_main(o: Out) -> @location(0) vec4<f32> { return U.Color; }`)
	u := make([]byte, layout.Size)
	layout.Put(u, "Color", []float32{1, 0, 0, 1})
	quad := NewIndices([]uint32{0, 1, 2, 1, 2, 3})
	defer quad.Release()
	Mesh(&MeshDraw{Target: Image{Texture: small}, Program: p, Uniforms: u, Indices: quad,
		Blend: Copy})
	small.ReadPixels(got)
	if p := pixel(got, 4, 1, 1); p != [4]byte{255, 0, 0, 255} {
		t.Errorf("a mesh drawn after the big write is %v, want red", p)
	}
}
