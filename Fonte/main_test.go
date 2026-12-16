package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"path/filepath"
	"strings"

	"github.com/gorilla/websocket"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"
	"unsafe"
)

func TestInput(t *testing.T) {
	if unsafe.Sizeof(winInput{}) != 40 {
		t.Fatal("ABI")
	}
	if err := sendInput.Find(); err != nil {
		t.Fatal(err)
	}
	s, err := (event{T: "text", V: "çã🎮"}).inputs()
	if err != nil || len(s) != 8 || s[0] != key(0, 'ç', 4) || s[1] != key(0, 'ç', 6) || s[4] != key(0, 0xd83c, 4) {
		t.Fatal(s)
	}
	s, _ = (event{T: "key", V: "Ctrl+S"}).inputs()
	if len(s) != 4 || s[0] != key(17, 0, 0) || s[3] != key(17, 0, 2) {
		t.Fatal(s)
	}
	for _, e := range []event{{T: "text", V: "\x01"}, {T: "move", X: 601}, {T: "key", V: "Unknown"}, {T: "wheel", Y: 15}, {T: "other"}} {
		if _, err := e.inputs(); err == nil {
			t.Error(e)
		}
	}
}
func isolated(t *testing.T) (*hub, *tls.Config, chan winInput) {
	return isolatedMode(t, false)
}
func isolatedMode(t *testing.T, elevated bool) (*hub, *tls.Config, chan winInput) {
	t.Helper()
	ip := net.IPv4(127, 0, 0, 1)
	device, cert, hash, err := loadDevice(filepath.Join(t.TempDir(), "state"), ip)
	if err != nil {
		t.Fatal(err)
	}
	root, err := x509.ParseCertificate(cert.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(root)
	out := make(chan winInput, 1024)
	h := &hub{device: device, lan: &net.IPNet{IP: ip, Mask: net.CIDRMask(32, 32)}, admin: secret(), token: secret(), fingerprint: hash, until: time.Now().Add(5 * time.Minute), done: make(chan struct{}), deliver: func(v []winInput) error {
		for _, i := range v {
			out <- i
		}
		return nil
	}}
	h.elevated = elevated
	h.lastInput = time.Now()
	s := httptest.NewUnstartedServer(http.HandlerFunc(h.mobile))
	s.TLS = &tls.Config{Certificates: []tls.Certificate{cert}}
	h.addr = s.Listener.Addr().String()
	s.StartTLS()
	p := httptest.NewUnstartedServer(http.HandlerFunc(h.panel))
	h.local = p.Listener.Addr().String()
	p.Start()
	t.Cleanup(func() { h.stop(); s.Close(); p.Close() })
	go h.watch()
	return h, &tls.Config{RootCAs: roots}, out
}
func TestSession(t *testing.T) {
	testSession(t, false)
}
func TestAdministratorSession(t *testing.T) {
	testSession(t, true)
}
func testSession(t *testing.T, elevated bool) {
	h, conf, out := isolatedMode(t, elevated)
	d := websocket.Dialer{TLSClientConfig: conf}
	url := "wss://" + h.addr + "/socket"
	if c, _, err := d.Dial(url, http.Header{"Origin": {"https://example.org"}}); err == nil {
		c.Close()
		t.Fatal("origin")
	}
	phone, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	other, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	var replay proof
	asApp := false
	dial := func(k *ecdsa.PrivateKey, qr string, reuse bool) (*websocket.Conn, string) {
		c, _, err := d.Dial(url, http.Header{"Origin": {"https://" + h.addr}})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Close() })
		c.SetReadDeadline(time.Now().Add(4 * time.Second))
		_, msg, err := c.ReadMessage()
		if err != nil {
			t.Fatal(err)
		}
		hash := sha256.Sum256([]byte("Remote-v2:" + strings.TrimPrefix(string(msg), "challenge:")))
		pub, _ := k.PublicKey.Bytes()
		r, s, err := ecdsa.Sign(rand.Reader, k, hash[:])
		if err != nil {
			t.Fatal(err)
		}
		sig := make([]byte, 64)
		r.FillBytes(sig[:32])
		s.FillBytes(sig[32:])
		if !reuse {
			replay = proof{QR: qr, Public: base64.StdEncoding.EncodeToString(pub), Signature: base64.StdEncoding.EncodeToString(sig), App: asApp}
		}
		c.WriteJSON(replay)
		_, data, err := c.ReadMessage()
		if err != nil {
			t.Fatal(err)
		}
		return c, string(data)
	}
	token := h.token
	if elevated {
		asApp = true
		h.Lock()
		h.appToken = token
		h.appUntil = time.Now().Add(time.Minute)
		h.Unlock()
		if _, v := dial(phone, token, false); v != "denied" {
			t.Fatal("admin allowed QR enrollment")
		}
		appKey, _ := phone.PublicKey.Bytes()
		browserKey, _ := other.PublicKey.Bytes()
		h.Lock()
		h.device.App = base64.StdEncoding.EncodeToString(appKey)
		h.device.Phone = base64.StdEncoding.EncodeToString(browserKey)
		h.Unlock()
		if _, v := dial(other, token, false); v != "denied" {
			t.Fatal("unknown APK")
		}
		asApp = false
		if _, v := dial(other, "", false); v != "denied" {
			t.Fatal("saved browser")
		}
		asApp = true
		c, v := dial(phone, "", false)
		if v != "ok" {
			t.Fatal("saved APK", v)
		}
		if _, v := dial(phone, "", true); v != "denied" {
			t.Fatal("replay")
		}
		c.WriteJSON(event{T: "move", X: 7, Y: 3})
		c.WriteJSON(event{T: "click", V: "left"})
		c.WriteJSON(event{T: "key", V: "Enter"})
		for _, want := range []winInput{mouse(1, 7, 3, 0), mouse(2, 0, 0, 0), mouse(4, 0, 0, 0), key(13, 0, 0), key(13, 0, 2)} {
			select {
			case got := <-out:
				if got != want {
					t.Fatal(got, want)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("missing input")
			}
		}
		if active, expired := h.adminStatus(time.Now()); !active || expired {
			t.Fatal("active")
		}
		if _, expired := h.adminStatus(time.Now().Add(idleLimit)); !expired {
			t.Fatal("idle")
		}
		return
	}
	if _, v := dial(phone, secret(), false); v != "denied" {
		t.Fatal("bad QR")
	}
	c, v := dial(phone, token, false)
	if v != "ok" {
		t.Fatal("pair", v)
	}
	if _, v := dial(phone, "", true); v != "denied" {
		t.Fatal("replay")
	}
	if _, v := dial(phone, "", false); v != "busy" {
		t.Fatal("second tab")
	}
	if _, v := dial(other, token, false); v != "denied" {
		t.Fatal("another phone")
	}
	h.Lock()
	h.until = time.Now().Add(-time.Hour)
	h.Unlock()
	expect := func(i winInput) {
		select {
		case got := <-out:
			if got != i {
				t.Fatal(got, i)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("timeout")
		}
	}
	c.WriteJSON(event{T: "move", X: -3, Y: 12})
	expect(mouse(1, -3, 12, 0))
	c.WriteJSON(event{T: "down"})
	expect(mouse(2, 0, 0, 0))
	expect(mouse(4, 0, 0, 0))
	c.WriteJSON(event{T: "down"})
	expect(mouse(2, 0, 0, 0))
	c.Close()
	expect(mouse(4, 0, 0, 0))
	h.Lock()
	device, _, fingerprint, err := loadDevice(h.device.path, h.lan.IP)
	if err != nil || fingerprint != h.fingerprint || device.Phone == "" || device.Phone != h.device.Phone {
		h.Unlock()
		t.Fatal("restart")
	}
	h.device = device
	h.Unlock()
	if _, v := dial(phone, "", false); v != "ok" {
		t.Fatal("reconnect")
	}
	if err := h.forget(); err != nil {
		t.Fatal(err)
	}
	if _, v := dial(phone, "", false); v != "denied" {
		t.Fatal("revoked")
	}
	if _, v := dial(other, h.token, false); v != "ok" {
		t.Fatal("new phone")
	}
	h.Lock()
	h.disconnect()
	h.appToken = secret()
	h.appUntil = time.Now().Add(time.Minute)
	qr := h.appToken
	h.Unlock()
	asApp = true
	if _, v := dial(phone, "", false); v != "denied" {
		t.Fatal("no app token")
	}
	if _, v := dial(phone, qr, false); v != "ok" {
		t.Fatal("app pair")
	}
	h.Lock()
	h.disconnect()
	pin := h.pin()
	st, _, _, err := loadDevice(h.device.path, net.IPv4(192, 168, 2, 7))
	if err != nil {
		h.Unlock()
		t.Fatal(err)
	}
	h.device = st
	if h.pin() != pin || h.device.App == "" || h.device.Phone == "" {
		h.Unlock()
		t.Fatal("lost app or pin")
	}
	h.Unlock()
	if _, v := dial(phone, "", false); v != "ok" {
		t.Fatal("app resume")
	}
	if _, v := dial(other, qr, false); v != "denied" {
		t.Fatal("app replay")
	}
}
func TestPanel(t *testing.T) {
	h, _, _ := isolated(t)
	r := httptest.NewRequest("POST", "http://"+h.local+"/state", nil)
	r.Header.Set("Origin", "http://"+h.local)
	w := httptest.NewRecorder()
	h.panel(w, r)
	if w.Code != 403 {
		t.Fatal(w.Code)
	}
	r.Header.Set("X-Panel", h.admin)
	w = httptest.NewRecorder()
	h.panel(w, r)
	var obj map[string]any
	if json.Unmarshal(w.Body.Bytes(), &obj) != nil || obj["qr"] == nil {
		t.Fatal("QR")
	}
	h.Lock()
	old := h.token
	h.until = time.Now().Add(-time.Minute)
	h.Unlock()
	time.Sleep(250 * time.Millisecond)
	h.Lock()
	defer h.Unlock()
	if h.closed || h.token == old {
		t.Fatal("QR renewal")
	}
}

// Optional browser fixture. Both listeners use loopback and SendInput is never called.
func TestBrowserFixture(t *testing.T) {
	file := os.Getenv("REMOTE_FIXTURE")
	if file == "" {
		t.Skip("manual browser fixture")
	}
	h, _, out := isolated(t)
	data, _ := json.Marshal([]string{"http://" + h.local + "/#" + h.admin, "https://" + h.addr + "/#" + h.token})
	if err := os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}
	defer os.Remove(file)
	for {
		select {
		case <-out:
		case <-h.done:
			return
		case <-time.After(120 * time.Second):
			return
		}
	}
}
