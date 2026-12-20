package host

import (
	"encoding/binary"
	"time"

	"github.com/pion/webrtc/v4"
	"github.com/pion/webrtc/v4/pkg/media"

	"github.com/sshlpe/macbook-duo/host-win/internal/logx"
)

// Sink: adónde va el video codificado. Lo usa solo la goroutine del pipeline.
type Sink interface {
	Ready() bool // ¿cabe otro cuadro ya? (contrapresión antes de codificar)
	Send(au []byte, key bool, dur time.Duration)
	Bitrate() int // objetivo actual para el encoder, en bps
	Name() string
}

// DirectSink: video por el DataChannel "video" (el modo por defecto de la PWA desde 2026-12-20). Mismo
// formato y mismo control de tasa que host-mac/Sources/DuoHost/DirectVideo.swift:
//
//	encabezado de 12 bytes (little endian) + trozo del cuadro en Annex B:
//	u32 seq · u16 índice del trozo · u16 total de trozos · u8 flags (1 = keyframe) · 3 bytes en cero
//
// Contrapresión: si el canal tiene más de ~50 ms de datos sin salir, no se codifica el cuadro siguiente.
// Control de tasa: si la cola crece en dos mediciones seguidas, el objetivo baja al 80 % de lo que salió de
// verdad; si está vacía y se está usando lo que hay, sube un 6 % cada 200 ms hasta el tope que pidió el teléfono.
type DirectSink struct {
	dc        *webrtc.DataChannel
	maxBps    int
	minBps    int
	targetBps int
	seq       uint32
	enqueued  uint64
	tick      struct {
		t   time.Time
		enq uint64
		buf uint64
	}
	backlogBefore bool
	relayCap      func() int // tope extra cuando la ruta va por TURN (0 = sin tope)
	buf           []byte
}

const (
	directHeader = 12
	directChunk  = 16 * 1024 // seguro como mensaje SCTP en cualquier navegador
)

// NewDirectSink: mbps es el tope que pidió el teléfono.
func NewDirectSink(dc *webrtc.DataChannel, mbps float64, relayCap func() int) *DirectSink {
	maxBps := int(min(max(mbps, 2), 80) * 1e6)
	s := &DirectSink{dc: dc, maxBps: maxBps, minBps: 1_000_000, targetBps: maxBps / 2, relayCap: relayCap}
	s.tick.t = time.Now()
	logx.Printf("video directo: hasta %d Mbps, adaptativo", maxBps/1_000_000)
	return s
}

func (s *DirectSink) Name() string { return "directo" }

func (s *DirectSink) ceiling() int {
	c := s.maxBps
	if r := s.relayCap(); r > 0 {
		c = min(c, r)
	}
	return c
}

func (s *DirectSink) Bitrate() int {
	s.adapt()
	return min(s.targetBps, s.ceiling())
}

func (s *DirectSink) Ready() bool {
	if s.dc.ReadyState() != webrtc.DataChannelStateOpen {
		return false
	}
	limit := uint64(max(s.targetBps/8*50/1000, 24*1024))
	return s.dc.BufferedAmount() <= limit
}

func (s *DirectSink) adapt() {
	now := time.Now()
	dt := now.Sub(s.tick.t).Seconds()
	if dt < 0.2 {
		return
	}
	buf := s.dc.BufferedAmount()
	drained := float64(s.enqueued-s.tick.enq) - (float64(buf) - float64(s.tick.buf))
	rate := max(drained, 0) * 8 / dt
	backlog := float64(buf) * 8 / float64(s.targetBps)
	next := s.targetBps
	appLimited := rate < float64(s.targetBps)*0.5
	if backlog > 0.03 && s.backlogBefore {
		next = min(s.targetBps, int(rate*0.8))
	} else if backlog < 0.01 && !appLimited {
		next = int(float64(s.targetBps) * 1.06)
	}
	next = min(max(next, s.minBps), s.maxBps)
	if abs(next-s.targetBps)*20 > s.targetBps {
		s.targetBps = next
	}
	s.tick.t, s.tick.enq, s.tick.buf = now, s.enqueued, buf
	s.backlogBefore = backlog > 0.03
}

func (s *DirectSink) Send(au []byte, key bool, _ time.Duration) {
	s.seq++
	count := max(1, (len(au)+directChunk-1)/directChunk)
	var flags byte
	if key {
		flags = 1
	}
	for i := range count {
		start, end := i*directChunk, min((i+1)*directChunk, len(au))
		s.buf = s.buf[:0]
		s.buf = binary.LittleEndian.AppendUint32(s.buf, s.seq)
		s.buf = binary.LittleEndian.AppendUint16(s.buf, uint16(i))
		s.buf = binary.LittleEndian.AppendUint16(s.buf, uint16(count))
		s.buf = append(s.buf, flags, 0, 0, 0)
		s.buf = append(s.buf, au[start:end]...)
		if err := s.dc.Send(s.buf); err != nil {
			return
		}
		s.enqueued += uint64(len(s.buf))
	}
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// TrackSink: la pista de video de WebRTC (el modo de siempre; la PWA lo usa si no tiene WebCodecs). Sin
// estimación de ancho de banda: bitrate fijo, más bajo por TURN.
type TrackSink struct {
	track    *webrtc.TrackLocalStaticSample
	relayCap func() int
}

// NewTrackSink envuelve la pista.
func NewTrackSink(t *webrtc.TrackLocalStaticSample, relayCap func() int) *TrackSink {
	return &TrackSink{track: t, relayCap: relayCap}
}

func (s *TrackSink) Name() string { return "pista WebRTC" }
func (s *TrackSink) Ready() bool  { return true }

func (s *TrackSink) Bitrate() int {
	if r := s.relayCap(); r > 0 {
		return r
	}
	return 8_000_000
}

func (s *TrackSink) Send(au []byte, _ bool, dur time.Duration) {
	_ = s.track.WriteSample(media.Sample{Data: au, Duration: dur})
}
