package host

import (
	"fmt"
	"runtime"
	"strings"
	"time"

	"github.com/sshlpe/macbook-duo/host-win/internal/h264"
	"github.com/sshlpe/macbook-duo/host-win/internal/platform"
	"github.com/sshlpe/macbook-duo/host-win/internal/yuv"
)

// SelfTest prueba lo que no se puede probar desde el Mac: monitores, captura DXGI, conversión y encoder en
// este PC. Repite el encode del primer cuadro para medir el costo con la resolución típica del teléfono.
func SelfTest() (bool, string) {
	runtime.LockOSThread() // ver Pipeline.run; quien llama le da su propia goroutine si va a seguir
	platform.AttachInputDesktop()
	var b strings.Builder
	ds := platform.Displays()
	fmt.Fprintf(&b, "%d monitores:", len(ds))
	for _, d := range ds {
		fmt.Fprintf(&b, " [%s %dx%d en (%d,%d) escala %.2f]", d.Name, d.Bounds.W, d.Bounds.H, d.Bounds.X, d.Bounds.Y, d.Scale)
	}
	if len(ds) == 0 {
		return false, b.String()
	}
	capt, err := platform.OpenCapture(ds[0])
	if err != nil {
		fmt.Fprintf(&b, " · captura: ERROR %v", err)
		return false, b.String()
	}
	defer capt.Close()

	var enc *h264.Encoder
	var convMs []float64
	frames := 0
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && frames < 30 {
		got, err := capt.Next(200*time.Millisecond, func(f yuv.BGRA) {
			if enc == nil {
				w, h := yuv.Fit(f.W, f.H, 1878, 1232) // un Surface Duo / teléfono grande
				var e error
				if enc, e = h264.New(w, h, 8_000_000, 60); e != nil {
					fmt.Fprintf(&b, " · encoder: ERROR %v", e)
					return
				}
				fmt.Fprintf(&b, " · cuadro %dx%d (stride %d) → %dx%d, %d hilos", f.W, f.H, f.Stride, w, h, enc.Threads)
			}
			t0 := time.Now()
			y, u, v := enc.Planes()
			yuv.Convert(y, u, v, enc.W, enc.H, f)
			convMs = append(convMs, float64(time.Since(t0).Microseconds())/1000)
		})
		if err != nil {
			fmt.Fprintf(&b, " · captura: ERROR %v", err)
			return false, b.String()
		}
		if got {
			frames++
		}
	}
	if enc == nil {
		fmt.Fprintf(&b, " · no llegó ningún cuadro")
		return false, b.String()
	}
	defer enc.Close()
	var encTotal time.Duration
	var size int
	const n = 30
	for i := range n {
		t0 := time.Now()
		au, _, err := enc.Encode(int64(i*16), i == 0)
		encTotal += time.Since(t0)
		if err != nil {
			fmt.Fprintf(&b, " · encode: ERROR %v", err)
			return false, b.String()
		}
		if i == 0 {
			size = len(au)
		}
	}
	avg := 0.0
	for _, c := range convMs {
		avg += c
	}
	avg /= float64(len(convMs))
	fmt.Fprintf(&b, " · %d cuadros capturados · conversión %.1f ms · encode %.1f ms (keyframe %d KB)",
		frames, avg, float64(encTotal.Microseconds())/1000/n, size/1024)
	return true, b.String()
}
