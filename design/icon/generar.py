import sys, os, math
out = sys.argv[1]
CUR = 'M0,0 L0,34 L8.5,26 L13.5,38 L18.5,36 L13.5,24.5 L25,24.5 Z'
W, H = 600, 500          # each half of the unfolded phone (local units)
R = 64                   # outer corner radius
B = 12                   # bezel

def make(yaw, pitch, phi, bg, name, FIT=770):
    a, b, f = map(math.radians, (yaw, pitch, phi))
    def P(x, y, z):
        x -= W/2
        xr = x*math.cos(a) - y*math.sin(a)
        yr = x*math.sin(a) + y*math.cos(a)
        return (xr, yr*math.sin(b) - z*math.cos(b))
    # top panel: local (u, v) v=0 top edge, v=H hinge -> 3D
    def top3(u, v):
        h = H - v
        return (u, -h*math.sin(f), h*math.cos(f))
    def bot3(u, v): return (u, v, 0)
    def aff(fn):
        o = P(*fn(0, 0)); ex = P(*fn(1, 0)); ey = P(*fn(0, 1))
        return [ex[0]-o[0], ex[1]-o[1], ey[0]-o[0], ey[1]-o[1], o[0], o[1]]
    At, Ab = aff(top3), aff(bot3)
    pts = [P(*top3(u, v)) for u in (0, W) for v in (0, H)] + [P(*bot3(u, v)) for u in (0, W) for v in (0, H)]
    xs, ys = [p[0] for p in pts], [p[1] for p in pts]
    s = FIT / max(max(xs)-min(xs), max(ys)-min(ys))
    cx, cy = (max(xs)+min(xs))/2, (max(ys)+min(ys))/2
    def fit(A):
        A = [v*s for v in A]
        A[4] += 512 - cx*s; A[5] += 505 - cy*s
        return 'matrix(' + ','.join(f'{v:.4f}' for v in A) + ')'
    Mt, Mb = fit(At), fit(Ab)
    T = 16  # thickness
    # screen-space offsets for thickness
    dz = (0, T*math.cos(b)*s)                                   # bottom slab: down in z
    n = (0, -T*math.cos(f), -T*math.sin(f))                     # top slab: back along -normal
    o0 = P(0, 0, 0); o1 = P(*n); dt = ((o1[0]-o0[0])*s, (o1[1]-o0[1])*s)

    top_shape = f'M0,{H} V{R} Q0,0 {R},0 H{W-R} Q{W},0 {W},{R} V{H} Z'
    bot_shape = f'M0,0 H{W} V{H-R} Q{W},{H} {W-R},{H} H{R} Q0,{H} 0,{H-R} Z'
    r2 = R - B
    top_scr = f'M{B},{H} V{B+r2} Q{B},{B} {B+r2},{B} H{W-B-r2} Q{W-B},{B} {W-B},{B+r2} V{H} Z'
    bot_scr = f'M{B},0 H{W-B} V{H-B-r2} Q{W-B},{H-B} {W-B-r2},{H-B} H{B+r2} Q{B},{H-B} {B},{H-B-r2} Z'

    # keyboard (flat, on-glass)
    rows = [[1]*12, [1.5]+[1]*11+[1.5], [1.8]+[1]*10+[1.7], [2.3]+[1]*9+[2.3], [1, 1, 1.3, 5.6, 1.3, 1, 1]]
    ky0, kh, kg, kx0, kx1 = 38, 46, 10, 40, W-40
    keys = []
    for i, r in enumerate(rows):
        y = ky0 + i*(kh+kg) + (0 if i else 0)
        h = kh*0.75 if i == 0 else kh
        if i: y -= kh*0.25
        tot = sum(r); avail = (kx1-kx0) - kg*(len(r)-1); x = kx0
        for w in r:
            ww = avail*w/tot
            keys.append(f'<rect x="{x:.1f}" y="{y:.1f}" width="{ww:.1f}" height="{h:.1f}" rx="9" fill="#2c2f35"/>'
                        f'<rect x="{x:.1f}" y="{y:.1f}" width="{ww:.1f}" height="{h:.1f}" rx="9" fill="none" stroke="#7feaff" stroke-opacity=".10" stroke-width="2"/>')
            x += ww + kg
    dock = ''.join(f'<rect x="{150+i*52}" y="{H-78}" width="42" height="42" rx="11" fill="{c}"/>'
                   for i, c in enumerate(['#0a84ff', '#30d158', '#ff9f0a', '#ff375f', '#bf5af2', '#64d2ff']))
    bgdef = {'dark': '<radialGradient id="bg" cx="50%" cy="40%" r="80%"><stop offset="0" stop-color="#1a2530"/><stop offset="1" stop-color="#05070a"/></radialGradient>',
             'blue': '<linearGradient id="bg" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#2f9bff"/><stop offset="1" stop-color="#0846c4"/></linearGradient>'}[bg]
    glow = '#19d6ea'
    svg = f'''<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1024 1024" width="1024" height="1024">
<defs>{bgdef}
<linearGradient id="wall" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="#06122e"/><stop offset=".55" stop-color="#0a2a6e"/><stop offset="1" stop-color="#0b4f9e"/></linearGradient>
<linearGradient id="w1" x1="0" y1="0" x2="1" y2="0"><stop offset="0" stop-color="#1fe0ff" stop-opacity=".2"/><stop offset=".6" stop-color="#2ee6ff"/><stop offset="1" stop-color="#0aa8ff" stop-opacity=".6"/></linearGradient>
<linearGradient id="w2" x1="0" y1="0" x2="1" y2="0"><stop offset="0" stop-color="#0b5fd6"/><stop offset="1" stop-color="#1fb8ff"/></linearGradient>
<linearGradient id="kbbg" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#0c0d10"/><stop offset="1" stop-color="#16181c"/></linearGradient>
<linearGradient id="metal" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="#9aa1a9"/><stop offset=".5" stop-color="#3b3f45"/><stop offset="1" stop-color="#7d848c"/></linearGradient>
<linearGradient id="hinge" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="{glow}" stop-opacity="0"/><stop offset=".5" stop-color="{glow}" stop-opacity=".9"/><stop offset="1" stop-color="{glow}" stop-opacity="0"/></linearGradient>
<linearGradient id="sheen" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="#fff" stop-opacity=".12"/><stop offset=".4" stop-color="#fff" stop-opacity="0"/></linearGradient>
<filter id="blur" x="-50%" y="-50%" width="200%" height="200%"><feGaussianBlur stdDeviation="18"/></filter>
<filter id="blur2" x="-50%" y="-50%" width="200%" height="200%"><feGaussianBlur stdDeviation="60"/></filter>
<filter id="soft" x="-50%" y="-50%" width="200%" height="200%"><feGaussianBlur stdDeviation="6"/></filter>
<filter id="cg" x="-80%" y="-80%" width="260%" height="260%"><feGaussianBlur stdDeviation="3"/></filter>
<clipPath id="tc"><path d="{top_scr}"/></clipPath>
</defs>
<rect width="1024" height="1024" fill="url(#bg)"/>
<ellipse cx="512" cy="560" rx="360" ry="260" fill="#0f6f8a" opacity=".22" filter="url(#blur2)"/>
<!-- glow / shadow under device -->
<g transform="{Mb}"><path d="{bot_shape}" fill="{glow}" opacity=".35" filter="url(#blur)" transform="translate(0,30)"/></g>
<!-- bottom half -->
<g transform="translate({dz[0]:.1f},{dz[1]:.1f})"><g transform="{Mb}"><path d="{bot_shape}" fill="#1b1d21" stroke="url(#metal)" stroke-width="4"/></g></g>
<g transform="{Mb}">
 <path d="{bot_shape}" fill="#050506" stroke="url(#metal)" stroke-width="4"/>
 <path d="{bot_scr}" fill="url(#kbbg)"/>
 {''.join(keys)}
 <rect x="150" y="{ky0+5*(kh+kg)-kh*0.25+18:.0f}" width="300" height="{H-B-(ky0+5*(kh+kg)-kh*0.25+18)-26:.0f}" rx="18" fill="#1c2a33" fill-opacity=".55" stroke="{glow}" stroke-width="3.5"/>
 <rect x="{B}" y="0" width="{W-2*B}" height="14" fill="url(#hinge)" opacity=".8"/>
</g>
<!-- top half -->
<g transform="translate({dt[0]:.1f},{dt[1]:.1f})"><g transform="{Mt}"><path d="{top_shape}" fill="#1b1d21" stroke="url(#metal)" stroke-width="4"/></g></g>
<g transform="{Mt}">
 <path d="{top_shape}" fill="#050506" stroke="url(#metal)" stroke-width="4"/>
 <g clip-path="url(#tc)">
  <rect width="{W}" height="{H}" fill="url(#wall)"/>
  <ellipse cx="380" cy="230" rx="260" ry="150" fill="#1fd6ff" opacity=".25" filter="url(#blur)"/>
  <path d="M0,300 C110,170 230,90 340,150 S520,300 {W},210 V{H} H0 Z" fill="url(#w1)" opacity=".55"/>
  <path d="M0,300 C110,170 230,90 340,150 S520,300 {W},210" fill="none" stroke="#2ee6ff" stroke-width="14" opacity=".45" filter="url(#soft)"/>
  <path d="M0,300 C110,170 230,90 340,150 S520,300 {W},210" fill="none" stroke="#b8f8ff" stroke-width="3"/>
  <path d="M0,370 C140,300 280,330 400,300 S540,240 {W},270 V{H} H0 Z" fill="url(#w2)" opacity=".85"/>
  <path d="M0,370 C140,300 280,330 400,300 S540,240 {W},270" fill="none" stroke="#7fdcff" stroke-width="2.5" opacity=".8"/>
  <path d="M0,430 C170,390 330,430 {W},360 V{H} H0 Z" fill="#071a44" opacity=".85"/>
  <rect x="0" y="0" width="{W}" height="40" fill="#000" opacity=".25"/>
  <circle cx="40" cy="{B+14}" r="7" fill="#fff" opacity=".9"/>
  <rect x="60" y="{B+9}" width="44" height="10" rx="5" fill="#fff" opacity=".5"/>
  <rect x="476" y="{B+9}" width="84" height="10" rx="5" fill="#fff" opacity=".5"/>
  <rect x="134" y="{H-92}" width="332" height="70" rx="20" fill="#fff" opacity=".16" stroke="#fff" stroke-opacity=".25" stroke-width="2"/>
  {dock}
  <path d="{top_shape}" fill="url(#sheen)"/>
  <rect x="{B}" y="{H-14}" width="{W-2*B}" height="14" fill="url(#hinge)" opacity=".8"/>
  <g transform="translate(398,176) scale(3.7)"><path d="{CUR}" fill="#9ff4ff" opacity=".7" filter="url(#cg)"/><path d="{CUR}" fill="#fff" stroke="#03141c" stroke-width="2" stroke-linejoin="round"/></g>
 </g>
</g>
</svg>'''
    open(os.path.join(out, name + '.svg'), 'w').write(svg)

make(-28, 38, 16, 'dark', 'icon')                      # K2: icono principal
make(-28, 38, 16, 'dark', 'icon-maskable', FIT=600)    # Android maskable: dentro del círculo seguro (80 %)
