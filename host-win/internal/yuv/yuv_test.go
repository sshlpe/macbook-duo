package yuv

import "testing"

func frame(w, h int) BGRA {
	return BGRA{Pix: make([]byte, w*h*4), W: w, H: h, Stride: w * 4}
}

func bench(b *testing.B, sw, sh, dw, dh int) {
	src := frame(sw, sh)
	y, u, v := make([]byte, dw*dh), make([]byte, dw*dh/4), make([]byte, dw*dh/4)
	b.ResetTimer()
	for b.Loop() {
		Convert(y, u, v, dw, dh, src)
	}
}

func BenchmarkSame1080(b *testing.B)       { bench(b, 1920, 1080, 1920, 1080) }
func BenchmarkScale1440to1878(b *testing.B) { bench(b, 2560, 1440, 1878, 1056) }

func TestColors(t *testing.T) {
	src := frame(4, 2)
	for i := 0; i < len(src.Pix); i += 4 {
		src.Pix[i], src.Pix[i+1], src.Pix[i+2] = 255, 255, 255 // blanco
	}
	y, u, v := make([]byte, 8), make([]byte, 2), make([]byte, 2)
	Convert(y, u, v, 4, 2, src)
	if y[0] != 235 || u[0] != 128 || v[0] != 128 {
		t.Fatalf("blanco → Y=%d U=%d V=%d, se esperaba 235/128/128", y[0], u[0], v[0])
	}
}

func TestFit(t *testing.T) {
	for _, c := range []struct{ sw, sh, mw, mh, w, h int }{
		{2560, 1440, 1878, 1232, 1878, 1056},
		{1920, 1080, 2400, 1600, 1920, 1080},
		{1366, 768, 0, 0, 1366, 768},
	} {
		if w, h := Fit(c.sw, c.sh, c.mw, c.mh); w != c.w || h != c.h {
			t.Errorf("Fit(%v) = %dx%d", c, w, h)
		}
	}
}
