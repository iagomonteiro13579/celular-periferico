package main

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"os"
	"os/signal"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Elevation is a Windows desktop action. The receiver never requests it
// itself, and no network command can change the mode of a running process.
func receiverMode(args []string) (bool, error) {
	var elevated, size uint32
	err := windows.GetTokenInformation(windows.GetCurrentProcessToken(), windows.TokenElevation,
		(*byte)(unsafe.Pointer(&elevated)), uint32(unsafe.Sizeof(elevated)), &size)
	if err != nil {
		return false, err
	}
	if len(args) > 1 || len(args) == 1 && args[0] != "--administrador" {
		return false, errors.New("opção desconhecida")
	}
	if len(args) == 1 && elevated == 0 {
		return false, errors.New("use Executar como administrador e confirme no computador")
	}
	return elevated != 0, nil
}

const idleLimit = 15 * time.Minute

func (h *hub) adminStatus(now time.Time) (bool, bool) {
	h.Lock()
	defer h.Unlock()
	return h.conn != nil, h.elevated && now.Sub(h.lastInput) >= idleLimit
}

func runElevated(lan *net.IPNet, path string) error {
	fmt.Println("CELULAR PERIFERICO   |   MODO ADMINISTRADOR")
	fmt.Println("O APK pareado podera controlar o mouse e o teclado em janelas elevadas.")
	fmt.Println("Feche esta janela para parar. O modo termina apos 15 minutos sem comandos.")
	interrupts := make(chan os.Signal, 1)
	signal.Notify(interrupts, os.Interrupt)
	defer signal.Stop(interrupts)

	// The user may still need the ordinary receiver to click 'Encerrar sessão'.
	// Never stop another process or read a stale enrollment while waiting.
	addr := net.JoinHostPort(lan.IP.String(), "47831")
	deadline := time.Now().Add(2 * time.Minute)
	var ln net.Listener
	waiting := false
	for {
		var err error
		ln, err = net.Listen("tcp4", addr)
		if err == nil {
			break
		}
		if !errors.Is(err, windows.WSAEADDRINUSE) && !errors.Is(err, windows.WSAEACCES) {
			return err
		}
		if !waiting {
			fmt.Println("No painel do receptor comum, clique em Encerrar sessao. Aguardando ate 2 minutos.")
			waiting = true
		}
		if time.Now().After(deadline) {
			return errors.New("porta ocupada. Encerre o receptor comum e abra o atalho novamente")
		}
		select {
		case <-interrupts:
			return nil
		case <-time.After(500 * time.Millisecond):
		}
	}
	defer ln.Close()
	device, cert, _, err := readDevice(path, lan.IP, true)
	if err != nil {
		return err
	}
	if device.App == "" {
		return errors.New("primeiro pareie o APK pelo receptor comum na mesma conta do Windows")
	}
	h := &hub{elevated: true, lastInput: time.Now(), device: device, lan: lan,
		addr: addr, deliver: inject, done: make(chan struct{})}
	s := server(h.mobile)
	defer s.Close()
	defer h.stop()
	conf := &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}
	failed := make(chan error, 1)
	go func() { failed <- s.Serve(tls.NewListener(ln, conf)) }()
	go h.watch()
	go h.announce()
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	fmt.Println("Abra o Remote no celular ja pareado. Aguardando conexao...")
	connected := false
	for {
		select {
		case <-interrupts:
			return nil
		case err := <-failed:
			return err
		case now := <-tick.C:
			active, expired := h.adminStatus(now)
			if expired {
				fmt.Println("Modo administrador encerrado por inatividade.")
				return nil
			}
			if active != connected {
				connected = active
				if active {
					fmt.Println("APK conectado. Modo administrador em uso.")
				} else {
					fmt.Println("APK desconectado. Feche esta janela ao terminar.")
				}
			}
		}
	}
}
