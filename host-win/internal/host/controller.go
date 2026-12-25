package host

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"image/jpeg"
	"net/url"
	"reflect"
	"time"

	"github.com/pion/webrtc/v4"

	"github.com/sshlpe/macbook-duo/host-win/internal/logx"
	"github.com/sshlpe/macbook-duo/host-win/internal/platform"
	"github.com/sshlpe/macbook-duo/host-win/internal/proto"
	"github.com/sshlpe/macbook-duo/host-win/internal/signal"
	"github.com/sshlpe/macbook-duo/host-win/internal/store"
)

// Status: lo que muestra el ícono de la bandeja.
type Status struct {
	Online bool   // conectado al Worker
	Device string // teléfono conectado y autenticado ("" si no hay)
	// DeviceID del conectado: dos teléfonos pueden llamarse igual.
	DeviceID string
}

// signaler: la conexión con el Worker (en las pruebas, una falsa que conecta directo con el viewer).
type signaler interface {
	Send(proto.Message)
	Stop()
}

// Controller orquesta señalización, sesión, pipeline y pairing. Todo su estado vive en el loop.
type Controller struct {
	Loop     *Loop
	Server   *url.URL
	Store    *store.Store
	HostName string
	// Version de la app (main.version): va en pair.ok para que el teléfono compare con su revisión del protocolo.
	Version string
	// Updater: el actualizador, para host.update desde el teléfono. nil: no se puede actualizar a distancia.
	Updater  HostUpdater
	OnStatus func(Status) // en el loop

	clipboard platform.Clipboard
	sig       signaler
	session   *Session
	pipeline  *Pipeline
	displays  []platform.Display
	target    *int           // el monitor que eligió el teléfono (nil: el principal)
	cfg       PipelineConfig // lo último que se le pidió al pipeline
	thumbing  bool           // hay miniaturas en camino
	ice       []webrtc.ICEServer
	code      *store.PairingCode
	page      *pairingPage
	status    Status
	lastLog   time.Time
}

// NewController prepara el controlador; Start lo conecta.
func NewController(server *url.URL, st *store.Store) *Controller {
	return &Controller{Loop: NewLoop(), Server: server, Store: st, HostName: platform.HostName(), clipboard: platform.NewClipboard()}
}

// Start conecta la señalización. El loop tiene que estar corriendo (go c.Loop.Run()).
func (c *Controller) Start() {
	sc := &signal.Client{
		Server:   c.Server,
		Identity: c.Store.Identity(),
		Invite:   c.Store.Invite(),
		OnMessage: func(m proto.Message) {
			c.Loop.Post(func() { c.onSignal(m) })
		},
		OnConnected: func(on bool) {
			c.Loop.Post(func() { c.status.Online = on; c.publish() })
		},
	}
	c.sig = sc
	sc.Start()
	logx.Printf("host listo: %s, sala %.8s…, servidor %s", c.HostName, c.Store.Identity().MacID, c.Server)
}

// Stop desconecta todo (al salir).
func (c *Controller) Stop() {
	done := make(chan struct{})
	c.Loop.Post(func() {
		if c.session != nil {
			c.session.Close("el host se cerró")
		}
		c.stopPipeline()
		if c.sig != nil {
			c.sig.Stop()
		}
		close(done)
	})
	select {
	case <-done:
	case <-time.After(3 * time.Second):
	}
}

// Disconnect corta la sesión actual.
func (c *Controller) Disconnect() {
	c.Loop.Post(func() {
		if c.session != nil {
			c.sig.Send(proto.Bye{Reason: "desconectado desde el PC"})
			c.session.Close("desconectado desde el PC")
		}
	})
}

// ForgetDevices revoca todos los teléfonos emparejados (y corta la sesión).
func (c *Controller) ForgetDevices() {
	c.Loop.Post(func() {
		for _, d := range c.Store.Devices() {
			_ = c.Store.Revoke(d.DeviceID)
		}
		if c.session != nil {
			c.session.Close("dispositivos olvidados")
		}
		logx.Printf("dispositivos olvidados")
		c.publish()
	})
}

// ForgetDevice revoca un solo teléfono. La sesión se corta solo si es la suya.
func (c *Controller) ForgetDevice(id string) {
	c.Loop.Post(func() {
		if err := c.Store.Revoke(id); err != nil {
			logx.Printf("olvidar dispositivo: %v", err)
		}
		if c.session != nil && c.session.deviceID == id {
			c.session.Close("dispositivo olvidado")
		}
		logx.Printf("dispositivo olvidado")
		c.publish()
	})
}

