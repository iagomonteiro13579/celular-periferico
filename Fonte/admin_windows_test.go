package main

import (
	"net"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestAdminNoEnrollmentOrPanel(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pairing.dat")
	ip := net.IPv4(127, 0, 0, 1)
	if _, _, _, err := readDevice(path, ip, true); err == nil {
		t.Fatal("missing state accepted")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("created state")
	}
	if _, _, _, err := loadDevice(path, ip); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := readDevice(path, net.IPv4(127, 0, 0, 2), true); err == nil {
		t.Fatal("changed IP")
	}
	if _, _, _, err := readDevice(path, ip, true); err != nil {
		t.Fatal("rewrote original", err)
	}

	h, _, _ := isolatedMode(t, true)
	r := httptest.NewRequest("GET", "https://"+h.addr+"/", nil)
	r.RemoteAddr = "127.0.0.1:30000"
	w := httptest.NewRecorder()
	h.mobile(w, r)
	if w.Code != 404 {
		t.Fatal("web UI exposed")
	}
	r = httptest.NewRequest("POST", "http://"+h.local+"/android", nil)
	r.Header.Set("Origin", "http://"+h.local)
	r.Header.Set("X-Panel", h.admin)
	w = httptest.NewRecorder()
	h.panel(w, r)
	if w.Code != 403 {
		t.Fatal("panel exposed")
	}
}

func TestModeRequiresWindowsApproval(t *testing.T) {
	elevated, err := receiverMode(nil)
	if err != nil {
		t.Fatal(err)
	}
	got, err := receiverMode([]string{"--administrador"})
	if got != elevated || (err == nil) != elevated {
		t.Fatal("flag changed privilege")
	}
	if _, err = receiverMode([]string{"--unexpected"}); err == nil {
		t.Fatal("unsupported option")
	}
}
