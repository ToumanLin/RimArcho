package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/quic-go/quic-go"
	"github.com/quic-go/quic-go/http3"
)

// The program has two commands: serve (the default) and check, which asks a running
// server's /health over TCP and over QUIC (an SSH tunnel carries only TCP, so the QUIC leg
// is checked on the VPS itself).
func main() {
	if len(os.Args) > 1 && os.Args[1] == "check" {
		os.Exit(check(os.Args[2:]))
	}
	os.Exit(serve(os.Args[1:]))
}

func serve(args []string) int {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	listen := fs.String("listen", "127.0.0.1:8443", "TCP and UDP address")
	cert := fs.String("cert", "", "TLS certificate chain (PEM)")
	key := fs.String("key", "", "TLS private key (PEM)")
	upstream := fs.String("upstream", "https://feedback.zixianz.com", "the feedback relay")
	if fs.Parse(args) != nil {
		return 2
	}
	pair, err := tls.LoadX509KeyPair(*cert, *key)
	if err != nil {
		fmt.Fprintln(os.Stderr, "certificate:", err)
		return 1
	}
	tcp, h3 := servers(*listen, pair, newIngress(*upstream, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	errs := make(chan error, 2)
	go func() { errs <- tcp.ListenAndServeTLS("", "") }()
	go func() { errs <- h3.ListenAndServe() }()
	// The one line this program logs: no address, no request.
	fmt.Println("rimarcho-ingress listening on", *listen, "(TCP and UDP), forwarding to", *upstream)
	select {
	case <-ctx.Done():
	case err = <-errs:
		fmt.Fprintln(os.Stderr, "stopped:", err)
	}
	shut, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = tcp.Shutdown(shut)
	_ = h3.Close()
	if err != nil {
		return 1
	}
	return 0
}

// servers builds the TCP (HTTP/1.1 and HTTP/2) and QUIC (HTTP/3) servers. Their error logs
// are discarded: net/http's TLS handshake errors name the client's address.
func servers(addr string, pair tls.Certificate, h http.Handler) (*http.Server, *http3.Server) {
	cfg := &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{pair}}
	tcp := &http.Server{
		Addr: addr, Handler: h, TLSConfig: cfg,
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second,
		WriteTimeout: 20 * time.Second, IdleTimeout: 60 * time.Second,
		MaxHeaderBytes: 16 << 10, ErrorLog: log.New(io.Discard, "", 0),
	}
	h3 := &http3.Server{
		Addr: addr, Handler: h, TLSConfig: http3.ConfigureTLSConfig(cfg.Clone()),
		QUICConfig:     &quic.Config{Versions: []quic.Version{quic.Version1}, MaxIdleTimeout: 30 * time.Second},
		MaxHeaderBytes: 16 << 10, IdleTimeout: 60 * time.Second,
	}
	return tcp, h3
}

func check(args []string) int {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	addr := fs.String("addr", "127.0.0.1:8443", "server address")
	name := fs.String("name", "localhost", "TLS server name")
	ca := fs.String("ca", "", "certificate to trust (PEM); empty uses the system roots")
	if fs.Parse(args) != nil {
		return 2
	}
	cfg := &tls.Config{ServerName: *name, MinVersion: tls.VersionTLS13}
	if *ca != "" {
		pem, err := os.ReadFile(*ca)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		cfg.RootCAs = x509.NewCertPool()
		cfg.RootCAs.AppendCertsFromPEM(pem)
	}
	tcp := &http.Transport{TLSClientConfig: cfg.Clone(), ForceAttemptHTTP2: true}
	h3 := &http3.Transport{TLSClientConfig: cfg.Clone(), QUICConfig: &quic.Config{Versions: []quic.Version{quic.Version1}}}
	defer h3.Close()
	failed := 0
	for _, leg := range []struct {
		name string
		rt   http.RoundTripper
	}{{"tcp", tcp}, {"quic-v1", h3}} {
		if err := checkLeg(leg.rt, "https://"+*addr+"/health", *name, leg.name); err != nil {
			failed++
		}
	}
	return failed
}

func checkLeg(rt http.RoundTripper, url, name, leg string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	req.Host = name
	start := time.Now()
	res, err := (&http.Client{Transport: rt}).Do(req)
	if err != nil {
		fmt.Printf("%s: %v\n", leg, err)
		return err
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
	fmt.Printf("%s: %s %s %s %s\n", leg, res.Proto, res.Status, time.Since(start).Round(time.Millisecond), b)
	if res.StatusCode != http.StatusOK {
		return errors.New(res.Status)
	}
	return nil
}
