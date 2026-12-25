package updatebundle

import (
	"bytes"
	"io"
	"strings"
	"testing"
)

func TestHandshakeRejectsWrongTokenFramesAndPartialWrites(t *testing.T) {
	token, e := HandshakeToken()
	if e != nil || !ValidDigest(token) {
		t.Fatal(e, token)
	}
	next, e := HandshakeToken()
	if e != nil || next == token {
		t.Fatal("non-random token", e)
	}
	for _, p := range []string{HandshakeReady, HandshakeCommit} {
		var b bytes.Buffer
		if SendHandshake(&b, p, token) != nil {
			t.Fatal("frame send")
		}
		good := b.String()
		if ReceiveHandshake(strings.NewReader(good), p, token) != nil {
			t.Fatal("valid frame")
		}
		if ReceiveHandshake(strings.NewReader(good), p, next) == nil {
			t.Fatal("old/wrong nonce")
		}
		if ReceiveHandshake(strings.NewReader(good[:len(good)-1]), p, token) == nil {
			t.Fatal("partial frame")
		}
		if SendHandshake(io.Discard, p, "bad") == nil {
			t.Fatal("bad token")
		}
	}
	var b bytes.Buffer
	_ = SendHandshake(&b, HandshakeReady, token)
	if ReceiveHandshake(&b, HandshakeCommit, token) == nil {
		t.Fatal("wrong direction")
	}
}

func TestHandshakeRequiresBothFrames(t *testing.T) {
	token, e := HandshakeToken()
	if e != nil {
		t.Fatal(e)
	}
	readyRead, readyWrite := io.Pipe()
	commitRead, commitWrite := io.Pipe()
	defer readyRead.Close()
	defer readyWrite.Close()
	defer commitRead.Close()
	defer commitWrite.Close()
	result := make(chan error, 1)
	go func() {
		if e := SendHandshake(readyWrite, HandshakeReady, token); e != nil {
			result <- e
			return
		}
		result <- ReceiveHandshake(commitRead, HandshakeCommit, token)
	}()
	if e := ReceiveHandshake(readyRead, HandshakeReady, token); e != nil {
		t.Fatal(e)
	}
	select {
	case <-result:
		t.Fatal("allowed an update before confirmation")
	default:
	}
	commitWrite.Close()
	if e := <-result; e == nil {
		t.Fatal("parent disappearance allowed update")
	}
}
