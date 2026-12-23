package main

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Public service parameters from Tor Browser 16 Connection Assist (TB 42436).
// https://lists.torproject.org/mailman3/hyperkitty/list/tbb-commits%40lists.torproject.org/2026/5/
// This helper is solely a separate metadata transport for official Moat; it
// cannot be assigned as the relay, handle a user URL, or appear in Tor's torrc.
const moatTargets = "https://1723079976.rsc.cdn77.org|cdn.zk.mk+www.cdn77.com"

type moatFetch func(context.Context) ([]string, error)

func discoverWebTunnel(ctx context.Context, direct, reflector moatFetch) ([]string, error) {
	primaryCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
	lines, e := direct(primaryCtx)
	primaryState := primaryCtx.Err()
	cancel()
	if e == nil {
		return lines, nil
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if errors.Is(primaryState, context.DeadlineExceeded) && errors.Is(e, context.DeadlineExceeded) {
		e = bridgeNetError(context.DeadlineExceeded)
	}
	var reason *bridgeFetchError
	if reflector == nil || !errors.As(e, &reason) {
		return nil, e
	}
	switch reason.Kind {
	case "dns", "network", "timeout":
		// Only when the direct HTTPS request couldn't reach Moat. An HTTP
		// refusal/rate-limit/CAPTCHA or certificate error NEVER triggers this.
		fallbackCtx, stop := context.WithTimeout(ctx, 12*time.Second)
		defer stop()
		return reflector(fallbackCtx)
	case "server":
		if reason.Temporary {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(350 * time.Millisecond):
			}
			second, stop := context.WithTimeout(ctx, 6*time.Second)
			defer stop()
			return direct(second)
		}
	}
	return nil, e
}

func officialMoatViaPT(ctx context.Context, runtimeRoot, lyrebird string, defaultsOnly bool, selected func(string)) ([]string, error) {
	endpoint, stop, e := openMetadataPT(ctx, runtimeRoot, lyrebird)
	if e != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, &bridgeFetchError{Kind: "network", Message: "Не удалось запустить резервный способ поиска мостов Tor. Можно добавить официальный мост вручную."}
	}
	defer stop()
	client, closeTransport, e := moatMetadataClient(bridgesBase, endpoint, nil)
	if e != nil {
		return nil, e
	}
	defer closeTransport()
	return retrieveBridgeCandidates(ctx, client, bridgesBase, defaultsOnly, selected)
}