// StartPairing genera un código nuevo y abre la ventana con el QR.
func (c *Controller) StartPairing() {
	c.Loop.Post(func() {
		link, err := c.newCode()
		if err != nil {
			logx.Printf("pairing: %v", err)
			return
		}
		if c.page == nil {
			c.page = &pairingPage{Renew: c.renewCode}
		}
		u, err := c.page.Show(link, c.code)
		if err != nil {
			logx.Printf("pairing: %v", err)
			return
		}
		if err := platform.OpenWindow(u); err != nil {
			logx.Printf("pairing: no se pudo abrir la ventana: %v (abre a mano %s)", err, u)
		}
	})
}

// newCode reemplaza el código de emparejamiento y devuelve su enlace. En el loop.
func (c *Controller) newCode() (string, error) {
	code := store.NewPairingCode()
	link, err := PairLink(c.Server, c.Store.Identity(), code.Code, c.HostName)
	if err != nil {
		return "", err
	}
	c.code = code
	logx.Printf("pairing: código nuevo, vence en %d s", proto.PairCodeTtlS)
	return link, nil
}

// renewCode: el botón de la ventana del QR. Se llama desde el servidor HTTP, fuera del loop.
func (c *Controller) renewCode() (string, *store.PairingCode, error) {
	type result struct {
		link string
		code *store.PairingCode
		err  error
	}
	ch := make(chan result, 1)
	c.Loop.Post(func() {
		link, err := c.newCode()
		ch <- result{link, c.code, err}
	})
	select {
	case r := <-ch:
		return r.link, r.code, r.err
	case <-time.After(5 * time.Second):
		return "", nil, errors.New("Tinybook no responde")
	}
}

func (c *Controller) publish() {
	if c.OnStatus != nil {
		c.OnStatus(c.status)
	}
}

func (c *Controller) onSignal(m proto.Message) {
	switch m := m.(type) {
	case proto.Turn:
		c.ice = nil
		for _, s := range m.IceServers {
			srv := webrtc.ICEServer{URLs: s.Urls}
			if s.Username != nil {
				srv.Username = *s.Username
			}
			if s.Credential != nil {
				srv.Credential = *s.Credential
			}
			c.ice = append(c.ice, srv)
		}
		if !m.Relay {
			reason := ""
			if m.Reason != nil {
				reason = *m.Reason
			}
			logx.Printf("sin relevo TURN para esta conexión (%s)", reason)
		}
	case proto.Join:
		if c.session != nil {
			c.session.Close("reemplazada por una conexión nueva")
		}
		logx.Printf("el teléfono pide conectarse")
		c.newSession()
	case proto.Sdp, proto.Ice:
		if c.session != nil {
			c.session.HandleSignal(m)
		}
	case proto.Bye:
		if c.session != nil && c.session.State != StateClosed {
			c.session.Close("el teléfono se desconectó: " + m.Reason)
		}
	}
}

func (c *Controller) newSession() {
	var s *Session
	s = NewSession(SessionDeps{
		Loop:       c.Loop,
		Store:      c.Store,
		HostName:   c.HostName,
		Host:       c.hostInfo(),
		ICEServers: c.ice,
		Clipboard:  c.clipboard,
		PairingCode: func() *store.PairingCode {
			if c.code != nil && c.code.Valid() {
				return c.code
			}
			return nil
		},
		SendSignal: func(m proto.Message) { c.sig.Send(m) },
		OnState: func(ss *Session) {
			if ss != c.session {
				return
			}
			switch ss.State {
			case StateClosed:
				c.stopPipeline()
				platform.KeepAwake(false)
				c.status.Device, c.status.DeviceID = "", ""
			case StateAuthenticated:
				c.status.Device, c.status.DeviceID = ss.DeviceName, ss.deviceID
				if c.page != nil {
					c.page.Done(ss.DeviceName)
				}
			}
			c.publish()
		},
		OnAuthenticated:  c.onAuthenticated,
		OnDisplayRequest: c.onDisplayRequest,
		OnThumbsRequest:  c.onThumbsRequest,
		OnHostUpdate: func(action proto.HostUpdateAction, device string) {
			if s != c.session {
				return
			}
			report := func(st proto.HostUpdateState) {
				c.Loop.Post(func() {
					if c.session == s && s.Authenticated() {
						s.SendControl(st)
					}
				})
			}
			if c.Updater == nil {
				msg := "esta copia no se puede actualizar a distancia"
				report(proto.HostUpdateState{State: proto.HostUpdateStateStateUnsupported, Message: &msg})
				return
			}
			go c.Updater.Remote(action, device, report)
		},
		OnTransport: func(direct bool, mbps float64) {
			if c.pipeline == nil || c.session == nil {
				return
			}
			ss := c.session
			if direct {
				c.pipeline.SetSink(NewDirectSink(ss.Video, mbps, ss.RelayCap))
			} else {
				logx.Printf("video por la pista de WebRTC")
				c.pipeline.SetSink(NewTrackSink(ss.Track, ss.RelayCap))
			}
		},
		OnKeyframe: func() {
			if c.pipeline != nil {
				c.pipeline.RequestKeyframe()
			}
		},
	})
	c.session = s
}

