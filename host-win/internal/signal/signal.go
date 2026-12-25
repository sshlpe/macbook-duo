// Package signal: WebSocket firmado hacia el Room del PC en el Worker (protocolo.md §1). Reconecta solo,
// con espera creciente hasta 30 s.
package signal

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/sshlpe/macbook-duo/host-win/internal/dcrypto"
	"github.com/sshlpe/macbook-duo/host-win/internal/logx"
	"github.com/sshlpe/macbook-duo/host-win/internal/proto"
	"github.com/sshlpe/macbook-duo/host-win/internal/store"
)

// signedQuery: la URL lleva la firma de la conexión; en el registro no hace falta.
var signedQuery = regexp.MustCompile(`\?[^"\s]*`)

// Client mantiene la conexión. OnMessage y OnConnected se llaman desde la goroutine de lectura.
type Client struct {
	Server      *url.URL
	Identity    store.Identity
	Invite      string // código de invitación: el Worker lo pide solo la primera vez que el PC se registra
	OnMessage   func(proto.Message)
	OnConnected func(bool)

	mu     sync.Mutex
	conn   *websocket.Conn
	cancel context.CancelFunc
}

// Start conecta en segundo plano hasta Stop.
func (c *Client) Start() {
	ctx, cancel := context.WithCancel(context.Background())
	c.cancel = cancel
	go c.loop(ctx)
}

// Stop cierra la conexión y no reconecta.
func (c *Client) Stop() {
	if c.cancel != nil {
		c.cancel()
	}
}

// Send envía un mensaje si hay conexión.
func (c *Client) Send(m proto.Message) {
	c.mu.Lock()
	conn := c.conn
	c.mu.Unlock()
	if conn == nil {
		return
	}
	b, err := json.Marshal(m)
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := conn.Write(ctx, websocket.MessageText, b); err != nil {
		logx.Printf("señalización: error al enviar: %v", err)
	}
}

func (c *Client) url() string {
	u := *c.Server
	if u.Scheme == "http" {
		u.Scheme = "ws"
	} else {
		u.Scheme = "wss"
	}
	u.Path = "/signal"
	ts := time.Now().Unix()
	q := url.Values{}
	q.Set("role", "host")
	q.Set("mac", c.Identity.MacID)
	q.Set("ts", strconv.FormatInt(ts, 10))
	q.Set("sig", dcrypto.SignalSignature(c.Identity.SignalKey(), c.Identity.MacID, "host", ts))
	u.RawQuery = q.Encode()
	return u.String()
}

func (c *Client) loop(ctx context.Context) {
	backoff := time.Second
	for ctx.Err() == nil {
		h := http.Header{}
		// TOFU: el Durable Object aprende signalKey en el primer registro y después solo la compara.
		h.Set("X-Duo-Signal-Key", dcrypto.B64URL(c.Identity.SignalKey()))
		if c.Invite != "" {
			h.Set("X-Duo-Invite", c.Invite)
		}
		dctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		conn, resp, err := websocket.Dial(dctx, c.url(), &websocket.DialOptions{HTTPHeader: h})
		cancel()
		if err != nil {
			status := ""
			if resp != nil {
				status = " (HTTP " + strconv.Itoa(resp.StatusCode) + ")"
				if resp.StatusCode == http.StatusForbidden {
					status += ": el servidor pide un código de invitación válido (menú → Cambiar servidor…)"
				}
			}
			logx.Printf("señalización: no conecta%s: %s; reintento en %v", status, signedQuery.ReplaceAllString(err.Error(), "?…"), backoff)
			select {
			case <-ctx.Done():
				return
			case <-time.After(backoff):
			}
			backoff = min(backoff*2, 30*time.Second)
			continue
		}
		conn.SetReadLimit(1 << 20)
		logx.Printf("señalización conectada")
		backoff = time.Second
		c.mu.Lock()
		c.conn = conn
		c.mu.Unlock()
		if c.OnConnected != nil {
			c.OnConnected(true)
		}
		c.read(ctx, conn)
		c.mu.Lock()
		c.conn = nil
		c.mu.Unlock()
		if c.OnConnected != nil {
			c.OnConnected(false)
		}
		conn.CloseNow()
		if ctx.Err() != nil {
			return
		}
		logx.Printf("señalización cerrada; reintento en %v", backoff)
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
	}
}

func (c *Client) read(ctx context.Context, conn *websocket.Conn) {
	rctx, cancel := context.WithCancel(ctx)
	defer cancel()
	// Heartbeat: si el ping no vuelve, la conexión está muerta aunque TCP no lo sepa todavía.
	go func() {
		t := time.NewTicker(20 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-rctx.Done():
				return
			case <-t.C:
				pctx, pcancel := context.WithTimeout(rctx, 10*time.Second)
				err := conn.Ping(pctx)
				pcancel()
				if err != nil && rctx.Err() == nil {
					logx.Printf("señalización: sin respuesta al ping")
					conn.CloseNow()
					return
				}
			}
		}
	}()
	for {
		typ, data, err := conn.Read(rctx)
		if err != nil {
			if ctx.Err() == nil {
				logx.Printf("señalización: %v", err)
			}
			return
		}
		if typ != websocket.MessageText {
			continue
		}
		m, err := proto.DecodeSignal(data)
		if err != nil || m == nil {
			continue
		}
		if c.OnMessage != nil {
			c.OnMessage(m)
		}
	}
}
