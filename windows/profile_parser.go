package main

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"unicode"
)

type profileServer struct {
	Name, Address, UUID                                                                 string
	Port                                                                                int
	Security, ServerName, Fingerprint, PublicKey, ShortID, SpiderX, Flow, MLDSA65Verify string
	ALPN                                                                                []string
}

var errProfileInvalid = errors.New("Некорректный или неподдерживаемый сервер.")

func profileB64(s string) []byte {
	if len(s) > profileMaxBody {
		return nil
	}
	s = strings.Map(func(r rune) rune {
		if r == ' ' || r == '\r' || r == '\n' || r == '\t' {
			return -1
		}
		return r
	}, s)
	for _, e := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		if b, err := e.Strict().DecodeString(s); err == nil {
			return b
		}
	}
	return nil
}
func profileNameFromTitle(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(strings.ToLower(s), "base64:") {
		s, _, _ = strings.Cut(string(profileB64(s[7:])), "\n")
	}
	return neatProfileName(s)
}
func profileEndpoint(s string) (string, bool) {
	if a, e := netip.ParseAddr(s); e == nil {
		return a.Unmap().String(), publicIP(a)
	}
	h, e := proxyTargetHost(s)
	return h, e == nil
}
func validateProfileServer(p profileServer) (profileServer, error) {
	bad := func() (profileServer, error) { return profileServer{}, errProfileInvalid }
	var ok bool
	if p.Address, ok = profileEndpoint(p.Address); !ok || p.Port < 1 || p.Port > 65535 {
		return bad()
	}
	if p.ServerName == "" {
		p.ServerName = p.Address
	}
	if p.ServerName, ok = profileEndpoint(p.ServerName); !ok {
		return bad()
	}
	if len(p.UUID) != 36 || p.UUID[8] != '-' || p.UUID[13] != '-' || p.UUID[18] != '-' || p.UUID[23] != '-' {
		return bad()
	}
	if id, e := hex.DecodeString(strings.ReplaceAll(p.UUID, "-", "")); e != nil || len(id) != 16 {
		return bad()
	}
	if p.Flow != "" && p.Flow != "xtls-rprx-vision" {
		return bad()
	}
	switch p.Fingerprint {
	case "", "chrome", "firefox", "safari", "edge", "ios", "android", "randomized", "random":
	default:
		return bad()
	}
	switch p.Security {
	case "tls":
		if p.PublicKey != "" || p.ShortID != "" || p.SpiderX != "" || p.MLDSA65Verify != "" || len(p.ALPN) > 2 {
			return bad()
		}
		for _, s := range p.ALPN {
			if s != "h2" && s != "http/1.1" {
				return bad()
			}
		}
	case "reality":
		if len(p.PublicKey) > 48 || len(p.ShortID) > 16 || len(p.ALPN) != 0 {
			return bad()
		}
		k := profileB64(p.PublicKey)
		if len(k) != 32 {
			return bad()
		}
		p.PublicKey = base64.RawURLEncoding.EncodeToString(k)
		if _, e := hex.DecodeString(p.ShortID); e != nil {
			return bad()
		}
		if p.MLDSA65Verify != "" {
			if len(p.MLDSA65Verify) > 2700 {
				return bad()
			}
			k = profileB64(p.MLDSA65Verify)
			if len(k) != 1952 {
				return bad()
			}
			p.MLDSA65Verify = base64.RawURLEncoding.EncodeToString(k)
		}
		if p.SpiderX != "" && (!strings.HasPrefix(p.SpiderX, "/") || strings.HasPrefix(p.SpiderX, "//") || strings.ContainsAny(p.SpiderX, "\\#") || len(p.SpiderX) > 500 || strings.IndexFunc(p.SpiderX, unicode.IsControl) >= 0) {
			return bad()
		}
		if p.Fingerprint == "" {
			p.Fingerprint = "chrome"
		}
	default:
		return bad()
	}
	p.Name = neatProfileName(p.Name)
	// Server credentials and address are never used as fallback display labels.
	return p, nil
}
func parseProfileURI(raw string) (profileServer, error) {
	bad := func() (profileServer, error) { return profileServer{}, errProfileInvalid }
	if len(raw) == 0 || len(raw) > 8192 || strings.IndexFunc(raw, unicode.IsControl) >= 0 {
		return bad()
	}
	u, e := url.Parse(raw)
	if e != nil || u.Scheme != "vless" || u.User == nil || u.Path != "" || u.Opaque != "" {
		return bad()
	}
	if _, ok := u.User.Password(); ok {
		return bad()
	}
	port, e := strconv.Atoi(u.Port())
	if e != nil {
		return bad()
	}
	q, e := url.ParseQuery(u.RawQuery)
	if e != nil {
		return bad()
	}
	for k, v := range q {
		if len(v) != 1 {
			return bad()
		}
		switch k {
		case "type", "encryption", "security", "headerType", "sni", "fp", "pbk", "sid", "spx", "pqv", "flow", "alpn":
		default:
			return bad()
		}
	}
	typ := q.Get("type")
	if typ != "" && typ != "tcp" && typ != "raw" {
		return bad()
	}
	enc := q.Get("encryption")
	if enc != "" && enc != "none" {
		return bad()
	}
	hdr := q.Get("headerType")
	if hdr != "" && hdr != "none" {
		return bad()
	}
	p := profileServer{Name: u.Fragment, Address: u.Hostname(), UUID: u.User.Username(), Port: port, Security: q.Get("security"), ServerName: q.Get("sni"), Fingerprint: q.Get("fp"), PublicKey: q.Get("pbk"), ShortID: q.Get("sid"), SpiderX: q.Get("spx"), Flow: q.Get("flow"), MLDSA65Verify: q.Get("pqv")}
	if x := q.Get("alpn"); x != "" {
		p.ALPN = strings.Split(x, ",")
	}
	return validateProfileServer(p)
}