func (c *Controller) onAuthenticated(s *Session, hello proto.Hello) {
	platform.KeepAwake(true)
	platform.Notify("Tinybook", s.DeviceName+" se conectó")
	c.displays, c.target = platform.Displays(), nil
	c.sendDisplays()
	// También sin monitores: el pipeline manda el latido con el motivo, y toma la pantalla cuando aparezca.
	c.cfg = PipelineConfig{Display: c.pick(), MaxW: s.ViewportW, MaxH: s.ViewportH, FPS: 60}
	c.pipeline = NewPipeline(c.cfg,
		func(cfg PipelineConfig, w, h int) { c.Loop.Post(func() { c.onSize(s, cfg, w, h) }) },
		func(st PipelineStats) { c.Loop.Post(func() { c.onStats(s, st) }) })
	c.pipeline.SetSink(NewTrackSink(s.Track, s.RelayCap)) // hasta que el teléfono pida el video directo
	// Monitores que se conectan, se desconectan o cambian de tamaño durante la sesión. Abrir o cerrar Escritorio
	// remoto también cambia el monitor: el video tiene que seguir al nuevo.
	var watch func()
	watch = func() {
		if s.State == StateClosed || s != c.session {
			return
		}
		if d := platform.Displays(); !reflect.DeepEqual(d, c.displays) {
			c.displays = d
			c.sendDisplays()
			if next := c.pick(); next != c.cfg.Display && c.pipeline != nil {
				logx.Printf("cambió la pantalla: %s → %s %dx%d", c.cfg.Display.Name, next.Name, next.Bounds.W, next.Bounds.H)
				c.cfg.Display = next
				c.pipeline.Configure(c.cfg)
			}
		}
		c.Loop.After(time.Second, watch)
	}
	c.Loop.After(time.Second, watch)
}

// pick: el monitor que eligió el teléfono si sigue conectado; si no, el principal.
func (c *Controller) pick() platform.Display {
	if c.target != nil {
		for _, d := range c.displays {
			if d.ID == *c.target {
				return d
			}
		}
	}
	if len(c.displays) > 0 {
		return c.displays[0]
	}
	return platform.Display{Name: "(ningún monitor)", Scale: 1}
}

func (c *Controller) sendDisplays() {
	if c.session == nil {
		return
	}
	list := make([]proto.MacDisplay, 0, len(c.displays))
	// Lugar en el escritorio: todo con la escala del principal. Con la de cada uno, monitores de distinta escala
	// quedarían encimados o separados.
	unit := 1.0
	if len(c.displays) > 0 {
		unit = c.displays[0].Scale
	}
	for _, d := range c.displays {
		b := d.Bounds
		list = append(list, proto.MacDisplay{ID: d.ID, Name: d.Name, Main: d.Primary, Builtin: false,
			Pt:    proto.Size{W: float64(d.Bounds.W) / d.Scale, H: float64(d.Bounds.H) / d.Scale},
			Frame: &proto.Rect{X: float64(b.X) / unit, Y: float64(b.Y) / unit, W: float64(b.W) / unit, H: float64(b.H) / unit}})
	}
	c.session.SendControl(proto.DisplayList{Displays: list})
}

// onThumbsRequest: el teléfono abrió el selector de pantallas. Un mensaje por monitor (la PWA los va juntando):
// con varios monitores, uno solo podría pasar los 64 KB que admite el canal.
func (c *Controller) onThumbsRequest() {
	s, displays := c.session, c.displays
	if s == nil || c.thumbing {
		return
	}
	c.thumbing = true
	go func() { // capturar y comprimir, fuera del loop
		defer c.Loop.Post(func() { c.thumbing = false })
		for _, d := range displays {
			t, err := thumbnail(d)
			if err != nil {
				logx.Printf("miniatura de %s: %v", d.Name, err)
				continue
			}
			c.Loop.Post(func() {
				if s == c.session && s.Authenticated() {
					s.SendControl(proto.DisplayThumbs{Thumbs: []proto.DisplayThumb{t}})
				}
			})
		}
	}()
}

