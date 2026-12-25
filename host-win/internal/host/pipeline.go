package host

import (
	"errors"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sshlpe/macbook-duo/host-win/internal/h264"
	"github.com/sshlpe/macbook-duo/host-win/internal/logx"
	"github.com/sshlpe/macbook-duo/host-win/internal/platform"
	"github.com/sshlpe/macbook-duo/host-win/internal/yuv"
)

// PipelineConfig: qué monitor y con qué tope de tamaño (los píxeles del teléfono).
type PipelineConfig struct {
	Display    platform.Display
	MaxW, MaxH int
	FPS        int
}

// PipelineStats: lo del último segundo, para el teléfono y el log.
type PipelineStats struct {
	CapturedFPS, EncodedFPS float64
	Kbps, EncodeMs          float64
	Waited                  int // cuadros que esperaron por contrapresión
	Encoder                 string
	Problem                 error // la captura lleva un rato sin abrir (nil: todo bien)
}

// problemAfter: cuánto tiene que fallar la captura para avisarle al teléfono. Un cambio de resolución o de
// monitor también la corta, pero se recupera antes.
const problemAfter = 2500 * time.Millisecond

// Pipeline: captura → I420 (escalado) → openh264 → Sink, en su propia goroutine.
//
// Captura y codificación están desacopladas: cada cuadro capturado se convierte (queda "pendiente") y se
// codifica cuando el sink tiene lugar y pasó el intervalo de fps. Si mientras tanto llega otro, reemplaza al
// pendiente. Así la red lenta salta cuadros intermedios pero nunca deja la pantalla vieja: el último siempre sale.
// Con la pantalla quieta se repite el último cuadro (6 veces cada 50 ms, después cada 100 ms) para que el
// encoder afine el texto, igual que el host del Mac.
type Pipeline struct {
	// OnSize: el tamaño codificado cambió o se aplicó una configuración nueva (para display.state).
	OnSize  func(cfg PipelineConfig, w, h int)
	OnStats func(PipelineStats)

	mu      sync.Mutex
	cfg     PipelineConfig
	changed bool
	sink    Sink
	keyReq  atomic.Bool
	stop    chan struct{}
	done    chan struct{}
}

// NewPipeline arranca el pipeline. El sink puede llegar después (SetSink).
func NewPipeline(cfg PipelineConfig, onSize func(PipelineConfig, int, int), onStats func(PipelineStats)) *Pipeline {
	p := &Pipeline{cfg: cfg, changed: true, OnSize: onSize, OnStats: onStats, stop: make(chan struct{}), done: make(chan struct{})}
	go p.run()
	return p
}

// Configure cambia el monitor o el tamaño.
func (p *Pipeline) Configure(cfg PipelineConfig) {
	p.mu.Lock()
	p.cfg, p.changed = cfg, true
	p.mu.Unlock()
}

// SetSink cambia el destino. El loop fuerza un keyframe al ver el cambio (el nuevo destino empieza de cero):
// si lo pidiera aquí, un encode en curso hacia el destino viejo podía llevárselo.
func (p *Pipeline) SetSink(s Sink) {
	p.mu.Lock()
	p.sink = s
	p.mu.Unlock()
}

// RequestKeyframe: el teléfono perdió el hilo del video.
func (p *Pipeline) RequestKeyframe() { p.keyReq.Store(true) }

// Stop detiene la goroutine y espera a que suelte la captura y el encoder.
func (p *Pipeline) Stop() {
	close(p.stop)
	<-p.done
}

func (p *Pipeline) snapshot() (PipelineConfig, bool, Sink) {
	p.mu.Lock()
	defer p.mu.Unlock()
	ch := p.changed
	p.changed = false
	return p.cfg, ch, p.sink
}

