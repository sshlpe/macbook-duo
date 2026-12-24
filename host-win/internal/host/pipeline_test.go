package host

import (
	"os"
	"testing"
	"time"

	"github.com/sshlpe/macbook-duo/host-win/internal/h264"
	"github.com/sshlpe/macbook-duo/host-win/internal/platform"
)

// stuckSink: la red atascada, el canal nunca tiene lugar.
type stuckSink struct{}

func (stuckSink) Ready() bool                      { return false }
func (stuckSink) Send([]byte, bool, time.Duration) {}
func (stuckSink) Bitrate() int                     { return 5_000_000 }
func (stuckSink) Name() string                     { return "atascado" }

// Las estadísticas son el latido que mira el teléfono: tienen que salir aunque no se pueda mandar ni un cuadro.
func TestStatsKeepComingWhenNetworkIsStuck(t *testing.T) {
	const lib = "/opt/homebrew/lib/libopenh264.dylib"
	if _, err := os.Stat(lib); err != nil {
		t.Skip("sin openh264")
	}
	if err := h264.Load(lib); err != nil {
		t.Fatal(err)
	}
	got := make(chan PipelineStats, 16)
	p := NewPipeline(PipelineConfig{Display: platform.Displays()[0], MaxW: 800, MaxH: 600, FPS: 60}, nil,
		func(st PipelineStats) { got <- st })
	defer p.Stop()
	p.SetSink(stuckSink{})
	for i := range 3 {
		select {
		case st := <-got:
			if st.EncodedFPS != 0 {
				t.Fatalf("se codificó con el canal lleno: %+v", st)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("sin estadísticas tras %d: el teléfono daría la conexión por muerta", i)
		}
	}
}

func TestCleanLog(t *testing.T) {
	if got := cleanLog("a\nb\x1b[31mñ"); got != "ab[31mñ" {
		t.Fatalf("cleanLog = %q", got)
	}
}