func thumbnail(d platform.Display) (proto.DisplayThumb, error) {
	img, err := platform.Thumbnail(d, 360)
	if err != nil {
		return proto.DisplayThumb{}, err
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 60}); err != nil {
		return proto.DisplayThumb{}, err
	}
	r := img.Bounds()
	return proto.DisplayThumb{ID: d.ID, Jpeg: base64.StdEncoding.EncodeToString(buf.Bytes()), W: r.Dx(), H: r.Dy()}, nil
}

// onDisplayRequest: en Windows no hay pantalla virtual (haría falta un driver); "A la medida" transmite el
// monitor principal escalado a los píxeles del teléfono, y el selector elige otro monitor.
func (c *Controller) onDisplayRequest(m proto.DisplayRequest) {
	if c.pipeline == nil {
		return
	}
	c.target = m.Target
	d := c.pick()
	fps := m.Fps
	if fps <= 0 {
		fps = 60
	}
	logx.Printf("pantalla pedida: %s %.0f×%.0f px → %s", m.Mode, m.Px.W, m.Px.H, d.Name)
	c.cfg = PipelineConfig{Display: d, MaxW: int(m.Px.W), MaxH: int(m.Px.H), FPS: fps}
	c.pipeline.Configure(c.cfg)
}

func (c *Controller) onSize(s *Session, cfg PipelineConfig, w, h int) {
	if s != c.session || !s.Authenticated() {
		return
	}
	d := cfg.Display
	s.Retarget(d)
	s.SendControl(proto.DisplayState{Mode: proto.DisplayStateModeMirror, Px: proto.Size{W: float64(w), H: float64(h)},
		Pt: proto.Size{W: float64(d.Bounds.W) / d.Scale, H: float64(d.Bounds.H) / d.Scale}, DisplayID: d.ID})
}

func (c *Controller) onStats(s *Session, st PipelineStats) {
	if s != c.session || !s.Authenticated() {
		return
	}
	limited := "none"
	if st.Waited > 0 {
		limited = "bandwidth"
	}
	var locked *bool
	if platform.AtLogon() {
		yes := true
		locked = &yes
	}
	s.SendControl(proto.Stats{Fps: &st.EncodedFPS, Kbps: &st.Kbps, Encoder: &st.Encoder, EncodeMs: &st.EncodeMs, LimitedBy: &limited,
		Problem: problemOf(st.Problem), Locked: locked})
	// Al log: cada 5 s si hay movimiento, para ver de una mirada dónde se va el tiempo.
	if st.CapturedFPS >= 5 && time.Since(c.lastLog) >= 5*time.Second {
		c.lastLog = time.Now()
		logx.Printf("%s", fmt.Sprintf("cap %.0f fps · tx %.0f fps · encode %.1f ms · %.1f Mbps · %d esperas por red · %s",
			st.CapturedFPS, st.EncodedFPS, st.EncodeMs, st.Kbps/1000, st.Waited, st.Encoder))
	}
}

// problemOf: el error de captura, como lo entiende el teléfono.
func problemOf(err error) *proto.StatsProblem {
	if err == nil {
		return nil
	}
	p := proto.StatsProblemCapture
	switch {
	case errors.Is(err, platform.ErrNoDisplay):
		p = proto.StatsProblemNoDisplay
	case errors.Is(err, platform.ErrBlocked):
		p = proto.StatsProblemBlocked
	}
	return &p
}

func (c *Controller) stopPipeline() {
	if c.pipeline != nil {
		p := c.pipeline
		c.pipeline = nil
		go p.Stop() // espera a la goroutine de captura: fuera del loop
	}
}

// HostUpdater: lo que el controlador necesita del actualizador (cmd/tinybook) para host.update.
type HostUpdater interface {
	// CanUpdate: si esta copia se puede reemplazar sola (va en pair.ok como canUpdate).
	CanUpdate() bool
	// Remote atiende host.update. Corre fuera del loop; report se puede llamar desde cualquier goroutine.
	Remote(action proto.HostUpdateAction, device string, report func(proto.HostUpdateState))
}

func (c *Controller) hostInfo() *proto.HostInfo {
	can := c.Updater != nil && c.Updater.CanUpdate()
	return &proto.HostInfo{Platform: proto.HostInfoPlatformWindows, Version: c.Version, Rev: proto.ProtocolRevision, CanUpdate: &can}
}
