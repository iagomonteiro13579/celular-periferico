package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"time"
	"unsafe"

	"github.com/gorilla/websocket"
	"golang.org/x/sys/windows"
)

// The PC retains only the phone's public key. The TLS key is sealed with DPAPI.
type deviceState struct {
	Cert, Key []byte
	Phone     string
	App       string
	path      string
}

func seal(data []byte, decrypt bool) ([]byte, error) {
	if len(data) == 0 || len(data) > 65536 {
		return nil, errors.New("estado inválido")
	}
	in := windows.DataBlob{Size: uint32(len(data)), Data: &data[0]}
	var out windows.DataBlob
	var err error
	if decrypt {
		err = windows.CryptUnprotectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	} else {
		err = windows.CryptProtectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	}
	if err != nil {
		return nil, err
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	return append([]byte(nil), unsafe.Slice(out.Data, out.Size)...), nil
}
func (d *deviceState) saveApp(app string) error {
	next := *d
	next.App = app
	if err := next.save(d.Phone); err != nil {
		return err
	}
	d.App = app
	return nil
}
func (d *deviceState) save(phone string) error {
	next := *d
	next.Phone = phone
	plain, err := json.Marshal(next)
	if err != nil {
		return err
	}
	protected, err := seal(plain, false)
	if err != nil {
		return err
	}
	dir := filepath.Dir(d.path)
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, "pair-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(protected)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err = os.Rename(f.Name(), d.path); err != nil {
		return err
	}
	d.Phone = phone
	return nil
}
func loadDevice(path string, ip net.IP) (*deviceState, tls.Certificate, string, error) {
	return readDevice(path, ip, false)
}

func readDevice(path string, ip net.IP, readOnly bool) (*deviceState, tls.Certificate, string, error) {
	d := &deviceState{path: path}
	data, err := os.ReadFile(path)
	if err == nil {
		raw, err := seal(data, true)
		if err != nil || json.Unmarshal(raw, d) != nil {
			return nil, tls.Certificate{}, "", errors.New("não foi possível abrir o pareamento salvo deste usuário")
		}
		root, e := x509.ParseCertificate(d.Cert)
		key, k := x509.ParseECPrivateKey(d.Key)
		if e == nil && k == nil && root.VerifyHostname(ip.String()) == nil && time.Until(root.NotAfter) > 24*time.Hour && key.PublicKey.Equal(root.PublicKey) {
			return d, tls.Certificate{Certificate: [][]byte{d.Cert}, PrivateKey: key}, fmt.Sprintf("%X", sha256.Sum256(d.Cert)), nil
		}
		if readOnly {
			return nil, tls.Certificate{}, "", errors.New("abra o receptor comum para atualizar o certificado deste Wi-Fi")
		}
		if k == nil {
			cert, hash, err := issue(ip, key)
			if err != nil {
				return nil, tls.Certificate{}, "", err
			}
			d.Cert = cert.Certificate[0]
			return d, cert, hash, d.save(d.Phone)
		}
	} else if !os.IsNotExist(err) {
		return nil, tls.Certificate{}, "", err
	}
	if readOnly {
		return nil, tls.Certificate{}, "", errors.New("pareie o APK no modo comum com a mesma conta do Windows")
	}
	cert, hash, err := certificate(ip)
	if err != nil {
		return nil, tls.Certificate{}, "", err
	}
	d.Cert = cert.Certificate[0]
	d.Key, err = x509.MarshalECPrivateKey(cert.PrivateKey.(*ecdsa.PrivateKey))
	if err == nil {
		err = d.save(d.Phone)
	}
	return d, cert, hash, err
}

type proof struct {
	QR, Public, Signature string
	App                   bool
}

func validProof(p proof, nonce string) bool {
	raw, err := base64.StdEncoding.DecodeString(p.Public)
	if err != nil || len(raw) != 65 || raw[0] != 4 {
		return false
	}
	x, y := new(big.Int).SetBytes(raw[1:33]), new(big.Int).SetBytes(raw[33:])
	if !elliptic.P256().IsOnCurve(x, y) {
		return false
	}
	pub := &ecdsa.PublicKey{Curve: elliptic.P256(), X: x, Y: y}
	sig, err := base64.StdEncoding.DecodeString(p.Signature)
	if err != nil || len(sig) != 64 {
		return false
	}
	hash := sha256.Sum256([]byte("Remote-v2:" + nonce))
	return ecdsa.Verify(pub, hash[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:]))
}
func (h *hub) renew() {
	h.token = secret()
	h.until = time.Now().Add(5 * time.Minute)
}
func (h *hub) authorize(c *websocket.Conn, ip string) bool {
	nonce := secret()
	if write(c, "challenge:"+nonce) != nil {
		return false
	}
	var p proof
	if c.ReadJSON(&p) != nil || !validProof(p, nonce) {
		write(c, "denied")
		return false
	}
	h.Lock()
	defer h.Unlock()
	if h.closed {
		return false
	}
	// An elevated session has exactly one pre-enrolled Android identity.
	// Never accept a pairing token, a browser key or a new device here.
	if h.elevated {
		if !p.App || !match(h.device.App, p.Public) {
			write(c, "denied")
			return false
		}
	} else if p.App {
		if h.device.App == "" {
			if time.Now().After(h.appUntil) || !match(h.appToken, p.QR) {
				write(c, "denied")
				return false
			}
			if err := h.device.saveApp(p.Public); err != nil {
				write(c, "storage")
				return false
			}
			h.appToken = ""
		} else if !match(h.device.App, p.Public) {
			write(c, "denied")
			return false
		}
	} else if h.device.Phone == "" {
		if time.Now().After(h.until) || !match(h.token, p.QR) {
			write(c, "denied")
			return false
		}
		if err := h.device.save(p.Public); err != nil {
			write(c, "storage")
			return false
		}
		h.token = ""
	} else if !match(h.device.Phone, p.Public) {
		write(c, "denied")
		return false
	}
	if h.conn != nil {
		write(c, "busy")
		return false
	}
	h.conn = c
	h.android = p.App
	h.peer = ip
	return true
}
func (h *hub) forget() error {
	h.Lock()
	defer h.Unlock()
	if err := h.device.save(""); err != nil {
		return err
	}
	if !h.android {
		h.disconnect()
	}
	h.renew()
	return nil
}
func (h *hub) disconnect() {
	h.release()
	if h.conn != nil {
		h.conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(4003, "forgotten"), time.Now().Add(300*time.Millisecond))
		h.conn.Close()
		h.conn = nil
	}
	h.peer = ""
	h.android = false
}
