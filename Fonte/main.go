package main

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math/big"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/gorilla/websocket"
	qr "github.com/skip2/go-qrcode"
)

//go:embed web/*
var web embed.FS

func secret() string {
	var b [24]byte
	rand.Read(b[:])
	return base64.RawURLEncoding.EncodeToString(b[:])
}
func match(a, b string) bool { return a != "" && subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }

func network() (*net.IPNet, error) {
	list, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	var best *net.IPNet
	score := 0
	for _, i := range list {
		if i.Flags&net.FlagUp == 0 || i.Flags&(net.FlagLoopback|net.FlagPointToPoint) != 0 {
			continue
		}
		name := strings.ToLower(i.Name)
		if strings.Contains(name, "vethernet") || strings.Contains(name, "virtual") || strings.Contains(name, "vpn") {
			continue
		}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			n, ok := a.(*net.IPNet)
			if !ok || n.IP.To4() == nil || !n.IP.IsPrivate() {
				continue
			}
			s := 1
			if strings.Contains(name, "ethernet") {
				s = 2
			}
			if strings.Contains(name, "wi-fi") || strings.Contains(name, "wifi") || strings.Contains(name, "wlan") {
				s = 3
			}
			if s > score {
				best = n
				score = s
			}
		}
	}
	if best == nil {
		return nil, errors.New("conecte o PC ao Wi-Fi de casa e abra novamente")
	}
	return best, nil
}
func certificate(ip net.IP) (tls.Certificate, string, error) {
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, "", err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 126))
	if err != nil {
		return tls.Certificate{}, "", err
	}
	c := &x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: "Remote Teclado e Mouse local"}, IPAddresses: []net.IP{ip}, NotBefore: time.Now().Add(-5 * time.Minute), NotAfter: time.Now().Add(24 * time.Hour), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, c, c, &k.PublicKey, k)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: k}, fmt.Sprintf("%X", sha256.Sum256(der)), err
}

type hub struct {
	sync.Mutex
	addr, local, admin, token, fingerprint, peer string
	lan                                          *net.IPNet
	conn                                         *websocket.Conn
	deliver                                      func([]winInput) error
	until, heldUntil                             time.Time
	closed                                       bool
	done                                         chan struct{}
}

func (h *hub) release() {
	if !h.heldUntil.IsZero() {
		if h.deliver([]winInput{mouse(4, 0, 0, 0)}) == nil {
			h.heldUntil = time.Time{}
		}
	}
}
func (h *hub) stop() {
	h.Lock()
	defer h.Unlock()
	if h.closed {
		return
	}
	h.closed = true
	h.release()
	if h.conn != nil {
		h.conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, "closed"), time.Now().Add(200*time.Millisecond))
		h.conn.Close()
	}
	close(h.done)
}
func (h *hub) watch() {
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-h.done:
			return
		case now := <-tick.C:
			h.Lock()
			if now.After(h.heldUntil) {
				h.release()
			}
			expired := now.After(h.until)
			h.Unlock()
			if expired {
				h.stop()
				return
			}
		}
	}
}
func (h *hub) apply(e event) error {
	if e.T == "hold" {
		if h.heldUntil.IsZero() {
			return invalid
		}
		h.heldUntil = time.Now().Add(1500 * time.Millisecond)
		return nil
	}
	batch, err := e.inputs()
	if err != nil {
		return err
	}
	if e.T == "up" && h.heldUntil.IsZero() {
		return nil
	}
	if (e.T == "down" || e.T == "click") && !h.heldUntil.IsZero() {
		return invalid
	}
	if err = h.deliver(batch); err != nil {
		return err
	}
	if e.T == "down" {
		h.heldUntil = time.Now().Add(1500 * time.Millisecond)
	}
	if e.T == "up" {
		h.heldUntil = time.Time{}
	}
	h.until = time.Now().Add(15 * time.Minute)
	return nil
}
func write(c *websocket.Conn, msg string) error {
	c.SetWriteDeadline(time.Now().Add(3 * time.Second))
	return c.WriteMessage(websocket.TextMessage, []byte(msg))
}
func (h *hub) socket(w http.ResponseWriter, r *http.Request, ip string) {
	u := websocket.Upgrader{HandshakeTimeout: 4 * time.Second, CheckOrigin: func(r *http.Request) bool { return r.Header.Get("Origin") == "https://"+h.addr }}
	c, err := u.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer c.Close()
	c.SetReadLimit(4096)
	c.SetReadDeadline(time.Now().Add(5 * time.Second))
	kind, b, err := c.ReadMessage()
	if err != nil || kind != websocket.TextMessage {
		return
	}
	h.Lock()
	if h.closed || h.conn != nil || time.Now().After(h.until) || !match(h.token, string(b)) {
		h.Unlock()
		write(c, "denied")
		return
	}
	h.conn = c
	h.peer = ip
	h.token = secret()
	h.until = time.Now().Add(15 * time.Minute)
	next := h.token
	h.Unlock()
	defer func() {
		h.Lock()
		defer h.Unlock()
		h.release()
		h.conn = nil
		if d := time.Now().Add(45 * time.Second); d.Before(h.until) {
			h.until = d
		}
	}()
	if write(c, "ok:"+next) != nil {
		return
	}
	start := time.Now()
	count := 0
	for {
		c.SetReadDeadline(time.Now().Add(12 * time.Second))
		kind, b, err = c.ReadMessage()
		if err != nil || kind != websocket.TextMessage {
			return
		}
		if time.Since(start) >= time.Second {
			start = time.Now()
			count = 0
		}
		count++
		if count > 180 {
			return
		}
		if string(b) == "ping" {
			if write(c, "pong") != nil {
				return
			}
			continue
		}
		if string(b) == "bye" {
			h.stop()
			return
		}
		var e event
		dec := json.NewDecoder(bytes.NewReader(b))
		dec.DisallowUnknownFields()
		if !json.Valid(b) || dec.Decode(&e) != nil {
			return
		}
		h.Lock()
		if h.closed || h.conn != c || time.Now().After(h.until) {
			h.Unlock()
			return
		}
		err = h.apply(e)
		h.Unlock()
		if err != nil {
			if errors.Is(err, errInput) {
				write(c, "blocked")
			}
			return
		}
	}
}

