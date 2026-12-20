"""Ícono de Tinybook: el plegable abierto como notebook, de un solo contorno (sin bisagra), con la pantalla
arriba y un teclado en pantalla abajo. Todo en blanco sobre un degradado coral → rosado.

Escribe en el directorio que se le pase:
  icon.svg           cuadrado completo (iOS y el navegador recortan sus propias esquinas)
  icon-maskable.svg  más chico, dentro del círculo seguro del 80 % (Android recorta con su propia forma)
  icon-mac.svg       cuadrado redondeado de macOS (824 px con radio 185, centrado en 1024)
  tray.svg           solo el dibujo, sin fondo: la bandeja de Windows lo pinta del color del estado
Lo usa generar.sh, que además saca los PNG, el .icns y el ícono de la bandeja."""
import sys

out = sys.argv[1]

# Contorno: panel de arriba de pie y panel de abajo acostado en perspectiva, unidos por una curva.
OUTLINE = ("M372,336 Q372,300 408,300 H796 Q832,300 832,336 V570 Q832,600 811,621 L677,755 Q652,780 616,780 "
           "H228 Q192,780 217,755 L351,621 Q372,600 372,570 Z")
ARROW = "M0,0 L0,92 L23,70 L37,103 L52,97 L38,64 L69,64 Z"

def keys():
    # Teclas en coordenadas del panel acostado (460 × 300), llevadas a la perspectiva con la misma matriz.
    r, y = [], 34
    for n, inset in [(9, 30), (8, 52), (7, 74)]:
        w = (460 - 2*inset - (n-1)*12) / n
        r += [f'<rect x="{inset + i*(w+12):.1f}" y="{y}" width="{w:.1f}" height="38" rx="9"/>' for i in range(n)]
        y += 52
    r.append(f'<rect x="130" y="{y}" width="200" height="38" rx="9"/>')
    return '<g transform="matrix(1,0,-0.6,0.6,372,600)" fill="#fff" fill-opacity=".9">' + "".join(r) + "</g>"

# El dibujo ocupa 192..832 × 300..780; con translate(0,-28) queda centrado en (512, 512).
DRAWING = (f'<g transform="translate(0,-28)">'
           f'<path d="{OUTLINE}" fill="none" stroke="#fff" stroke-width="20" stroke-linejoin="round"/>'
           f'{keys()}'
           f'<path d="{ARROW}" transform="translate(560,380)" fill="#fff" stroke="#fff" stroke-width="4" stroke-linejoin="round"/>'
           f'</g>')

BG = ('<linearGradient id="c" x1="0" y1="0" x2="1" y2="1">'
      '<stop offset="0" stop-color="#ff7a59"/><stop offset="1" stop-color="#ff4f8b"/></linearGradient>')

def svg(body, defs=""):
    return (f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1024 1024" width="1024" height="1024">'
            f'<defs>{defs}</defs>{body}</svg>')

def scaled(s):  # el dibujo escalado desde el centro
    return f'<g transform="translate(512,512) scale({s}) translate(-512,-512)">{DRAWING}</g>'

files = {
    # En el cuadrado de macOS el dibujo ocupa ~78 % del ancho; a sangre completa se mantiene esa proporción.
    "icon": svg(f'<rect width="1024" height="1024" fill="url(#c)"/>{scaled(1.24)}', BG),
    # Media diagonal del dibujo ≈ 400 px: con escala 0.98 queda dentro del círculo seguro (radio 410).
    "icon-maskable": svg(f'<rect width="1024" height="1024" fill="url(#c)"/>{scaled(0.98)}', BG),
    "icon-mac": svg(f'<rect x="100" y="100" width="824" height="824" rx="185" fill="url(#c)"/>{DRAWING}', BG),
    # Bandeja (16–32 px): más grueso y sin teclas, que a ese tamaño son ruido.
    "tray": svg(f'<g transform="translate(512,512) scale(1.5) translate(-512,-512) translate(0,-28)">'
                f'<path d="{OUTLINE}" fill="none" stroke="#fff" stroke-width="44" stroke-linejoin="round"/>'
                f'<path d="{ARROW}" transform="translate(540,360) scale(2.1)" fill="#fff"/></g>'),
}
for name, content in files.items():
    open(f"{out}/{name}.svg", "w").write(content)
