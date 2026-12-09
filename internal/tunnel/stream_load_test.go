package tunnel

import (
	"context"
	"encoding/binary"
	"net"
	"net/netip"
	"os"
	"testing"
	"time"
)

// TestStreamUDPLoad uses the same two UDP bridges and AmneziaWG tunnel as a
// stream. It measures loopback transport with no video encoder or decoder.
func TestStreamUDPLoad(t *testing.T) {
	if os.Getenv("ECLIPSE_STREAM_LOAD_TEST") != "1" {
		t.Skip("set ECLIPSE_STREAM_LOAD_TEST=1 to run the paced UDP load test")
	}
	host, guest := openTestTunnel(t)
	hostApp := newLoopbackUDPConn(t)
	guestListener := newLoopbackUDPConn(t)
	for _, socket := range []*net.UDPConn{hostApp, guestListener} {
		tuneUDP(socket)
	}
	hostTunnelEndpoint := netip.AddrPortFrom(host.addr, 7789)
	hostListener, err := host.net.ListenUDPAddrPort(hostTunnelEndpoint)
	if err != nil {
		t.Fatal(err)
	}
	defer hostListener.Close()
	guestTunnel, err := guest.net.DialUDPAddrPort(netip.AddrPort{}, hostTunnelEndpoint)
	if err != nil {
		t.Fatal(err)
	}
	defer guestTunnel.Close()
	hostOutbound, err := net.DialUDP("udp4", nil, hostApp.LocalAddr().(*net.UDPAddr))
	if err != nil {
		t.Fatal(err)
	}
	defer hostOutbound.Close()
	tuneUDP(hostOutbound)
	guestApp, err := net.DialUDP("udp4", nil, guestListener.LocalAddr().(*net.UDPAddr))
	if err != nil {
		t.Fatal(err)
	}
	defer guestApp.Close()
	tuneUDP(guestApp)

	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	deadline, _ := ctx.Deadline()
	_ = hostApp.SetDeadline(deadline)
	_ = guestApp.SetDeadline(deadline)
	hostDone, guestDone := make(chan error, 1), make(chan error, 1)
	go func() { hostDone <- bridgeUDP(ctx, hostListener, hostOutbound) }()
	go func() { guestDone <- bridgeUDP(ctx, guestListener, guestTunnel) }()
	if _, err := guestApp.Write([]byte("start")); err != nil {
		t.Fatal(err)
	}
	packet := make([]byte, StreamPacketSize)
	_, hostSender, err := hostApp.ReadFromUDPAddrPort(packet)
	if err != nil {
		t.Fatal(err)
	}
	const (
		targetMbps = 80
		duration   = 15 * time.Second
		perBatch   = 8
	)
	packetBits := len(packet) * 8
	target := targetMbps * 1_000_000 * int(duration/time.Second) / packetBits
	received := make(chan int, 1)
	go func() {
		seen := make([]bool, target)
		receivedCount := 0
		payload := make([]byte, StreamPacketSize)
		for receivedCount < target {
			n, err := guestApp.Read(payload)
			if err != nil {
				break
			}
			if n != len(payload) {
				continue
			}
			seq := int(binary.BigEndian.Uint32(payload))
			if seq < target && !seen[seq] {
				seen[seq] = true
				receivedCount++
			}
		}
		received <- receivedCount
	}()

	started := time.Now()
	for seq := 0; seq < target; seq++ {
		if seq%perBatch == 0 {
			due := started.Add(time.Duration(seq) * time.Second * time.Duration(packetBits) / (targetMbps * 1_000_000))
			time.Sleep(time.Until(due))
		}
		binary.BigEndian.PutUint32(packet, uint32(seq))
		if _, err := hostApp.WriteToUDPAddrPort(packet, hostSender); err != nil {
			t.Fatal(err)
		}
	}
	elapsed := time.Since(started)
	_ = guestApp.SetReadDeadline(time.Now().Add(400 * time.Millisecond))
	delivered := <-received
	cancel()
	<-hostDone
	<-guestDone
	rate := float64(delivered*packetBits) / elapsed.Seconds() / 1_000_000
	t.Logf("%d/%d packets in %s, %.2f Mbps delivered", delivered, target, elapsed.Round(time.Millisecond), rate)
	if rate < 76 || delivered*100 < target*99 {
		t.Fatalf("loopback transport missed the 80 Mbps load target")
	}
}
