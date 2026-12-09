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

	"github.com/amnezia-vpn/amneziawg-go/v3/tun/netstack"
	"github.com/tiltozavr2545/Eclipse/internal/tunnel"
)

func main() {
	if err := run(); err != nil {
		reportFailure(err)
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() (result error) {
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
				return sessionFailure("Не указано приложение для стрима.", errors.New("missing app input"))
			}
			if name := strings.TrimSpace(input.Text()); name != "" {
				*app = name
			}
		}
		fmt.Fprint(os.Stderr, "Invitation: ")
		if !input.Scan() {
			return sessionFailure("Вставь код приглашения.", errors.New("missing invitation"))
		}
		var err error
		code, err = tunnel.ParsePeerCode(strings.TrimSpace(input.Text()))
		if err != nil {
			return sessionFailure("Код приглашения повреждён или имеет неверный формат. Скопируй его целиком.", err)
		}
	}

	signals, stopSignals := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopSignals()
	ctx, cancel := context.WithCancelCause(signals)
	defer cancel(nil)
	defer func() {
		if cause := context.Cause(ctx); cause != nil {
			if cause == context.Canceled {
				result = nil
			} else {
				result = cause
			}
		}
	}()
	go func() {
		input.Scan()
		cancel(nil)
	}()

	var stack *netstack.Net
	if *host {
		reportStatus("Ищу публичный UDP-адрес и проверяю автоматический проброс порта…")
		var endpoint netip.AddrPort
		if *advertise != "" {
			var err error
			endpoint, err = netip.ParseAddrPort(*advertise)
			if err != nil {
				return sessionFailure("Внешний адрес для ручного проброса имеет неверный формат.", err)
			}
		}
		listeners, err := tunnel.ListenHost(ctx, endpoint)
		if err != nil {
			return endpointFailure(err)
		}
		defer listeners.Close()
		line, key, invitation, err := listeners.NewInvitation()
		if err != nil {
			return sessionFailure("Не удалось сформировать код приглашения.", err)
		}
		if *sunshine != "" {
			reportStatus("Запускаю Sunshine и проверяю его порт…")
			stopSunshine, err := startSunshine(ctx, *sunshine, *hostDir, *config, pairingPIN(invitation), func(err error) {
				cancel(err)
			})
			if err != nil {
				return err
			}
			defer stopSunshine()
		}
		fmt.Println(line)
		peer, stop, err := listeners.Accept(ctx, key, invitation)
		if err != nil {
			return connectionFailure(err, true)
		}
		defer stop()
		stack = peer
	} else {
		reportStatus("Проверяю UDP-адреса из приглашения…")
		peer, stop, err := tunnel.JoinInvitation(ctx, code)
		if err != nil {
			return connectionFailure(err, false)
		}
		defer stop()
		stack = peer
	}
	reportStatus("Открываю локальные порты стриминга…")
	stackStop, err := tunnel.StartBridge(ctx, stack, *host)
	if err != nil {
		return bridgeFailure(err)
	}
	defer stackStop()
	fmt.Println("READY")
	fmt.Fprintln(os.Stderr, "Direct connection ready. Press Enter to end the session.")

	link := newLinkState()
	check := func(ctx context.Context) error { return tunnel.CheckPeer(ctx, stack, *host) }
	monitor, stopMonitor := context.WithCancel(ctx)
	monitorDone := make(chan struct{})
	go func() {
		defer close(monitorDone)
		err := link.watch(monitor, check, linkPoll, recoveryWindow, func(online bool) {
			if online {
				reportStatus("Прямая связь восстановлена.")
			} else {
				reportStatus("Второй клиент перестал отвечать. Восстанавливаю прямую связь…")
			}
		})
		if errors.Is(err, errRecoveryTimeout) {
			cancel(recoveryFailure(err))
		}
	}()
	defer func() {
		stopMonitor()
		<-monitorDone
	}()
	if *moonlight == "" || *host {
		<-ctx.Done()
		return nil
	}
	viewerHost := net.JoinHostPort("127.0.0.1", strconv.Itoa(tunnel.BundledStreamPort))
	if *pair {
		reportStatus("Сопрягаю Moonlight с Sunshine. Подтверди сопряжение в Moonlight.")
		if err := runViewer(ctx, *moonlight, *viewerDir, []string{"pair", "--pin", pairingPIN(code), viewerHost}); err != nil {
			return componentFailure("Moonlight", "сопряжение", err)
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
	firstLaunch := true
	err = runRecoverableViewer(ctx, link, check, func(ctx context.Context) error {
		if firstLaunch {
			reportStatus("Запускаю стрим в Moonlight…")
			firstLaunch = false
		} else {
			reportStatus("Связь снова доступна. Перезапускаю стрим в Moonlight…")
		}
		return runViewer(ctx, *moonlight, *viewerDir, args)
	})
	if errors.Is(err, errRecoveryTimeout) {
		return recoveryFailure(err)
	}
	if err != nil {
		return componentFailure("Moonlight", "стрим", err)
	}
	return nil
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

func startSunshine(ctx context.Context, path, dir, config, pin string, onExit func(error)) (func(), error) {
	port := strconv.Itoa(tunnel.BundledStreamPort)
	service := net.JoinHostPort("127.0.0.1", port)
	if connection, err := net.DialTimeout("tcp4", service, 250*time.Millisecond); err == nil {
		_ = connection.Close()
		return nil, sessionFailure("Sunshine не запустился: порт TCP "+port+" уже занят.", fmt.Errorf("Eclipse streaming port %s is already in use", port))
	}
	args := []string{"-0"}
	if config != "" {
		args = append(args, config)
	}
	args = append(args, "port="+port)
	child, cancel := context.WithCancel(ctx)
	command, err := component(child, path, dir, args)
	if err != nil {
		cancel()
		return nil, componentFailure("Sunshine", "запуск", err)
	}
	command.Stdin = strings.NewReader(pin + "\n")
	if err := command.Start(); err != nil {
		cancel()
		return nil, componentFailure("Sunshine", "запуск", err)
	}
	done := make(chan struct{})
	var exitError error
	go func() {
		exitError = command.Wait()
		close(done)
	}()
	exited := func(stage string) error {
		if exitError != nil {
			return componentFailure("Sunshine", stage, exitError)
		}
		return sessionFailure("Sunshine завершился и больше не обслуживает стрим.", errors.New("Sunshine exited"))
	}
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
			return nil, ctx.Err()
		case <-done:
			stop()
			return nil, exited("запуск")
		case <-timer.C:
			stop()
			return nil, sessionFailure("Sunshine не открыл TCP-порт "+port+" за 12 секунд. Проверь настройки Sunshine.", errors.New("Sunshine did not open its streaming port"))
		case <-ticker.C:
			if connection, err := net.DialTimeout("tcp4", service, 200*time.Millisecond); err == nil {
				_ = connection.Close()
				go func() {
					<-done
					if child.Err() == nil {
						onExit(exited("трансляция"))
					}
				}()
				return stop, nil
			}
		}
	}
}
