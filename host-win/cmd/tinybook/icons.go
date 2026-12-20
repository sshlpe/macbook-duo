package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
)

// Íconos de la bandeja: dos paneles (el teléfono doble) del color del estado. Se dibujan aquí para no
// cargar archivos; un .ico puede llevar un PNG adentro (Windows Vista en adelante).
var (
	iconIdle    = makeIcon(color.RGBA{0x9a, 0xa3, 0xad, 0xff})
	iconActive  = makeIcon(color.RGBA{0x2e, 0xb8, 0x6b, 0xff})
	iconOffline = makeIcon(color.RGBA{0xd9, 0x5c, 0x4a, 0xff})
)

func makeIcon(c color.RGBA) []byte {
	const n = 32
	img := image.NewRGBA(image.Rect(0, 0, n, n))
	panel := func(x0, x1 int) {
		for y := 4; y < n-4; y++ {
			for x := x0; x < x1; x++ {
				// Esquinas redondeadas de 2 px.
				if (y < 6 || y >= n-6) && (x < x0+2 || x >= x1-2) {
					dx, dy := min(x-x0, x1-1-x), min(y-4, n-5-y)
					if dx+dy < 2 {
						continue
					}
				}
				img.SetRGBA(x, y, c)
			}
		}
	}
	panel(3, 15)
	panel(17, 29)
	var p bytes.Buffer
	_ = png.Encode(&p, img)

	var ico bytes.Buffer
	w := func(v any) { _ = binary.Write(&ico, binary.LittleEndian, v) }
	w(uint16(0)) // reservado
	w(uint16(1)) // tipo: ícono
	w(uint16(1)) // una imagen
	ico.Write([]byte{n, n, 0, 0})
	w(uint16(1))  // planos
	w(uint16(32)) // bits por pixel
	w(uint32(p.Len()))
	w(uint32(22)) // offset: 6 + 16
	ico.Write(p.Bytes())
	return ico.Bytes()
}
