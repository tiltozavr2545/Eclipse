package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/tiltozavr2545/Eclipse/inviteclient"
	"github.com/tiltozavr2545/Eclipse/signaling"
)

const closeTimeout = 5 * time.Second

func main() {
	flag.Parse()
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	args := flag.Args()
	if len(args) == 0 {
		return fmt.Errorf("usage: eclipse-invite <host|join> [flags]")
	}
	switch args[0] {
	case "host":
		return cmdHost(args[1:])
	case "join":
		return cmdJoin(args[1:])
	default:
		return fmt.Errorf("unknown command %q; expected host or join", args[0])
	}
}

func cmdHost(args []string) error {
	fs := flag.NewFlagSet("host", flag.ContinueOnError)
	server := fs.String("server", "", "signaling server address")
	address := fs.String("address", "", "listen address")
	lan := fs.Bool("lan", false, "allow LAN")
	local := fs.Bool("local", false, "start a temporary invitation server on the advertised LAN address")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unexpected positional argument")
	}

	input := bufio.NewScanner(os.Stdin)
	if *address == "" {
		fmt.Fprint(os.Stderr, "IPv4 компьютера с Sunshine: ")
		if !input.Scan() {
			return fmt.Errorf("missing stream address")
		}
		*address = strings.TrimSpace(input.Text())
	}
	if *local {
		if *server != "" {
			return fmt.Errorf("-local and -server are mutually exclusive")
		}
		ip, err := netip.ParseAddr(*address)
		if err != nil || !ip.Is4() || (!ip.IsPrivate() && !ip.IsLoopback()) {
			return fmt.Errorf("local invitation server requires a private IPv4")
		}
		bind := netip.AddrPortFrom(ip, 8080).String()
		listener, err := net.Listen("tcp4", bind)
		if err != nil {
			return err
		}
		defer listener.Close()
		store, err := signaling.NewStore(15*time.Minute, nil)
		if err != nil {
			return err
		}
		httpServer := &http.Server{
			Handler:           signaling.NewHandler(store),
			ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 5 * time.Second,
			WriteTimeout: 5 * time.Second, IdleTimeout: 15 * time.Second,
		}
		defer httpServer.Close()
		go httpServer.Serve(listener)
		*server = "http://" + bind
		*lan = true
		fmt.Fprintln(os.Stderr, *server)
	}
	if *server == "" {
		fmt.Fprint(os.Stderr, "Адрес сигнального сервера: ")
		if !input.Scan() {
			return fmt.Errorf("missing signaling origin")
		}
		*server = strings.TrimSpace(input.Text())
	}
	ctx := context.Background()
	c, err := inviteclient.New(*server, *lan)
	if err != nil {
		return err
	}

	sess, err := c.Create(ctx, *address)
	if err != nil {
		return fmt.Errorf("create invitation: %w", err)
	}

	// Print the single shareable line: origin, one ASCII space, one-time code.
	fmt.Println(inviteclient.InviteLine(*server, sess.Code))

	fmt.Fprintln(os.Stderr, "Нажми Enter, чтобы закрыть приглашение.")
	input.Scan()

	closeCtx, cancel := context.WithTimeout(context.Background(), closeTimeout)
	defer cancel()
	_ = c.Close(closeCtx, sess.ID, sess.Token)
	return nil
}

func cmdJoin(args []string) error {
	fs := flag.NewFlagSet("join", flag.ContinueOnError)
	server := fs.String("server", "", "signaling server address")
	lan := fs.Bool("lan", false, "allow LAN")
	moonlight := fs.String("moonlight", "", "bundled Moonlight executable")
	pair := fs.Bool("pair", false, "pair the invited host instead of starting Desktop")

	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unexpected positional argument")
	}

	input := bufio.NewScanner(os.Stdin)
	var code string
	if *server == "" {
		// Interactive guest flow: one stdin line carries origin and code.
		fmt.Fprint(os.Stderr, "Строка приглашения: ")
		line, err := readCode(input)
		if err != nil {
			return err
		}
		origin, parsed, err := inviteclient.ParseInviteLine(line)
		if err != nil {
			return fmt.Errorf("parse invitation line: %w", err)
		}
		code = parsed
		*server = origin
	} else {
		// Scripted callers keep passing the code-only line via stdin.
		var err error
		code, err = readCode(input)
		if err != nil {
			return fmt.Errorf("read code: %w", err)
		}
	}
	ctx := context.Background()
	c, err := inviteclient.New(*server, *lan)
	if err != nil {
		return err
	}

	guest, err := c.Join(ctx, code)
	if err != nil {
		return fmt.Errorf("join: %w", err)
	}

	fmt.Println(guest.Address)

	closeCtx, cancel := context.WithTimeout(context.Background(), closeTimeout)
	defer cancel()
	_ = c.Close(closeCtx, guest.ID, guest.Token)
	if *moonlight != "" {
		path, err := filepath.Abs(*moonlight)
		if err != nil {
			return err
		}
		args := []string{"stream", "--", guest.Address, "Desktop"}
		if *pair {
			args = []string{"pair", guest.Address}
		}
		command := exec.Command(path, args...)
		command.Dir = filepath.Dir(path)
		command.Stdout, command.Stderr = os.Stderr, os.Stderr
		return command.Run()
	}

	return nil
}

func readCode(scanner *bufio.Scanner) (string, error) {
	if !scanner.Scan() {
		if err := scanner.Err(); err != nil {
			return "", err
		}
		return "", fmt.Errorf("no input")
	}
	return strings.TrimSpace(scanner.Text()), nil
}