func headers(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self' wss://__HOST__; img-src 'self' data:; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
}
func asset(w http.ResponseWriter, r *http.Request, home string) {
	if r.Method != "GET" {
		http.NotFound(w, r)
		return
	}
	path := r.URL.Path
	switch path {
	case "/":
		path = "/" + home + ".html"
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
	case "/style.css":
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
	case "/" + home + ".js":
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	default:
		http.NotFound(w, r)
		return
	}
	b, err := web.ReadFile("web" + path)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Write(b)
}
func (h *hub) mobile(w http.ResponseWriter, r *http.Request) {
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	if r.Host != h.addr || !h.lan.Contains(net.ParseIP(ip)) {
		http.Error(w, "Rede inválida", 403)
		return
	}
	headers(w)
	w.Header().Set("Content-Security-Policy", strings.ReplaceAll(w.Header().Get("Content-Security-Policy"), "__HOST__", h.addr))
	if r.URL.Path == "/socket" {
		h.socket(w, r, ip)
		return
	}
	asset(w, r, "phone")
}
func (h *hub) panel(w http.ResponseWriter, r *http.Request) {
	if r.Host != h.local {
		http.Error(w, "Proibido", 403)
		return
	}
	headers(w)
	w.Header().Set("Content-Security-Policy", strings.ReplaceAll(w.Header().Get("Content-Security-Policy"), " wss://__HOST__", ""))
	if r.Method != "POST" {
		asset(w, r, "panel")
		return
	}
	if !match(h.admin, r.Header.Get("X-Panel")) || r.Header.Get("Origin") != "http://"+h.local {
		http.Error(w, "Proibido", 403)
		return
	}
	if r.URL.Path == "/stop" {
		w.WriteHeader(204)
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		go h.stop()
		return
	}
	if r.URL.Path != "/state" {
		http.NotFound(w, r)
		return
	}
	h.Lock()
	defer h.Unlock()
	s := map[string]any{"addr": h.addr, "peer": h.peer, "active": h.conn != nil, "hash": h.fingerprint, "seconds": max(0, int(time.Until(h.until).Seconds()))}
	if h.peer == "" {
		png, err := qr.Encode("https://"+h.addr+"/#"+h.token, qr.Medium, 320)
		if err != nil {
			http.Error(w, "QR", 500)
			return
		}
		s["qr"] = "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(s)
}

func server(fn http.HandlerFunc) *http.Server {
	return &http.Server{Handler: fn, ReadHeaderTimeout: 4 * time.Second, ReadTimeout: 8 * time.Second, WriteTimeout: 8 * time.Second, IdleTimeout: 20 * time.Second, MaxHeaderBytes: 8192}
}
func run() error {
	lan, err := network()
	if err != nil {
		return err
	}
	cert, hash, err := certificate(lan.IP)
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp4", lan.IP.String()+":47831")
	if err != nil {
		return err
	}
	defer ln.Close()
	local, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer local.Close()
	h := &hub{lan: lan, addr: ln.Addr().String(), local: local.Addr().String(), admin: secret(), token: secret(), fingerprint: hash, deliver: inject, until: time.Now().Add(5 * time.Minute), done: make(chan struct{})}
	defer h.stop()
	s := server(h.mobile)
	s.TLSConfig = &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}
	p := server(h.panel)
	defer s.Close()
	defer p.Close()
	failures := make(chan error, 2)
	go func() { failures <- s.Serve(tls.NewListener(ln, s.TLSConfig)) }()
	go func() { failures <- p.Serve(local) }()
	go h.watch()
	interrupts := make(chan os.Signal, 1)
	signal.Notify(interrupts, os.Interrupt)
	defer signal.Stop(interrupts)
	url := "http://" + h.local + "/#" + h.admin
	fmt.Println("REMOTE TECLADO E MOUSE   /   Controle local para Windows")
	fmt.Println("Use apenas em sua rede de confianca. Nao compartilhe o QR.")
	fmt.Println("Feche esta janela ou use Ctrl+C para encerrar.")
	fmt.Println("Painel privado deste computador:", url)
	target, _ := syscall.UTF16PtrFromString(url)
	open := syscall.NewLazyDLL("shell32.dll").NewProc("ShellExecuteW")
	if result, _, _ := open.Call(0, 0, uintptr(unsafe.Pointer(target)), 0, 0, 1); result <= 32 {
		fmt.Println("Abra o endereco acima no navegador deste PC.")
	}
	select {
	case <-interrupts:
	case <-h.done:
	case err := <-failures:
		return err
	}
	return nil
}
func main() {
	if err := run(); err != nil {
		log.Println(err)
		time.Sleep(12 * time.Second)
	}
}
