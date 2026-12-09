package main

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/tiltozavr2545/Eclipse/internal/tunnel"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	host := flag.Bool("host", false, "create a direct invitation")
	advertise := flag.String("endpoint", "", "public address and already forwarded UDP port")
	sunshine := flag.String("sunshine", "", "bundled Sunshine executable")
	config := flag.String("sunshine-config", "", "Sunshine configuration file")
	hostDir := flag.String("sunshine-dir", "", "Sunshine working directory")
	moonlight := flag.String("moonlight", "", "bundled Moonlight executable")
	viewerDir := flag.String("moonlight-dir", "", "Moonlight working directory")
	pair := flag.Bool("pair", false, "pair before starting the first stream")
	resolution := flag.String("resolution", "", "stream resolution WIDTHxHEIGHT")
	fps := flag.String("fps", "", "stream frame rate")
	bitrate := flag.String("bitrate", "", "stream bitrate in Kbps")
	app := flag.String("app", "Desktop", "Sunshine app name")
	promptApp := flag.Bool("prompt-app", false, "read the Sunshine app name before the invitation")
	flag.Parse()

	input := bufio.NewScanner(os.Stdin)
	var code tunnel.PeerCode
	if !*host {
		if *promptApp {
			fmt.Fprintf(os.Stderr, "Sunshine app [%s]: ", *app)
			if !input.Scan() {
				return errors.New("missing app input")
			}
			if name := strings.TrimSpace(input.Text()); name != "" {
				*app = name
			}
		}
		fmt.Fprint(os.Stderr, "Invitation: ")
		if !input.Scan() {
			return errors.New("missing invitation")
		}
		var err error
		code, err = tunnel.ParsePeerCode(strings.TrimSpace(input.Text()))
		if err != nil {
			return err
		}
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	go func() {
		input.Scan()
		cancel()
	}()

	var stackStop func()
	if *host {
		var endpoint netip.AddrPort
		if *advertise != "" {
			var err error
			endpoint, err = netip.ParseAddrPort(*advertise)
			if err != nil {
				return err
			}
		}
		socket, endpoint, release, err := tunnel.ListenHost(ctx, endpoint)
		if err != nil {
			return err
		}
		defer socket.Close()
		defer release()
		line, key, invitation, err := tunnel.NewInvitation(endpoint)
		if err != nil {
			return err
		}
		if *sunshine != "" {
			stopSunshine, err := startSunshine(ctx, *sunshine, *hostDir, *config, pairingPIN(invitation), cancel)
			if err != nil {
				return err
			}
			defer stopSunshine()
		}
		fmt.Println(line)
		stack, stop, err := tunnel.AcceptInvitation(ctx, socket, key, invitation)
		if err != nil {
			return fmt.Errorf("direct connection unavailable: %w", err)
		}
		defer stop()
		stackStop, err = tunnel.StartBridge(ctx, stack, true)
		if err != nil {
			return err
		}
	} else {
		socket, err := tunnel.ListenGuest(code.Endpoint)
		if err != nil {
			return err
		}
		defer socket.Close()
		stack, stop, err := tunnel.JoinInvitation(ctx, socket, code)
		if err != nil {
			return fmt.Errorf("direct connection unavailable: %w", err)
		}
		defer stop()
		stackStop, err = tunnel.StartBridge(ctx, stack, false)
		if err != nil {
			return err
		}
	}
	defer stackStop()
	fmt.Println("READY")
	fmt.Fprintln(os.Stderr, "Direct connection ready. Press Enter to end the session.")
	if *moonlight == "" || *host {
		<-ctx.Done()
		return nil
	}
	viewerHost := net.JoinHostPort("127.0.0.1", strconv.Itoa(tunnel.BundledStreamPort))
	if *pair {
		if err := runViewer(ctx, *moonlight, *viewerDir, []string{"pair", "--pin", pairingPIN(code), viewerHost}); err != nil {
			return err
		}
	}
	args := []string{"stream", "--packet-size", strconv.Itoa(tunnel.StreamPacketSize)}
	for _, option := range []struct{ name, value string }{
		{"--resolution", *resolution}, {"--fps", *fps}, {"--bitrate", *bitrate},
	} {
		if option.value != "" {
			args = append(args, option.name, option.value)
		}
	}
	args = append(args, "--", viewerHost, *app)
	return runViewer(ctx, *moonlight, *viewerDir, args)
}

func pairingPIN(code tunnel.PeerCode) string {
	return fmt.Sprintf("%04d", binary.BigEndian.Uint32(code.Secret[:4])%10000)
}

func component(ctx context.Context, path, dir string, args []string) (*exec.Cmd, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if dir == "" {
		dir = filepath.Dir(absolute)
	}
	command := exec.CommandContext(ctx, absolute, args...)
	configureComponent(command)
	command.Dir = dir
	command.Stdout, command.Stderr = os.Stderr, os.Stderr
	return command, nil
}

func runViewer(ctx context.Context, path, dir string, args []string) error {
	command, err := component(ctx, path, dir, args)
	if err != nil {
		return err
	}
	err = command.Run()
	if ctx.Err() != nil {
		return nil
	}
	return err
}

func startSunshine(ctx context.Context, path, dir, config, pin string, cancel context.CancelFunc) (func(), error) {
	port := strconv.Itoa(tunnel.BundledStreamPort)
	service := net.JoinHostPort("127.0.0.1", port)
	if connection, err := net.DialTimeout("tcp4", service, 250*time.Millisecond); err == nil {
		_ = connection.Close()
		return nil, fmt.Errorf("Eclipse streaming port %s is already in use", port)
	}
	args := []string{"-0"}
	if config != "" {
		args = append(args, config)
	}
	args = append(args, "port="+port)
	command, err := component(ctx, path, dir, args)
	if err != nil {
		return nil, err
	}
	command.Stdin = strings.NewReader(pin + "\n")
	if err := command.Start(); err != nil {
		return nil, err
	}
	done := make(chan struct{})
	go func() {
		_ = command.Wait()
		close(done)
		cancel()
	}()
	stop := func() {
		cancel()
		<-done
	}
	timer := time.NewTimer(12 * time.Second)
	defer timer.Stop()
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			stop()
			return nil, errors.New("Sunshine stopped before it was ready")
		case <-timer.C:
			stop()
			return nil, errors.New("Sunshine did not open its streaming port")
		case <-ticker.C:
			if connection, err := net.DialTimeout("tcp4", service, 200*time.Millisecond); err == nil {
				_ = connection.Close()
				return stop, nil
			}
		}
	}
}
