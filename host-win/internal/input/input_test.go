package input

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sshlpe/macbook-duo/host-win/internal/proto"
)

type fake struct {
	log    []string
	cx, cy int
}

func (f *fake) MoveTo(x, y int) {
	f.cx, f.cy = x, y
	f.log = append(f.log, fmt.Sprintf("move %d,%d", x, y))
}
func (f *fake) Button(b proto.ButtonB, d bool) { f.log = append(f.log, fmt.Sprintf("btn %s %v", b, d)) }
func (f *fake) Wheel(v, h int)                 { f.log = append(f.log, fmt.Sprintf("wheel %d %d", v, h)) }
func (f *fake) Key(k Key, d bool) {
	f.log = append(f.log, fmt.Sprintf("key %x%s %v", k.Scan, map[bool]string{true: "e"}[k.Ext], d))
}
func (f *fake) Unicode(u []uint16)          { f.log = append(f.log, fmt.Sprintf("uni %d", len(u))) }
func (f *fake) SecureAttention()            { f.log = append(f.log, "sas") }
func (f *fake) LockWorkstation()            { f.log = append(f.log, "lock") }
func (f *fake) CursorPos() (int, int, bool) { return f.cx, f.cy, true }
func (f *fake) take() string                { s := strings.Join(f.log, "; "); f.log = nil; return s }

func TestCopyIsCtrlC(t *testing.T) {
	f := &fake{}
	in := New(f, Rect{0, 0, 1920, 1080}, 1)
	in.Handle(proto.Shortcut{Keys: []string{"meta", "KeyC"}})
	if got := f.take(); got != "key 1d true; key 2e true; key 2e false; key 1d false" {
		t.Fatal(got)
	}
}

func TestAppSwitchIsAltTab(t *testing.T) {
	f := &fake{}
	in := New(f, Rect{0, 0, 1920, 1080}, 1)
	in.Handle(proto.Shortcut{Keys: []string{"meta", "Tab"}})
	if got := f.take(); got != "key 38 true; key f true; key f false; key 38 false" {
		t.Fatal(got)
	}
	in.Handle(proto.Shortcut{Keys: []string{"ctrl", "meta", "KeyQ"}})
	if got := f.take(); got != "lock" {
		t.Fatal(got)
	}
}

func TestHeldModifierAndRelease(t *testing.T) {
	f := &fake{}
	in := New(f, Rect{0, 0, 100, 100}, 1)
	in.Handle(proto.Key{Code: "MetaLeft", Down: true})
	in.Handle(proto.Key{Code: "KeyZ", Down: true, Mods: []proto.KeyMods{"meta"}})
	f.take()
	in.Handle(proto.ReleaseAll{})
	got := f.take()
	if !strings.Contains(got, "key 2c false") || !strings.Contains(got, "key 1d false") {
		t.Fatal(got)
	}
}

func TestMoveScaleClampAndScroll(t *testing.T) {
	f := &fake{cx: 10, cy: 10}
	in := New(f, Rect{100, 0, 200, 100}, 1.5)
	if got := f.take(); got != "" {
		t.Fatal(got)
	}
	in.Handle(proto.Move{Dx: 10, Dy: 0}) // empieza en el borde del área: x=100 → +15
	if got := f.take(); got != "move 115,10" {
		t.Fatal(got)
	}
	in.Handle(proto.MoveTo{X: 2, Y: 0.5})
	if got := f.take(); got != "move 299,50" {
		t.Fatal(got)
	}
	in.Handle(proto.Scroll{Dx: 0, Dy: -10, Phase: proto.ScrollPhaseChanged})
	if got := f.take(); got != "wheel -22 0" {
		t.Fatal(got)
	}
	in.Handle(proto.Button{B: proto.ButtonBLeft, Down: false, Clicks: 1}) // up sin down: nada
	if got := f.take(); got != "" {
		t.Fatal(got)
	}
}

func TestTextEmojiAndEnter(t *testing.T) {
	f := &fake{}
	in := New(f, Rect{0, 0, 100, 100}, 1)
	enter := proto.TextInsertThenEnter
	in.Handle(proto.TextInsert{Text: "ñ🙂\nb", Then: &enter})
	if got := f.take(); got != "uni 3; key 1c true; key 1c false; uni 1; key 1c true; key 1c false" {
		t.Fatal(got)
	}
}

// Ctrl+Alt+Supr no se puede inyectar: lo pide aparte, una sola vez, y sin dejar teclas apretadas.
func TestSecureAttention(t *testing.T) {
	raw := true
	f := &fake{}
	in := New(f, Rect{0, 0, 100, 100}, 1)
	in.Handle(proto.Shortcut{Keys: []string{"ctrl", "alt", "Delete"}, Raw: &raw})
	if got := f.take(); got != "sas" {
		t.Fatal(got)
	}
	in.Handle(proto.Shortcut{Keys: []string{"ctrl", "Delete"}, Raw: &raw})
	if got := f.take(); strings.Contains(got, "sas") {
		t.Fatal(got)
	}
}

// Teclado de Windows (raw): nada se traduce como atajo de Mac.
func TestRawWindowsKeyboard(t *testing.T) {
	raw := true
	for _, c := range []struct {
		name string
		msgs []proto.Message
		want string
	}{
		{"Ctrl+← salta una palabra", []proto.Message{proto.Shortcut{Keys: []string{"ctrl", "ArrowLeft"}, Raw: &raw}},
			"key 1d true; key 4be true; key 4be false; key 1d false"},
		{"Win+E", []proto.Message{proto.Shortcut{Keys: []string{"meta", "KeyE"}, Raw: &raw}},
			"key 5be true; key 12 true; key 12 false; key 5be false"},
		{"Win sola abre Inicio", []proto.Message{proto.Shortcut{Keys: []string{"MetaLeft"}, Raw: &raw}},
			"key 5be true; key 5be false"},
		{"Win+L bloquea", []proto.Message{proto.Shortcut{Keys: []string{"meta", "KeyL"}, Raw: &raw}}, "lock"},
		{"Win mantenida y soltada por release.all", []proto.Message{
			proto.Key{Code: "MetaLeft", Down: true, Raw: &raw}, proto.ReleaseAll{}},
			"key 5be true; key 5be false"},
		{"Alt+Tab", []proto.Message{
			proto.Key{Code: "Tab", Down: true, Mods: []proto.KeyMods{"alt"}, Raw: &raw},
			proto.Key{Code: "Tab", Down: false, Mods: []proto.KeyMods{"alt"}, Raw: &raw}},
			"key 38 true; key f true; key f false; key 38 false"},
		{"sin raw, ⌃← sigue siendo de Mac", []proto.Message{proto.Shortcut{Keys: []string{"ctrl", "ArrowLeft"}}},
			"key 5be true; key 1d true; key 4be true; key 4be false; key 1d false; key 5be false"},
	} {
		f := &fake{}
		in := New(f, Rect{0, 0, 100, 100}, 1)
		for _, m := range c.msgs {
			in.Handle(m)
		}
		if got := f.take(); got != c.want {
			t.Errorf("%s: %s", c.name, got)
		}
	}
}
