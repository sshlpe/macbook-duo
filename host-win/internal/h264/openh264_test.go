//go:build darwin

package h264

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/sshlpe/macbook-duo/host-win/internal/yuv"
)

// En el Mac se prueba con el openh264 de Homebrew (brew install openh264), la misma versión que en Windows.
func loadForTest(t *testing.T) {
	t.Helper()
	path := os.Getenv("OPENH264_LIB")
	if path == "" {
		path = "/opt/homebrew/lib/libopenh264.dylib"
	}
	if _, err := os.Stat(path); err != nil {
		t.Skip("sin openh264 (brew install openh264)")
	}
	if err := Load(path); err != nil {
		t.Fatal(err)
	}
}

// Patrón de "pantalla": fondo claro, texto simulado con barras finas y un bloque que se mueve.
func pattern(w, h, frame int) yuv.BGRA {
	stride := w * 4
	pix := make([]byte, stride*h)
	for y := range h {
		for x := range w {
			o := y*stride + x*4
			c := byte(240)
			if (y/12)%3 == 0 && x%7 < 4 && x > 40 && x < w-40 {
				c = 30
			}
			bx := (frame * 16) % (w - 100)
			if x >= bx && x < bx+100 && y >= 100 && y < 200 {
				pix[o], pix[o+1], pix[o+2] = 200, 80, 20
				continue
			}
			pix[o], pix[o+1], pix[o+2], pix[o+3] = c, c, c, 255
		}
	}
	return yuv.BGRA{Pix: pix, W: w, H: h, Stride: stride}
}

func TestEncodeDecodes(t *testing.T) {
	loadForTest(t)
	const sw, sh = 2560, 1440
	ow, oh := yuv.Fit(sw, sh, 1878, 1232)
	enc, err := New(ow, oh, 8_000_000, 60)
	if err != nil {
		t.Fatal(err)
	}
	defer enc.Close()
	t.Logf("salida %dx%d, %d hilos", ow, oh, enc.Threads)

	var stream bytes.Buffer
	var total time.Duration
	keys := 0
	const n = 30
	for i := range n {
		y, u, v := enc.Planes()
		t0 := time.Now()
		yuv.Convert(y, u, v, ow, oh, pattern(sw, sh, i))
		conv := time.Since(t0)
		t1 := time.Now()
		au, key, err := enc.Encode(int64(i*16), i == 20)
		total += time.Since(t1)
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 && !key {
			t.Fatal("el primer cuadro no es keyframe")
		}
		if key {
			keys++
		}
		if i == 0 {
			t.Logf("conversión %v; primer cuadro %d bytes", conv, len(au))
			if !bytes.HasPrefix(au, []byte{0, 0, 0, 1}) {
				t.Fatal("la salida no está en Annex B")
			}
		}
		stream.Write(au)
	}
	if keys != 2 {
		t.Errorf("keyframes = %d, se esperaban 2 (el primero y el forzado)", keys)
	}
	t.Logf("encode promedio %v", total/n)

	ffprobe, err := exec.LookPath("ffprobe")
	if err != nil {
		t.Skip("sin ffprobe para verificar")
	}
	f := filepath.Join(t.TempDir(), "out.h264")
	if err := os.WriteFile(f, stream.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(ffprobe, "-v", "error", "-count_frames", "-select_streams", "v:0",
		"-show_entries", "stream=width,height,profile,nb_read_frames", "-of", "csv=p=0", f).CombinedOutput()
	if err != nil {
		t.Fatalf("ffprobe: %v\n%s", err, out)
	}
	got := string(bytes.TrimSpace(out))
	t.Logf("ffprobe: %s", got)
	want := "Constrained Baseline"
	if !bytes.Contains(out, []byte(want)) || !bytes.Contains(out, []byte("30")) {
		t.Errorf("ffprobe = %q; se esperaba %s con 30 cuadros", got, want)
	}
}
