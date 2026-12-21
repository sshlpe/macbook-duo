package main

import (
	"bytes"
	"encoding/binary"
	"image/color"
	"image/png"
	"testing"
)

// El .ico tiene una sola imagen PNG de 32×32, y la silueta (no solo el fondo) toma el color del estado.
func TestTrayIcon(t *testing.T) {
	ico := iconActive
	if binary.LittleEndian.Uint16(ico[4:]) != 1 || ico[6] != 32 || ico[7] != 32 {
		t.Fatalf("cabecera del .ico: % x", ico[:8])
	}
	img, err := png.Decode(bytes.NewReader(ico[22:]))
	if err != nil {
		t.Fatal(err)
	}
	opaque := 0
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			if c.A > 0 {
				opaque++
				if c.R != 0xd9 || c.G != 0x77 {
					t.Fatalf("pixel (%d,%d) no es naranja", x, y)
				}
			}
		}
	}
	if opaque < 60 || opaque > 600 {
		t.Fatalf("%d pixeles opacos: la máscara no parece la silueta", opaque)
	}
}