func (p *Pipeline) run() {
	runtime.LockOSThread() // la captura depende del escritorio de Windows al que está unido el hilo
	defer close(p.done)
	var (
		capt     platform.Capturer
		enc      *h264.Encoder
		lastSink Sink
		cfg      PipelineConfig
		encBps   int
		pending  bool
		sizeSent bool
		last     struct{ frame, encode time.Time }
		repeats  int
		fail     struct { // la captura no abre
			since time.Time
			err   error
		}
		// estadísticas
		stats    PipelineStats
		statsAt  = time.Now()
		encTotal time.Duration
		bytes    int
	)
	defer func() {
		if capt != nil {
			capt.Close()
		}
		if enc != nil {
			enc.Close()
		}
	}()
	for {
		select {
		case <-p.stop:
			return
		default:
		}
		c, changed, sink := p.snapshot()
		// Cada segundo pase lo que pase (red atascada, captura que se reabre): para el teléfono es el latido, y
		// si falta, da la conexión por muerta.
		if dt := time.Since(statsAt); dt >= time.Second && sink != nil && p.OnStats != nil {
			s := dt.Seconds()
			out := PipelineStats{CapturedFPS: stats.CapturedFPS / s, EncodedFPS: stats.EncodedFPS / s,
				Kbps: float64(bytes) * 8 / 1000 / s, Waited: stats.Waited, Encoder: "openh264 · " + sink.Name()}
			if stats.EncodedFPS > 0 {
				out.EncodeMs = float64(encTotal.Microseconds()) / 1000 / stats.EncodedFPS
			}
			if fail.err != nil && time.Since(fail.since) >= problemAfter {
				out.Problem = fail.err
			}
			p.OnStats(out)
			stats, encTotal, bytes, statsAt = PipelineStats{}, 0, 0, time.Now()
		}
		if sink != lastSink {
			lastSink = sink
			p.keyReq.Store(true)
		}
		if changed || capt == nil {
			if capt != nil {
				capt.Close()
				capt = nil
			}
			cfg = c
			var err error
			platform.AttachInputDesktop()
			if capt, err = platform.OpenCapture(cfg.Display); err != nil {
				if fail.err == nil {
					fail.since = time.Now()
				}
				if fail.err == nil || fail.err.Error() != err.Error() { // una vez, no cada segundo
					logx.Printf("captura de %s: %v; se reintenta cada segundo", cfg.Display.Name, err)
				}
				fail.err = err
				capt = nil
				p.markChanged()
				if p.sleep(time.Second) {
					return
				}
				continue
			}
			logx.Printf("captura: %s %dx%d, tope %dx%d a %d fps", cfg.Display.Name, cfg.Display.Bounds.W, cfg.Display.Bounds.H, cfg.MaxW, cfg.MaxH, cfg.FPS)
			fail.err = nil
			pending, sizeSent = false, false
		}
		interval := time.Second / time.Duration(max(cfg.FPS, 1))
		timeout := 50 * time.Millisecond
		if pending {
			timeout = 4 * time.Millisecond
		}
		var cerr error
		got, err := capt.Next(timeout, func(f yuv.BGRA) {
			w, h := yuv.Fit(f.W, f.H, cfg.MaxW, cfg.MaxH)
			if enc == nil || enc.W != w || enc.H != h {
				if enc != nil {
					enc.Close()
					enc = nil
				}
				bps := 8_000_000
				if sink != nil {
					bps = sink.Bitrate()
				}
				var e error
				if enc, e = h264.New(w, h, bps, max(cfg.FPS, 30)); e != nil {
					cerr = e
					return
				}
				encBps = bps
				logx.Printf("encoder: openh264 %dx%d, %d hilos", w, h, enc.Threads)
				p.keyReq.Store(true)
				sizeSent = false
			}
			y, u, v := enc.Planes()
			yuv.Convert(y, u, v, w, h, f)
		})
		if cerr != nil {
			logx.Printf("encoder: %v", cerr)
			if p.sleep(time.Second) {
				return
			}
			continue
		}
		if err != nil {
			if !errors.Is(err, platform.ErrAccessLost) {
				logx.Printf("captura: %v", err)
			}
			capt.Close()
			capt = nil
			if p.sleep(200 * time.Millisecond) { // UAC o cambio de resolución: se reabre en un momento
				return
			}
			continue
		}
		now := time.Now()
		if got {
			pending, repeats = true, 0
			last.frame = now
			stats.CapturedFPS++
		}
		if enc != nil && !sizeSent && p.OnSize != nil {
			sizeSent = true
			p.OnSize(cfg, enc.W, enc.H)
		}
		if enc == nil || sink == nil {
			continue
		}
		encodeNow := false
		switch {
		case pending && now.Sub(last.encode) >= interval:
			encodeNow = true
		case !pending && now.Sub(last.frame) >= 80*time.Millisecond:
			gap := 50 * time.Millisecond
			if repeats >= 6 {
				gap = 100 * time.Millisecond
			}
			if now.Sub(last.encode) >= gap {
				encodeNow = true
				repeats++
			}
		}
		if !encodeNow {
			continue
		}
		if !sink.Ready() {
			if pending {
				stats.Waited++
			}
			continue
		}
		if bps := sink.Bitrate(); abs(bps-encBps)*20 > encBps {
			enc.SetBitrate(bps)
			encBps = bps
		}
		t0 := time.Now()
		au, key, err := enc.Encode(t0.UnixMilli(), p.keyReq.Swap(false))
		encTotal += time.Since(t0)
		if err != nil {
			logx.Printf("encode: %v", err)
			p.keyReq.Store(true)
			continue
		}
		dur := now.Sub(last.encode)
		if last.encode.IsZero() || dur > time.Second {
			dur = interval
		}
		last.encode = now
		pending = false
		if au != nil {
			sink.Send(au, key, dur)
			bytes += len(au)
			stats.EncodedFPS++
		}
	}
}

func (p *Pipeline) markChanged() {
	p.mu.Lock()
	p.changed = true
	p.mu.Unlock()
}

// sleep espera d; devuelve true si hay que terminar.
func (p *Pipeline) sleep(d time.Duration) bool {
	select {
	case <-p.stop:
		return true
	case <-time.After(d):
		return false
	}
}