// Reject duplicate object keys, even case variants recognized by encoding/json.
func profileJSONTokens(d *json.Decoder, depth int) bool {
	if depth > 32 {
		return false
	}
	t, e := d.Token()
	if e != nil {
		return false
	}
	switch t {
	case json.Delim('{'):
		seen := map[string]bool{}
		for d.More() {
			k, e := d.Token()
			key, ok := k.(string)
			key = strings.ToLower(key)
			if e != nil || !ok || seen[key] {
				return false
			}
			seen[key] = true
			if !profileJSONTokens(d, depth+1) {
				return false
			}
		}
		end, e := d.Token()
		return e == nil && end == json.Delim('}')
	case json.Delim('['):
		for d.More() {
			if !profileJSONTokens(d, depth+1) {
				return false
			}
		}
		end, e := d.Token()
		return e == nil && end == json.Delim(']')
	default:
		return true
	}
}
func profileJSONUnique(data []byte) bool {
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	if !profileJSONTokens(d, 0) {
		return false
	}
	_, e := d.Token()
	return e == io.EOF
}
func profileStrictJSON(data []byte, out any) error {
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	return d.Decode(out)
}

type profileJSONUser struct {
	ID, Encryption, Flow, Email string
	Level                       int
}
type profileJSONTarget struct {
	Address string
	Port    int
	Users   []profileJSONUser
}
type profileJSONConfig struct {
	Remarks   string
	Outbounds []struct {
		Protocol, Tag                                string
		Settings, StreamSettings, Mux, ProxySettings json.RawMessage
	}
}

