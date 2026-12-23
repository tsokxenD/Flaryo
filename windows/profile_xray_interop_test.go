package main

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// This interop check communicates only with synthetic, ephemeral loopback
// endpoints. The fixture server's private key is not used by Emberlane.
func TestProfileLocalXrayTLSRoundTrip(t *testing.T) {
	bin := os.Getenv("EMBER_XRAY")
	if bin == "" {
		t.Skip("official test runtime unavailable")
	}
	tlsSource := httptest.NewTLSServer(http.NotFoundHandler())
	cert := tlsSource.TLS.Certificates[0]
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Certificate[0]})
	key, e := x509.MarshalPKCS8PrivateKey(cert.PrivateKey)
	tlsSource.Close()
	if e != nil {
		t.Fatal(e)
	}
	dir := t.TempDir()
	certPath, keyPath := filepath.Join(dir, "ca.pem"), filepath.Join(dir, "fixture-key.pem")
	if e = os.WriteFile(certPath, certPEM, 0600); e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(keyPath, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: key}), 0600); e != nil {
		t.Fatal(e)
	}
	reserve := func() int {
		l, e := loopback()
		if e != nil {
			t.Fatal(e)
		}
		n := l.Addr().(*net.TCPAddr).Port
		l.Close()
		return n
	}
	port := reserve()
	src := map[string]any{"log": map[string]string{"loglevel": "warning"}, "inbounds": []any{map[string]any{
		"listen": "127.0.0.1", "port": port, "protocol": "vless",
		"settings":       map[string]any{"decryption": "none", "clients": []any{map[string]string{"id": testProfileUser}}},
		"streamSettings": map[string]any{"network": "raw", "security": "tls", "tlsSettings": map[string]any{"certificates": []any{map[string]string{"certificateFile": certPath, "keyFile": keyPath}}}},
	}}, "outbounds": []any{map[string]any{"protocol": "blackhole", "settings": map[string]any{"response": map[string]string{"type": "http"}}}}}
	b, e := json.Marshal(src)
	if e != nil {
		t.Fatal(e)
	}
	logs := []string{}
	launch := func(b []byte, env []string) {
		cmd := exec.Command(bin, "run", "-c", "stdin:")
		cmd.Stdin = bytes.NewReader(b)
		buf, e := os.CreateTemp(dir, "fixture-log-")
		if e != nil {
			t.Fatal(e)
		}
		logs = append(logs, buf.Name())
		cmd.Stdout, cmd.Stderr = buf, buf
		defer buf.Close()
		cmd.Env = env
		if e := cmd.Start(); e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	}
	launch(b, os.Environ())
	auth := profileAuth{reserve(), "fixture_user", "fixture_password"}
	clientCfg, e := xrayProfileConfig(profileServer{Address: "127.0.0.1", Port: port, ServerName: "127.0.0.1", UUID: testProfileUser, Security: "tls"}, auth)
	if e != nil {
		t.Fatal(e)
	}
	// Trust only a test fixture via the process trust configuration. The
	// generated Emberlane client config retains normal peer verification.
	clientCfg = bytes.Replace(clientCfg, []byte(`"loglevel":"none"`), []byte(`"loglevel":"warning"`), 1)
	launch(clientCfg, append(os.Environ(), "SSL_CERT_FILE="+certPath))
	// The server ends this test request with its built-in HTTP deny response.
	// It never dials anything, including the syntactically valid target below.
	tr := &http.Transport{DisableKeepAlives: true, DialContext: func(c context.Context, _ string, addr string) (net.Conn, error) {
		return viaSOCKSAuth(c, auth.port, addr, auth.user, auth.password)
	}}
	defer tr.CloseIdleConnections()
	c := &http.Client{Transport: tr, Timeout: 650 * time.Millisecond}
	end := time.Now().Add(5 * time.Second)
	for time.Now().Before(end) {
		res, e := c.Get("http://fixture.example/")
		if e == nil {
			_, _ = io.Copy(io.Discard, res.Body)
			res.Body.Close()
			if res.StatusCode == http.StatusForbidden {
				return
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	for _, name := range logs {
		if x, e := os.ReadFile(name); e == nil {
			t.Log(string(x))
		}
	}
	t.Fatal("official VLESS TLS module did not relay authenticated loopback request")
}
