// Package dyn carga bibliotecas nativas en tiempo de ejecución y llama a sus funciones sin cgo.
// En Windows usa LoadLibrary/SyscallN; en macOS (solo para desarrollo y pruebas) usa purego.
// Así el .exe se compila desde el Mac con GOOS=windows y sin toolchain de C.
package dyn

// Lib es una biblioteca abierta.
type Lib struct{ handle uintptr }

// Sym devuelve la dirección de un símbolo exportado.
func (l Lib) Sym(name string) (uintptr, error) { return sym(l.handle, name) }

// Open abre la biblioteca de la ruta dada.
func Open(path string) (Lib, error) {
	h, err := open(path)
	return Lib{h}, err
}

// Call llama a un puntero a función con la convención de C de la plataforma (argumentos enteros o punteros).
//
// uintptrescapes: los punteros convertidos a uintptr en la llamada se mueven al heap y siguen vivos durante
// ella. Sin esto, un &variable local podía apuntar a la pila vieja si Go la movía (el encoder fallaba al azar).
//
//go:uintptrescapes
func Call(fn uintptr, args ...uintptr) uintptr { return call(fn, args...) }
