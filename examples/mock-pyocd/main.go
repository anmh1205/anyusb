// Command mock-pyocd is a loopback TCP line-echo server that stands in for a
// pyOCD remote probe server in examples/run-demo.ps1. It speaks no probe
// protocol and never touches hardware: it prints one JSON greeting per
// connection and echoes every line back as {"mock":"pyocd-remote-probe","echo":...}.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"strings"
	"syscall"
)

func main() {
	listen := flag.String("listen", "127.0.0.1:48555", "loopback address to listen on")
	flag.Parse()
	host, _, err := net.SplitHostPort(*listen)
	if err != nil || (host != "127.0.0.1" && host != "localhost" && host != "::1") {
		log.Fatalf("mock-pyocd only listens on loopback, got %q", *listen)
	}
	listener, err := net.Listen("tcp", *listen)
	if err != nil {
		log.Fatal(err)
	}
	defer listener.Close()
	fmt.Printf("mock-pyocd listening on %s\n", listener.Addr())
	go func() {
		signals := make(chan os.Signal, 1)
		signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
		<-signals
		listener.Close()
	}()
	for {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		go serve(conn)
	}
}

func serve(conn net.Conn) {
	defer conn.Close()
	fmt.Fprintln(conn, `{"mock":"pyocd-remote-probe","event":"connected"}`)
	scanner := bufio.NewScanner(conn)
	scanner.Buffer(make([]byte, 0, 64<<10), 1<<20)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		fmt.Fprintf(conn, "{\"mock\":\"pyocd-remote-probe\",\"echo\":%q}\n", line)
	}
}
