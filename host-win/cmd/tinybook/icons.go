package main

import (
	"bytes"
	_ "embed"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
)

// Íconos de la bandeja: la silueta del ícono de Tinybook (tray.png, máscara blanca de 32 px que sale de
// design/icon/generar.sh) pintada del color del estado. Un .ico puede llevar un PNG adentro (Vista en adelante).
//
//go:embed tray.png
var trayMask []byte

var (
	iconIdle    = makeIcon(color.RGBA{0x9a, 0xa3, 0xad, 0xff})
	iconActive  = makeIcon(color.RGBA{0xd9, 0x77, 0x57, 0xff}) // el naranja de la app: en uso
	iconOffline = makeIcon(color.RGBA{0xe0, 0x1e, 0x2b, 0xff}) // rojo puro: que no se confunda con el naranja
)

func makeIcon(c color.RGBA) []byte {
	mask, err := png.Decode(bytes.NewReader(trayMask))
	if err != nil {
		panic("tray.png: " + err.Error())
	}
	b := mask.Bounds()
	n := b.Dx()
	img := image.NewNRGBA(image.Rect(0, 0, n, b.Dy()))
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < n; x++ {
			_, _, _, a := mask.At(b.Min.X+x, b.Min.Y+y).RGBA()
			img.SetNRGBA(x, y, color.NRGBA{c.R, c.G, c.B, uint8(a >> 8)})
		}
	}
	var p bytes.Buffer
	_ = png.Encode(&p, img)

	var ico bytes.Buffer
	w := func(v any) { _ = binary.Write(&ico, binary.LittleEndian, v) }
	w(uint16(0)) // reservado
	w(uint16(1)) // tipo: ícono
	w(uint16(1)) // una imagen
	ico.Write([]byte{byte(n), byte(b.Dy()), 0, 0})
	w(uint16(1))  // planos
	w(uint16(32)) // bits por pixel
	w(uint32(p.Len()))
	w(uint32(22)) // offset: 6 + 16
	ico.Write(p.Bytes())
	return ico.Bytes()
}
