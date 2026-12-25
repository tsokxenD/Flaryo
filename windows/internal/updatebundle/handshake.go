package updatebundle

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"io"
)

const HandshakeReady = "flaryo-ready-v2:"
const HandshakeCommit = "flaryo-commit-v2:"

// A fresh 256-bit token binds the inherited, private pipe exchange to a single
// update. The pipe handles are passed directly by CreateProcess, never put in
// a shared rendezvous file. Neither frame grants elevated privileges.
func HandshakeToken() (string, error) {
	b := make([]byte, 32)
	if _, e := rand.Read(b); e != nil {
		return "", e
	}
	return hex.EncodeToString(b), nil
}

func frame(prefix, token string) ([]byte, error) {
	if (prefix != HandshakeReady && prefix != HandshakeCommit) || !ValidDigest(token) {
		return nil, errors.New("Некорректный обмен подтверждениями обновления")
	}
	return []byte(prefix + token + "\n"), nil
}

func SendHandshake(w io.Writer, prefix, token string) error {
	b, e := frame(prefix, token)
	if e != nil {
		return e
	}
	n, e := w.Write(b)
	if e == nil && n != len(b) {
		e = io.ErrShortWrite
	}
	return e
}

func ReceiveHandshake(r io.Reader, prefix, token string) error {
	want, e := frame(prefix, token)
	if e != nil {
		return e
	}
	got := make([]byte, len(want))
	if _, e = io.ReadFull(r, got); e != nil {
		return e
	}
	if subtle.ConstantTimeCompare(want, got) != 1 {
		return errors.New("Подтверждение модуля обновления не совпало")
	}
	return nil
}
