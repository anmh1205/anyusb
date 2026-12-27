package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"time"

	"github.com/Microsoft/go-winio"
	"github.com/anmh1205/anyusb/agent/core"
	"github.com/anmh1205/anyusb/agent/platform"
	backend "github.com/anmh1205/anyusb/agent/platform/windows"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
)

func defaultSocket() string                               { return core.DefaultPipe }
func defaultData() string                                 { return filepath.Join(os.Getenv("ProgramData"), "AnyUSB", "state") }
func nativeAdapter(opt options) (platform.Adapter, error) {
	return backend.New(opt.usbipd, opt.usbip, filepath.Join(opt.data, "usbip-locations.json"))
}

func listenLocal(path string, development bool) (net.Listener, io.Closer, error) {
	security := "D:P(A;;GA;;;SY)(A;;GA;;;BA)"
	if development {
		user, err := windows.GetCurrentProcessToken().GetTokenUser()
		if err != nil {
			return nil, nil, fmt.Errorf("read development user's Windows identity: %w", err)
		}
		security += "(A;;GA;;;" + user.User.Sid.String() + ")"
	}
	listener, err := winio.ListenPipe(path, &winio.PipeConfig{
		SecurityDescriptor: security, InputBufferSize: 65536, OutputBufferSize: 65536,
	})
	return listener, nil, err
}

func listenDesktop(url string) (io.Closer, error) {
	listener, err := winio.ListenPipe(core.DesktopPipe, &winio.PipeConfig{
		SecurityDescriptor: "D:P(A;;GA;;;SY)(A;;GA;;;BA)(A;;GR;;;IU)", OutputBufferSize: 1024,
	})
	if err != nil {
		return nil, fmt.Errorf("open desktop pipe: %w", err)
	}
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				if err != winio.ErrPipeListenerClosed {
					log.Printf("AnyUSB desktop pipe: %v", err)
				}
				return
			}
			_ = conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
			_, _ = io.WriteString(conn, url+"\n")
			_ = conn.Close()
		}
	}()
	return listener, nil
}

func nativeRun(development bool, run func(context.Context) error) error {
	if development {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()
		return run(ctx)
	}
	service, err := svc.IsWindowsService()
	if err != nil {
		return err
	}
	if service {
		return runService(run)
	}
	if !windows.GetCurrentProcessToken().IsElevated() {
		return fmt.Errorf("run anyusbd from an elevated PowerShell or install the Windows service")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	return run(ctx)
}

func runService(run func(context.Context) error) error {
	closer, err := openServiceLog(filepath.Join(os.Getenv("ProgramData"), "AnyUSB", "logs"))
	if err != nil {
		log.Printf("service log file unavailable: %v", err)
	} else {
		defer closer.Close()
	}
	return svc.Run("anyusbd", serviceHandler{run: run})
}

type serviceHandler struct{ run func(context.Context) error }

func (s serviceHandler) Execute(_ []string, requests <-chan svc.ChangeRequest, status chan<- svc.Status) (bool, uint32) {
	status <- svc.Status{State: svc.StartPending}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- s.run(ctx) }()
	current := svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}
	status <- current
	for {
		select {
		case err := <-done:
			if err != nil {
				log.Print(err)
				return false, 1
			}
			return false, 0
		case req, open := <-requests:
			if !open {
				return false, 0
			}
			switch req.Cmd {
			case svc.Interrogate:
				status <- current
			case svc.Stop, svc.Shutdown:
				status <- svc.Status{State: svc.StopPending, WaitHint: 15000}
				cancel()
				select {
				case <-done:
				case <-time.After(15 * time.Second):
				}
				return false, 0
			}
		}
	}
}