func parseProfileJSON(data []byte) (profileServer, error) {
	var env profileJSONConfig
	if !profileJSONUnique(data) || json.Unmarshal(data, &env) != nil || len(env.Outbounds) > 24 {
		return profileServer{}, errProfileInvalid
	}
	var out profileServer
	num := 0
	for _, o := range env.Outbounds {
		if o.Protocol != "vless" {
			continue
		}
		num++
		// Never pass untrusted inbounds, routing, balancers, proxy chain, logs, files or commands to the core.
		if len(o.ProxySettings) > 0 {
			return profileServer{}, errProfileInvalid
		}
		var mux struct {
			Enabled                      bool
			Concurrency, XUDPConcurrency int
			XUDPProxyUDP443              string
		}
		if len(o.Mux) > 0 && (profileStrictJSON(o.Mux, &mux) != nil || mux.Enabled) {
			return profileServer{}, errProfileInvalid
		}
		var st struct {
			Network, Security                                      string
			TLSSettings, RealitySettings, TCPSettings, RAWSettings json.RawMessage
		}
		if profileStrictJSON(o.StreamSettings, &st) != nil || (st.Network != "" && st.Network != "tcp" && st.Network != "raw") {
			return profileServer{}, errProfileInvalid
		}
		for _, v := range []json.RawMessage{st.TCPSettings, st.RAWSettings} {
			if len(v) > 0 {
				var n struct {
					AcceptProxyProtocol bool
					Header              struct{ Type string }
				}
				if profileStrictJSON(v, &n) != nil || n.AcceptProxyProtocol || (n.Header.Type != "" && n.Header.Type != "none") {
					return profileServer{}, errProfileInvalid
				}
			}
		}
		var s struct {
			Vnext                                []profileJSONTarget
			Address, ID, Encryption, Flow, Email string
			Port, Level                          int
		}
		if profileStrictJSON(o.Settings, &s) != nil || s.Level != 0 {
			return profileServer{}, errProfileInvalid
		}
		if len(s.Vnext) > 0 {
			if s.Address != "" || s.Port != 0 || s.ID != "" || s.Encryption != "" || s.Flow != "" || len(s.Vnext) != 1 || len(s.Vnext[0].Users) != 1 || s.Vnext[0].Users[0].Level != 0 {
				return profileServer{}, errProfileInvalid
			}
			t := s.Vnext[0]
			u := t.Users[0]
			s.Address, s.Port, s.ID, s.Encryption, s.Flow = t.Address, t.Port, u.ID, u.Encryption, u.Flow
		}
		if s.Encryption != "" && s.Encryption != "none" {
			return profileServer{}, errProfileInvalid
		}
		out = profileServer{Name: env.Remarks, Address: s.Address, Port: s.Port, UUID: s.ID, Flow: s.Flow, Security: st.Security}
		if st.Security == "tls" {
			var x struct {
				ServerName, Fingerprint string
				ALPN                    []string
				AllowInsecure           bool
			}
			if len(st.RealitySettings) > 0 || (len(st.TLSSettings) > 0 && (profileStrictJSON(st.TLSSettings, &x) != nil || x.AllowInsecure)) {
				return profileServer{}, errProfileInvalid
			}
			out.ServerName, out.Fingerprint, out.ALPN = x.ServerName, x.Fingerprint, x.ALPN
		} else if st.Security == "reality" {
			var x struct {
				ServerName, Fingerprint, PublicKey, Password, ShortID, SpiderX, MLDSA65Verify string
				Show                                                                          bool
			}
			if len(st.TLSSettings) > 0 || profileStrictJSON(st.RealitySettings, &x) != nil || x.Show || (x.Password != "" && x.PublicKey != "" && x.Password != x.PublicKey) {
				return profileServer{}, errProfileInvalid
			}
			if x.Password == "" {
				x.Password = x.PublicKey
			}
			out.ServerName, out.Fingerprint, out.PublicKey, out.ShortID, out.SpiderX, out.MLDSA65Verify = x.ServerName, x.Fingerprint, x.Password, x.ShortID, x.SpiderX, x.MLDSA65Verify
		}
	}
	if num != 1 {
		return profileServer{}, errProfileInvalid
	}
	return validateProfileServer(out)
}
func parseProfileSubscription(body []byte, title string) (string, []profileServer, error) {
	if len(body) > profileMaxBody {
		return "", nil, errProfileInvalid
	}
	trim := func(b []byte) []byte {
		return bytes.TrimSpace(bytes.TrimPrefix(bytes.TrimSpace(b), []byte{0xef, 0xbb, 0xbf}))
	}
	b := trim(body)
	if len(b) > 0 && b[0] != '[' && b[0] != '{' && b[0] != '#' && !bytes.Contains(b, []byte("://")) {
		b = trim(profileB64(string(b)))
	}
	title = profileNameFromTitle(title)
	out := []profileServer{}
	seen := map[string]bool{}
	add := func(s profileServer, e error) {
		if e != nil || len(out) >= 100 {
			return
		}
		n := s
		n.Name = ""
		enc, _ := json.Marshal(n)
		if !seen[string(enc)] {
			seen[string(enc)] = true
			out = append(out, s)
		}
	}
	if len(b) > 0 && (b[0] == '[' || b[0] == '{') {
		var rows []json.RawMessage
		if b[0] == '{' {
			rows = []json.RawMessage{b}
		} else if json.Unmarshal(b, &rows) != nil {
			return "", nil, errProfileInvalid
		}
		for i, r := range rows {
			if i >= 4096 {
				break
			}
			add(parseProfileJSON(r))
		}
	} else {
		for i, l := range bytes.Split(b, []byte{'\n'}) {
			if i >= 4096 {
				break
			}
			s := strings.TrimSpace(string(l))
			if title == "" && strings.HasPrefix(strings.ToLower(s), "#profile-title:") {
				title = profileNameFromTitle(s[len("#profile-title:"):])
			}
			if strings.HasPrefix(s, "vless://") {
				add(parseProfileURI(s))
			}
		}
	}
	if len(out) == 0 {
		return "", nil, errProfileInvalid
	}
	return title, out, nil
}
