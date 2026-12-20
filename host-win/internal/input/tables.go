package input

// KeyboardEvent.code → scancode (set 1). Las Ext llevan el prefijo E0.
var keyCodes = func() map[string]Key {
	t := map[string]Key{
		"Escape": {0x01, false}, "Minus": {0x0C, false}, "Equal": {0x0D, false}, "Backspace": {0x0E, false},
		"Tab": {0x0F, false}, "BracketLeft": {0x1A, false}, "BracketRight": {0x1B, false}, "Enter": {0x1C, false},
		"Semicolon": {0x27, false}, "Quote": {0x28, false}, "Backquote": {0x29, false}, "Backslash": {0x2B, false},
		"Comma": {0x33, false}, "Period": {0x34, false}, "Slash": {0x35, false}, "Space": {0x39, false},
		"CapsLock": {0x3A, false}, "IntlBackslash": {0x56, false}, "F11": {0x57, false}, "F12": {0x58, false},
		"NumpadEnter": {0x1C, true}, "Home": {0x47, true}, "ArrowUp": {0x48, true}, "PageUp": {0x49, true},
		"ArrowLeft": {0x4B, true}, "ArrowRight": {0x4D, true}, "End": {0x4F, true}, "ArrowDown": {0x50, true},
		"PageDown": {0x51, true}, "Insert": {0x52, true}, "Delete": {0x53, true}, "ContextMenu": {0x5D, true},
		"PrintScreen": {0x37, true},
	}
	letters := map[byte]uint16{
		'Q': 0x10, 'W': 0x11, 'E': 0x12, 'R': 0x13, 'T': 0x14, 'Y': 0x15, 'U': 0x16, 'I': 0x17, 'O': 0x18, 'P': 0x19,
		'A': 0x1E, 'S': 0x1F, 'D': 0x20, 'F': 0x21, 'G': 0x22, 'H': 0x23, 'J': 0x24, 'K': 0x25, 'L': 0x26,
		'Z': 0x2C, 'X': 0x2D, 'C': 0x2E, 'V': 0x2F, 'B': 0x30, 'N': 0x31, 'M': 0x32,
	}
	for c, sc := range letters {
		t["Key"+string(c)] = Key{sc, false}
	}
	for d := 1; d <= 9; d++ {
		t["Digit"+string(rune('0'+d))] = Key{uint16(0x01 + d), false}
	}
	t["Digit0"] = Key{0x0B, false}
	for f := 1; f <= 10; f++ {
		t["F"+itoa(f)] = Key{uint16(0x3A + f), false}
	}
	return t
}()

func itoa(n int) string {
	if n < 10 {
		return string(rune('0' + n))
	}
	return string(rune('0'+n/10)) + string(rune('0'+n%10))
}

// Teclas de modificador del teléfono (KeyboardEvent.code) → modificador del protocolo.
var modifierCodes = map[string]string{
	"MetaLeft": "meta", "MetaRight": "meta", "ShiftLeft": "shift", "ShiftRight": "shift",
	"AltLeft": "alt", "AltRight": "alt", "ControlLeft": "ctrl", "ControlRight": "ctrl", "Fn": "fn",
}

// Modificador de Windows → tecla real.
var modKeys = map[string]Key{
	"ctrl": {0x1D, false}, "shift": {0x2A, false}, "alt": {0x38, false}, "win": {0x5B, true},
}

// Atajos del Mac (como los manda la PWA: web/src/lib/keys.ts) → su equivalente en Windows. La clave es
// "mods ordenados+code"; el valor, los modificadores de Windows y la tecla al final ("lock" = bloquear).
var shortcuts = map[string][]string{
	"meta+shift+Digit5":     {"win", "shift", "KeyS"}, // captura con menú → Recortes
	"meta+shift+Digit4":     {"win", "shift", "KeyS"}, // capturar una zona
	"meta+shift+Digit3":     {"win", "PrintScreen"},   // capturar toda la pantalla (se guarda en Imágenes)
	"meta+Space":            {"win", "KeyS"},          // Spotlight → buscar
	"meta+Tab":              {"alt", "Tab"},           // cambiar de app
	"ctrl+ArrowUp":          {"win", "Tab"},           // Mission Control → Vista de tareas
	"ctrl+ArrowDown":        {"win", "Tab"},           // ventanas de la app → Vista de tareas
	"ctrl+ArrowLeft":        {"win", "ctrl", "ArrowLeft"},
	"ctrl+ArrowRight":       {"win", "ctrl", "ArrowRight"},
	"+F11":                  {"win", "KeyD"}, // mostrar el escritorio
	"meta+KeyQ":             {"alt", "F4"},   // salir de la app
	"meta+KeyH":             {"win", "ArrowDown"},
	"meta+KeyM":             {"win", "ArrowDown"},
	"meta+shift+KeyZ":       {"ctrl", "KeyY"},            // rehacer
	"ctrl+meta+KeyF":        {"F11"},                     // pantalla completa
	"ctrl+meta+Space":       {"win", "Period"},           // emojis
	"alt+meta+Escape":       {"ctrl", "shift", "Escape"}, // forzar salida → Administrador de tareas
	"ctrl+meta+KeyQ":        {"lock"},
	"meta+BracketLeft":      {"alt", "ArrowLeft"},  // atrás
	"meta+BracketRight":     {"alt", "ArrowRight"}, // adelante
	"meta+ArrowLeft":        {"Home"},              // inicio de línea
	"meta+ArrowRight":       {"End"},               // fin de línea
	"meta+ArrowUp":          {"ctrl", "Home"},
	"meta+ArrowDown":        {"ctrl", "End"},
	"alt+Backspace":         {"ctrl", "Backspace"},
	"alt+ArrowLeft":         {"ctrl", "ArrowLeft"},  // palabra anterior
	"alt+ArrowRight":        {"ctrl", "ArrowRight"}, // palabra siguiente
	"alt+shift+ArrowLeft":   {"ctrl", "shift", "ArrowLeft"},
	"alt+shift+ArrowRight":  {"ctrl", "shift", "ArrowRight"},
	"meta+shift+ArrowLeft":  {"shift", "Home"},
	"meta+shift+ArrowRight": {"shift", "End"},
}