// Restrict the proxy client to POST requests to the two documented endpoints.
// Neither redirections nor arbitrary pages can enter the PT connection.
func moatMetadataClient(base, endpoint string, customize func(*http.Transport)) (*http.Client, func(), error) {
	permit, e := url.Parse(base)
	addr, addrErr := netip.ParseAddrPort(endpoint)
	if e != nil || permit.Scheme != "https" || permit.Hostname() == "" || permit.User != nil || addrErr != nil || !addr.Addr().IsLoopback() || addr.Port() < 1024 {
		return nil, nil, errors.New("incorrect Tor metadata endpoint")
	}
	ptAuth := &url.URL{Scheme: "socks5h", Host: endpoint,
		// RFC1929 requires one NUL password byte for a PT argument list under
		// 255 bytes. https://spec.torproject.org/pt-spec/per-connection-args.html
		User: url.UserPassword("targets="+moatTargets, "\x00")}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	if customize != nil {
		customize(transport)
	} // localhost TLS fixture only
	transport.Proxy = func(req *http.Request) (*url.URL, error) {
		u := req.URL
		if req.Method != http.MethodPost || u.User != nil || u.Scheme != "https" || u.Host != permit.Host ||
			u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.RawPath != "" ||
			u.Path != permit.Path+"settings" && u.Path != permit.Path+"defaults" {
			return nil, errors.New("URL is not an official Moat API request")
		}
		return ptAuth, nil
	}
	return &http.Client{Transport: transport, Timeout: 10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, transport.CloseIdleConnections, nil
}

// Use the verified runtime's existing lyrebird executable, not a downloaded
// executable or a third-party proxy. Kill the short-lived child after fetch.
func openMetadataPT(ctx context.Context, runtimeRoot, lyrebird string) (string, func(), error) {
	if lyrebird == "" {
		return "", nil, errors.New("missing metadata transport")
	}
	state, e := os.MkdirTemp(runtimeRoot, "bridge-metadata-")
	if e != nil {
		return "", nil, e
	}
	deferOnError := true
	defer func() {
		if deferOnError {
			_ = os.RemoveAll(state)
		}
	}()
	cmd := exec.CommandContext(ctx, lyrebird)
	cmd.Dir = filepath.Dir(lyrebird)
	cmd.Stderr = io.Discard
	for _, item := range os.Environ() {
		name, _, _ := strings.Cut(item, "=")
		name = strings.ToUpper(name)
		if strings.HasPrefix(name, "TOR_PT_") || name == "HTTP_PROXY" || name == "HTTPS_PROXY" || name == "ALL_PROXY" {
			continue
		}
		cmd.Env = append(cmd.Env, item)
	}
	cmd.Env = append(cmd.Env, "TOR_PT_MANAGED_TRANSPORT_VER=1", "TOR_PT_STATE_LOCATION="+state,
		"TOR_PT_EXIT_ON_STDIN_CLOSE=1", "TOR_PT_CLIENT_TRANSPORTS=meek_lite")
	stdin, e := cmd.StdinPipe()
	if e != nil {
		return "", nil, e
	}
	out, e := cmd.StdoutPipe()
	if e != nil {
		stdin.Close()
		return "", nil, e
	}
	prepareChild(cmd)
	if e = cmd.Start(); e != nil {
		stdin.Close()
		out.Close()
		return "", nil, e
	}
	release := watchChild(cmd)
	ready := make(chan string, 1)
	scanned := make(chan struct{})
	go func() {
		defer close(scanned)
		defer close(ready)
		scan := bufio.NewScanner(out)
		scan.Buffer(make([]byte, 1024), 8192)
		h := ptMethod{}
		sent := false
		for scan.Scan() {
			if sent {
				continue
			} // drain stdout without retaining or logging it
			if done := h.read(scan.Text()); done {
				ready <- h.addr
				sent = true
			}
		}
	}()
	stop := func() {
		_ = stdin.Close()
		_ = cmd.Process.Kill()
		_ = out.Close()
		<-scanned
		_ = cmd.Wait()
		release()
		_ = os.RemoveAll(state)
	}
	budget := time.NewTimer(2300 * time.Millisecond)
	defer budget.Stop()
	select {
	case addr := <-ready:
		if addr != "" {
			deferOnError = false
			return addr, stop, nil
		}
	case <-budget.C:
	case <-ctx.Done():
	}
	stop()
	return "", nil, errors.New("local Moat transport did not become ready")
}

type ptMethod struct {
	valid bool
	addr  string
}

func (p *ptMethod) read(line string) bool {
	f := strings.Fields(line)
	switch {
	case len(f) == 2 && f[0] == "VERSION" && f[1] == "1":
		p.valid = true
	case len(f) == 4 && f[0] == "CMETHOD" && f[1] == "meek_lite" && f[2] == "socks5" && p.valid:
		ip, e := netip.ParseAddrPort(f[3])
		if e != nil || !ip.Addr().IsLoopback() || ip.Port() < 1024 || p.addr != "" {
			p.addr = ""
			return true
		}
		p.addr = ip.String()
	case len(f) == 2 && f[0] == "CMETHODS" && f[1] == "DONE":
		return true
	case len(f) >= 1 && (f[0] == "CMETHOD-ERROR" || f[0] == "VERSION-ERROR" || f[0] == "ENV-ERROR"):
		p.addr = ""
		return true
	}
	return false
}
