package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func TestReleaseNetworkErrors(t *testing.T) {
	for _, x := range []struct {
		code               int
		header, body, want string
	}{
		{403, "", `{"message":"Forbidden"}`, "denied"},
		{403, "", `{"message":"secondary rate limit"}`, "rate_limit"},
		{403, "0", "", "rate_limit"}, {429, "", "", "rate_limit"}, {500, "", "", "server"}, {404, "", "", "missing"},
		{302, "", "", "http"}, {200, "", "broken", "metadata"},
	} {
		tr := iconTransport(func(req *http.Request) (*http.Response, error) {
			r := iconHTTP(req, x.code, []byte(x.body), "")
			if x.header != "" {
				r.Header.Set("X-RateLimit-Remaining", x.header)
				r.Header.Set("X-RateLimit-Reset", strconv.FormatInt(time.Now().Add(9*time.Minute).Unix(), 10))
			}
			return r, nil
		})
		_, e := githubLatest(context.Background(), "https://api.github.com/example", tr)
		f := releaseFailure(e)
		if f.kind != x.want || (x.header == "0" && f.until < time.Now().Add(8*time.Minute).Unix()) {
			t.Fatalf("%d %s: %v", x.code, x.want, f)
		}
	}
	if releaseFailure(context.DeadlineExceeded).kind != "timeout" || releaseFailure(context.Canceled).kind != "interrupted" {
		t.Fatal("time/cancel")
	}
	root := t.TempDir()
	n := 0
	c := newReleaseChecker(root, "owner/demo", "1.0.0", func(context.Context, string) (publicRelease, error) {
		n++
		return publicRelease{}, &releaseProblem{kind: "rate_limit", until: time.Now().Add(8 * time.Minute).Unix()}
	}, nil)
	c.start(true)
	c.wg.Wait()
	c.close()
	c = newReleaseChecker(root, "owner/demo", "1.0.0", c.fetch, nil)
	defer c.close()
	c.entry.At -= 60
	c.start(true)
	c.wg.Wait()
	if c.view().Reason != "rate_limit" || c.view().State != "error" || n != 1 {
		t.Fatal("manual click after restart bypassed retry limit")
	}
}

// TLS uses the actual Go TLS stack, a temporary root and DNS name api.github.com.
// The environment trust override exists only in a test child process, never the application.
func TestReleaseOverSlowSOCKS(t *testing.T) {
	if ps := os.Getenv("EMBER_TEST_RELEASE_SOCKS_PORT"); ps != "" {
		p, e := strconv.Atoi(ps)
		if e != nil {
			t.Fatal(e)
		}
		a := &application{ownership: &proxyOwnership{enabled: true}, router: newRelay(), tor: &torManager{state: TorState{State: "ready"}}}
		a.router.setPort(p)
		a.router.setExclusions([]Rule{{Host: "api.github.com"}}, nil)
		started := time.Now()
		c := newReleaseChecker(t.TempDir(), updateRepository, "1.0.0", a.fetchRelease, nil)
		defer c.close()
		c.start(true)
		c.wg.Wait()
		if got := c.view(); got.State != "current" || got.Latest != "1.0.0" || time.Since(started) < 10*time.Second {
			t.Fatalf("slow route: %+v %v", got, time.Since(started))
		}
		return
	}
	key, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	now := time.Now()
	cert := &x509.Certificate{SerialNumber: big.NewInt(47), Subject: pkix.Name{CommonName: "Local QA"}, DNSNames: []string{"api.github.com"}, NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, BasicConstraintsValid: true, IsCA: true}
	der, e := x509.CreateCertificate(rand.Reader, cert, cert, &key.PublicKey, key)
	if e != nil {
		t.Fatal(e)
	}
	ca := filepath.Join(t.TempDir(), "test-cert.pem")
	if e = os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0600); e != nil {
		t.Fatal(e)
	}
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		if q.Host != "api.github.com" || q.URL.Path != "/repositories/"+officialUpdateID+"/releases/latest" || q.Header.Get("User-Agent") != "Flaryo-Windows/"+version || q.Header.Get("Authorization") != "" || q.Header.Get("Cookie") != "" {
			t.Errorf("wrong target/headers")
		}
		time.Sleep(11 * time.Second)
		json.NewEncoder(w).Encode(testedRelease(updateRepository, "v1.0.0"))
	}))
	server.TLS = &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}}
	server.StartTLS()
	defer server.Close()
	ls, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer ls.Close()
	results := make(chan error, 1)
	go func() {
		c, e := ls.Accept()
		if e != nil {
			results <- e
			return
		}
		defer c.Close()
		c.SetDeadline(time.Now().Add(30 * time.Second))
		msg := make([]byte, 3)
		if _, e = io.ReadFull(c, msg); e != nil || string(msg) != "\x05\x01\x00" {
			results <- fmt.Errorf("SOCKS greeting: %v", e)
			return
		}
		c.Write([]byte{5, 0})
		msg = make([]byte, 5)
		if _, e = io.ReadFull(c, msg); e != nil || string(msg[:4]) != "\x05\x01\x00\x03" {
			results <- fmt.Errorf("not remote DNS %v", e)
			return
		}
		tail := make([]byte, int(msg[4])+2)
		if _, e = io.ReadFull(c, tail); e != nil || string(tail[:len(tail)-2]) != "api.github.com" || tail[len(tail)-2] != 1 || tail[len(tail)-1] != 187 {
			results <- fmt.Errorf("wrong SOCKS target %v", e)
			return
		}
		dest, e := net.Dial("tcp", server.Listener.Addr().String())
		if e != nil {
			results <- e
			return
		}
		defer dest.Close()
		c.Write([]byte{5, 0, 0, 1, 127, 0, 0, 1, 1, 187})
		go io.Copy(dest, c)
		io.Copy(c, dest)
		results <- nil
	}()
	cmd := exec.Command(os.Args[0], "-test.run=^TestReleaseOverSlowSOCKS$")
	cmd.Env = append(os.Environ(), "SSL_CERT_FILE="+ca, "EMBER_TEST_RELEASE_SOCKS_PORT="+strconv.Itoa(ls.Addr().(*net.TCPAddr).Port))
	if b, e := cmd.CombinedOutput(); e != nil {
		t.Fatalf("child: %v %s", e, b)
	}
	select {
	case e := <-results:
		if e != nil {
			t.Fatal(e)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no isolated relay traffic")
	}
}
