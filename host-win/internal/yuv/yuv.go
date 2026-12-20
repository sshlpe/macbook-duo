// Package yuv convierte cuadros BGRA (lo que entrega la captura de Windows) a I420 (lo que come el encoder),
// escalando en el mismo paso. BT.601 de rango limitado: es lo que asume un decoder cuando el SPS no trae VUI.
package yuv

import (
	"runtime"
	"sync"
)

// BGRA es un cuadro de origen: 4 bytes por pixel (B, G, R, A), filas de Stride bytes.
type BGRA struct {
	Pix    []byte
	W, H   int
	Stride int
}

// Convert escribe src en los planos I420 de dw×dh (dw y dh pares). Si los tamaños difieren, escala con
// interpolación bilineal. Reparte las filas entre los núcleos disponibles.
func Convert(y, u, v []byte, dw, dh int, src BGRA) {
	xm := axisMap(src.W, dw)
	ym := axisMap(src.H, dh)
	pairs := dh / 2
	workers := min(runtime.NumCPU(), max(pairs/32, 1), 8)
	var wg sync.WaitGroup
	for w := range workers {
		from, to := pairs*w/workers, pairs*(w+1)/workers
		wg.Add(1)
		go func() {
			defer wg.Done()
			convertRows(y, u, v, dw, src, xm, ym, from, to)
		}()
	}
	wg.Wait()
}

// tap: muestra entre las columnas (o filas) a y b, con peso f/256 para b.
type tap struct{ a, b, f int32 }

func axisMap(src, dst int) []tap {
	m := make([]tap, dst)
	if src == dst {
		for i := range m {
			m[i] = tap{int32(i), int32(i), 0}
		}
		return m
	}
	scale := float64(src) / float64(dst)
	for i := range m {
		p := (float64(i)+0.5)*scale - 0.5
		p = max(p, 0)
		a := int(p)
		if a >= src-1 {
			m[i] = tap{int32(src - 1), int32(src - 1), 0}
			continue
		}
		m[i] = tap{int32(a), int32(a + 1), int32((p - float64(a)) * 256)}
	}
	return m
}

func convertRows(yp, up, vp []byte, dw int, src BGRA, xm, ym []tap, fromPair, toPair int) {
	cw := dw / 2
	same := src.W == dw && len(ym) == src.H
	for pr := fromPair; pr < toPair; pr++ {
		r0 := pr * 2
		for cx := 0; cx < cw; cx++ {
			var rs, gs, bs int32
			for dy := range 2 {
				row := r0 + dy
				for dx := range 2 {
					col := cx*2 + dx
					var r, g, b int32
					if same {
						o := row*src.Stride + col*4
						b, g, r = int32(src.Pix[o]), int32(src.Pix[o+1]), int32(src.Pix[o+2])
					} else {
						r, g, b = sample(src, xm[col], ym[row])
					}
					yp[row*dw+col] = uint8(((66*r + 129*g + 25*b + 128) >> 8) + 16)
					rs += r
					gs += g
					bs += b
				}
			}
			rs, gs, bs = rs>>2, gs>>2, bs>>2
			up[pr*cw+cx] = uint8(((-38*rs - 74*gs + 112*bs + 128) >> 8) + 128)
			vp[pr*cw+cx] = uint8(((112*rs - 94*gs - 18*bs + 128) >> 8) + 128)
		}
	}
}

func sample(src BGRA, tx, ty tap) (r, g, b int32) {
	p := src.Pix
	o00 := int(ty.a)*src.Stride + int(tx.a)*4
	o01 := int(ty.a)*src.Stride + int(tx.b)*4
	o10 := int(ty.b)*src.Stride + int(tx.a)*4
	o11 := int(ty.b)*src.Stride + int(tx.b)*4
	fx, fy := tx.f, ty.f
	mix := func(i int) int32 {
		top := int32(p[o00+i])*(256-fx) + int32(p[o01+i])*fx
		bot := int32(p[o10+i])*(256-fx) + int32(p[o11+i])*fx
		return (top*(256-fy) + bot*fy + 32768) >> 16
	}
	return mix(2), mix(1), mix(0)
}

// Fit devuelve el tamaño de salida: el origen entra completo en max (sin agrandar), con lados pares.
func Fit(sw, sh, maxW, maxH int) (int, int) {
	if maxW <= 0 || maxH <= 0 {
		maxW, maxH = sw, sh
	}
	s := min(1.0, float64(maxW)/float64(sw), float64(maxH)/float64(sh))
	w := int(float64(sw)*s) &^ 1
	h := int(float64(sh)*s) &^ 1
	return max(w, 16), max(h, 16)
}
