// Package h264 codifica con openh264 (Cisco), cargado en tiempo de ejecución y llamado por su vtable de C.
//
// Por qué openh264 y no Media Foundation: es una sola DLL con una API C chica, funciona igual en cualquier PC
// (y en el Mac, para probar), y su modo SCREEN_CONTENT_REAL_TIME está pensado para pantallas. Es por software:
// si el encode resulta caro en el PC real, el siguiente paso es el encoder por hardware de Media Foundation.
//
// Las estructuras de abajo reproducen codec_app_def.h de la 2.7.0 (la misma versión que se descarga en Windows).
// Los offsets de SEncParamExt se midieron con offsetof (ver offsets en encParamExt) y son iguales en x64 y arm64:
// la estructura solo tiene int, bool, float y enums.
package h264

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"unsafe"

	"github.com/sshlpe/macbook-duo/host-win/internal/dyn"
)

const (
	usageScreenRealTime = 1  // SCREEN_CONTENT_REAL_TIME
	rcBitrateMode       = 1  // RC_BITRATE_MODE
	videoFormatI420     = 23 // videoFormatI420
	frameTypeIDR        = 1
	frameTypeI          = 2
	frameTypeSkip       = 4
	optBitrate          = 5  // ENCODER_OPTION_BITRATE
	optTraceLevel       = 25 // ENCODER_OPTION_TRACE_LEVEL
	spatialLayerAll     = 4
	maxLayers           = 128
)

// Offsets dentro de SEncParamExt (924 bytes) y de SSpatialLayerConfig (200 bytes, el primero en 32).
const (
	encParamExtSize       = 924
	offUsageType          = 0
	offPicWidth           = 4
	offPicHeight          = 8
	offTargetBitrate      = 12
	offRCMode             = 16
	offMaxFrameRate       = 20
	offSpatialLayerNum    = 28
	offLayer0             = 32
	offLayerWidth         = offLayer0 + 0
	offLayerHeight        = offLayer0 + 4
	offLayerFrameRate     = offLayer0 + 8
	offLayerBitrate       = offLayer0 + 12
	offLayerSliceMode     = offLayer0 + 32
	offLayerSliceNum      = offLayer0 + 36
	offIntraPeriod        = 836
	offSpsPpsIDStrategy   = 844
	offEnableFrameSkip    = 860
	offMultipleThreadIdc  = 892
	sliceModeFixedNum     = 1 // SM_FIXEDSLCNUM_SLICE
	spsPpsIDConstant      = 0 // CONSTANT_ID: el SPS no cambia de id en cada keyframe
)

type sourcePicture struct {
	colorFormat int32
	stride      [4]int32
	data        [4]*byte
	width       int32
	height      int32
	timestamp   int64
	psnr        [3]bool
	_           [5]byte
}

type layerBSInfo struct {
	temporalID  uint8
	spatialID   uint8
	qualityID   uint8
	frameType   int32
	layerType   uint8
	subSeqID    int32
	nalCount    int32
	nalLengths  *int32
	bsBuf       *byte
	psnr        [3]float32
	_           [4]byte
}

type frameBSInfo struct {
	layerNum  int32
	layers    [maxLayers]layerBSInfo
	frameType int32
	frameSize int32
	timestamp int64
}

type bitrateInfo struct {
	layer   int32
	bitrate int32
}

// ISVCEncoderVtbl, en orden.
type vtable struct {
	initialize, initializeExt, getDefaultParams, uninitialize uintptr
	encodeFrame, encodeParameterSets, forceIntraFrame         uintptr
	setOption, getOption                                     uintptr
}

var (
	loadOnce   sync.Once
	loadErr    error
	fnCreate   uintptr
	fnDestroy  uintptr
	loadedPath string
)

func init() {
	// Si estas cuentas no calzan con el header, cada llamada al encoder escribiría fuera de lugar.
	if unsafe.Sizeof(sourcePicture{}) != 80 || unsafe.Sizeof(layerBSInfo{}) != 56 || unsafe.Sizeof(frameBSInfo{}) != 7192 {
		panic("h264: las estructuras no calzan con codec_app_def.h 2.7.0")
	}
}

// Load abre la biblioteca de openh264 (una sola vez por proceso).
func Load(path string) error {
	loadOnce.Do(func() {
		lib, err := dyn.Open(path)
		if err != nil {
			loadErr = fmt.Errorf("no se pudo abrir %s: %w", path, err)
			return
		}
		if fnCreate, err = lib.Sym("WelsCreateSVCEncoder"); err != nil {
			loadErr = err
			return
		}
		if fnDestroy, err = lib.Sym("WelsDestroySVCEncoder"); err != nil {
			loadErr = err
			return
		}
		loadedPath = path
	})
	return loadErr
}

// Encoder codifica cuadros I420 de un tamaño fijo. No es seguro para usar desde varias goroutines.
type Encoder struct {
	enc     uintptr // ISVCEncoder*
	vt      *vtable
	W, H    int
	pic     *sourcePicture
	info    *frameBSInfo
	yuv     []byte
	Threads int
	out     []byte
}

