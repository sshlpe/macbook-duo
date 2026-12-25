//go:build !windows

package store

// Fuera de Windows (solo desarrollo) el archivo va en claro, con permisos 0600.
func protect(plain []byte, _ bool) ([]byte, error) { return plain, nil }

func unprotect(enc []byte) ([]byte, error) { return enc, nil }
