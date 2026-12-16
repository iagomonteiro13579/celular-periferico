package main

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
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
	t.Helper()
	ip := net.IPv4(127, 0, 0, 1)
	cert, hash, err := certificate(ip)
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
	h := &hub{lan: &net.IPNet{IP: ip, Mask: net.CIDRMask(32, 32)}, admin: secret(), token: secret(), fingerprint: hash, until: time.Now().Add(5 * time.Minute), done: make(chan struct{}), deliver: func(v []winInput) error {
		for _, i := range v {
			out <- i
		}
		return nil
	}}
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
	h, conf, out := isolated(t)
	d := websocket.Dialer{TLSClientConfig: conf}
	url := "wss://" + h.addr + "/socket"
	if c, _, err := d.Dial(url, http.Header{"Origin": {"https://example.org"}}); err == nil {
		c.Close()
		t.Fatal("origin")
	}
	dial := func(token string) (*websocket.Conn, string) {
		c, _, err := d.Dial(url, http.Header{"Origin": {"https://" + h.addr}})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Close() })
		c.SetReadDeadline(time.Now().Add(4 * time.Second))
		write(c, token)
		_, data, err := c.ReadMessage()
		if err != nil {
			t.Fatal(err)
		}
		return c, string(data)
	}
	token := h.token
	if _, v := dial(secret()); v != "denied" {
		t.Fatal("bad token")
	}
	c, v := dial(token)
	if len(v) != 35 {
		t.Fatal("pair")
	}
	if _, v2 := dial(v[3:]); v2 != "denied" {
		t.Fatal("second client")
	}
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
	if _, v2 := dial(token); v2 != "denied" {
		t.Fatal("replay")
	}
	c2, v2 := dial(v[3:])
	if len(v2) != 35 {
		t.Fatal("resume")
	}
	write(c2, "bye")
	select {
	case <-h.done:
	case <-time.After(2 * time.Second):
		t.Fatal("stop")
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
	h.until = time.Now().Add(-time.Minute)
	h.Unlock()
	select {
	case <-h.done:
	case <-time.After(2 * time.Second):
		t.Fatal("expiry")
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
		case i := <-out:
			fmt.Println(i)
		case <-h.done:
			return
		case <-time.After(120 * time.Second):
			return
		}
	}
}