// New crea un encoder para pantalla, con control de tasa por bitrate y sin saltos internos de cuadros
// (la contrapresión la hace quien llama, antes de codificar).
func New(w, h, bitrate, fps int) (*Encoder, error) {
	if fnCreate == 0 {
		return nil, errors.New("h264: openh264 no está cargado")
	}
	if w%2 != 0 || h%2 != 0 || w < 16 || h < 16 {
		return nil, fmt.Errorf("h264: tamaño inválido %dx%d", w, h)
	}
	var enc uintptr
	if r := dyn.Call(fnCreate, uintptr(unsafe.Pointer(&enc))); int32(r) != 0 || enc == 0 {
		return nil, fmt.Errorf("h264: WelsCreateSVCEncoder falló (%d)", int32(r))
	}
	e := &Encoder{enc: enc, W: w, H: h}
	e.vt = (*vtable)(unsafe.Pointer(*(*uintptr)(unsafe.Pointer(enc)))) //nolint:govet // memoria de C, no del GC

	quiet := int32(0)
	dyn.Call(e.vt.setOption, enc, optTraceLevel, uintptr(unsafe.Pointer(&quiet)))

	threads := min(max(runtime.NumCPU()/2, 1), 4)
	if h < 720 {
		threads = 1
	}
	e.Threads = threads

	p := make([]byte, encParamExtSize)
	pp := uintptr(unsafe.Pointer(&p[0]))
	dyn.Call(e.vt.getDefaultParams, enc, pp)
	put32 := func(off int, v int32) { *(*int32)(unsafe.Pointer(&p[off])) = v }
	putF := func(off int, v float32) { *(*float32)(unsafe.Pointer(&p[off])) = v }
	put32(offUsageType, usageScreenRealTime)
	put32(offPicWidth, int32(w))
	put32(offPicHeight, int32(h))
	put32(offTargetBitrate, int32(bitrate))
	put32(offRCMode, rcBitrateMode)
	putF(offMaxFrameRate, float32(fps))
	put32(offSpatialLayerNum, 1)
	put32(offLayerWidth, int32(w))
	put32(offLayerHeight, int32(h))
	putF(offLayerFrameRate, float32(fps))
	put32(offLayerBitrate, int32(bitrate))
	put32(offIntraPeriod, 0) // sin keyframes periódicos: solo al empezar y cuando el teléfono los pide
	put32(offSpsPpsIDStrategy, spsPpsIDConstant)
	p[offEnableFrameSkip] = 0
	put32(offMultipleThreadIdc, int32(threads))
	if threads > 1 {
		// Un slice por hilo: es lo que permite codificar en paralelo.
		put32(offLayerSliceMode, sliceModeFixedNum)
		put32(offLayerSliceNum, int32(threads))
	}
	if r := dyn.Call(e.vt.initializeExt, enc, pp); int32(r) != 0 {
		dyn.Call(fnDestroy, enc)
		return nil, fmt.Errorf("h264: InitializeExt %dx%d falló (%d)", w, h, int32(r))
	}
	runtime.KeepAlive(p)

	cw, ch := w/2, h/2
	e.yuv = make([]byte, w*h+2*cw*ch)
	e.pic = &sourcePicture{colorFormat: videoFormatI420, width: int32(w), height: int32(h)}
	e.pic.stride[0], e.pic.stride[1], e.pic.stride[2] = int32(w), int32(cw), int32(cw)
	e.pic.data[0] = &e.yuv[0]
	e.pic.data[1] = &e.yuv[w*h]
	e.pic.data[2] = &e.yuv[w*h+cw*ch]
	e.info = &frameBSInfo{}
	return e, nil
}

// Planes devuelve los planos I420 donde escribir el próximo cuadro (Y de W×H, U y V de W/2×H/2).
func (e *Encoder) Planes() (y, u, v []byte) {
	n := e.W * e.H
	c := n / 4
	return e.yuv[:n], e.yuv[n : n+c], e.yuv[n+c : n+2*c]
}

// Encode codifica el cuadro que está en Planes. Devuelve el access unit en Annex B (con SPS/PPS si es keyframe),
// o nil si el encoder decidió saltarlo. El slice devuelto se reutiliza en la próxima llamada.
func (e *Encoder) Encode(tsMs int64, forceKey bool) (au []byte, key bool, err error) {
	if forceKey {
		dyn.Call(e.vt.forceIntraFrame, e.enc, 1)
	}
	e.pic.timestamp = tsMs
	r := dyn.Call(e.vt.encodeFrame, e.enc, uintptr(unsafe.Pointer(e.pic)), uintptr(unsafe.Pointer(e.info)))
	runtime.KeepAlive(e.yuv)
	if int32(r) != 0 {
		return nil, false, fmt.Errorf("h264: EncodeFrame falló (%d)", int32(r))
	}
	if e.info.frameType == frameTypeSkip || e.info.frameSize == 0 {
		return nil, false, nil
	}
	e.out = e.out[:0]
	for i := 0; i < int(e.info.layerNum) && i < maxLayers; i++ {
		l := &e.info.layers[i]
		lens := unsafe.Slice(l.nalLengths, int(l.nalCount))
		size := 0
		for _, n := range lens {
			size += int(n)
		}
		e.out = append(e.out, unsafe.Slice(l.bsBuf, size)...)
	}
	key = e.info.frameType == frameTypeIDR || e.info.frameType == frameTypeI
	return e.out, key, nil
}

// SetBitrate cambia el objetivo del control de tasa (bits por segundo).
func (e *Encoder) SetBitrate(bps int) {
	b := &bitrateInfo{layer: spatialLayerAll, bitrate: int32(bps)}
	dyn.Call(e.vt.setOption, e.enc, optBitrate, uintptr(unsafe.Pointer(b)))
	runtime.KeepAlive(b)
}

// Close libera el encoder.
func (e *Encoder) Close() {
	if e.enc == 0 {
		return
	}
	dyn.Call(e.vt.uninitialize, e.enc)
	dyn.Call(fnDestroy, e.enc)
	e.enc = 0
}
