package main

import (
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"net"
	"time"
)

// The QR gives the Android app a stable public-key pin and a short-lived secret.
// Only the public prefix is advertised on the directly attached IPv4 subnet.
func (h *hub) pin() string {
	cert, err := x509.ParseCertificate(h.device.Cert)
	if err != nil {
		return ""
	}
	id := sha256.Sum256(cert.RawSubjectPublicKeyInfo)
	return hex.EncodeToString(id[:])
}
func (h *hub) appURL() string { return "rtm2|" + h.addr + "|" + h.pin() + "|" + h.appToken }

func (h *hub) announce() {
	bits, total := h.lan.Mask.Size()
	if total != 32 || bits < 8 || bits > 30 {
		return
	}
	dst := append(net.IP(nil), h.lan.IP.To4()...)
	for n := range dst {
		dst[n] |= ^h.lan.Mask[n]
	}
	socket, err := net.ListenUDP("udp4", &net.UDPAddr{IP: h.lan.IP})
	if err != nil {
		return
	}
	defer socket.Close()
	id := h.pin()
	if len(id) != 64 {
		return
	}
	packet := []byte("RTM2:" + id[:24])
	timer := time.NewTicker(3 * time.Second)
	defer timer.Stop()
	for {
		select {
		case <-h.done:
			return
		case <-timer.C:
			h.Lock()
			enabled := h.device.App != "" && !h.android
			h.Unlock()
			if enabled {
				socket.WriteToUDP(packet, &net.UDPAddr{IP: dst, Port: 47832})
			}
		}
	}
}
