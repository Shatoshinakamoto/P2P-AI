package main

import (
	"context"
	"crypto/tls"
	"errors"
	"flag"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

func proxyHandler(rawTarget string) (http.Handler, error) {
	target, err := url.Parse(rawTarget)
	if err != nil || target.Scheme != "http" || target.Host == "" {
		return nil, errors.New("upstream must be a fixed http URL")
	}
	proxy := httputil.NewSingleHostReverseProxy(target)
	proxy.FlushInterval = -1
	proxy.Transport = &http.Transport{
		Proxy:                 nil,
		DialContext:           (&net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		MaxIdleConns:          128,
		MaxIdleConnsPerHost:   64,
		MaxConnsPerHost:       128,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   5 * time.Second,
		ExpectContinueTimeout: time.Second,
	}
	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		http.Error(w, "upstream unavailable", http.StatusBadGateway)
	}
	director := proxy.Director
	proxy.Director = func(r *http.Request) {
		originalHost := r.Host
		proto := "http"
		if r.TLS != nil {
			proto = "https"
		}
		director(r)
		r.Host = originalHost
		r.Header.Set("X-Forwarded-Host", originalHost)
		r.Header.Set("X-Forwarded-Proto", proto)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/__ingress_health" {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("ok\n"))
			return
		}
		proxy.ServeHTTP(w, r)
	}), nil
}

// buildServers makes the two listeners: :8080 proxies the gateway API, :3000 proxies the web app.
// A gatewayTarget of "off" leaves out the :8080 listener, for a deployment whose gateway already
// speaks TLS itself and only the web app needs this proxy (deploy/gateway/compose.yml, profile web).
func buildServers(gatewayTarget, webTarget string) ([]*http.Server, error) {
	var servers []*http.Server
	if gatewayTarget != "off" {
		gateway, err := proxyHandler(gatewayTarget)
		if err != nil {
			return nil, errors.New("invalid gateway upstream")
		}
		servers = append(servers, &http.Server{Addr: ":8080", Handler: gateway, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 90 * time.Second})
	}
	web, err := proxyHandler(webTarget)
	if err != nil {
		return nil, errors.New("invalid web upstream")
	}
	return append(servers, &http.Server{Addr: ":3000", Handler: web, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 90 * time.Second}), nil
}

func main() {
	// `ingress gencert --dir D --names localhost,127.0.0.1 [--days N]` makes a local CA and a server
	// certificate for the everything bundle (gencert.go), then exits.
	if len(os.Args) > 1 && os.Args[1] == "gencert" {
		fs := flag.NewFlagSet("gencert", flag.ExitOnError)
		dir := fs.String("dir", "", "output folder (ca/ and server/ are created in it)")
		names := fs.String("names", "localhost,127.0.0.1", "comma list of DNS names and IP addresses")
		days := fs.Int("days", 365, "server certificate lifetime in days (1-397)")
		_ = fs.Parse(os.Args[2:])
		if *dir == "" {
			log.Fatal("gencert: --dir is required")
		}
		if err := generateLocalCA(*dir, *names, *days, time.Now()); err != nil {
			log.Fatalf("gencert: %v", err)
		}
		log.Printf("gencert: wrote %s/ca/ca.pem (trust this) and %s/server/", *dir, *dir)
		return
	}
	gatewayTarget := strings.TrimSpace(os.Getenv("INGRESS_GATEWAY_UPSTREAM"))
	if gatewayTarget == "" {
		gatewayTarget = "http://gateway:8080"
	}
	webTarget := strings.TrimSpace(os.Getenv("INGRESS_WEB_UPSTREAM"))
	if webTarget == "" {
		webTarget = "http://web:3000"
	}
	servers, err := buildServers(gatewayTarget, webTarget)
	if err != nil {
		log.Fatal(err)
	}
	// Optional TLS: when INGRESS_TLS_CERT and INGRESS_TLS_KEY are both set, both listeners serve
	// HTTPS (TLS 1.2 minimum, NIST SP 800-52r2, SC-8). Setting only one is a configuration error.
	// SECURITY: the key file is read by this process only; the upstream hops stay on the internal
	// network (the proxy only accepts fixed http upstreams).
	certFile, keyFile := os.Getenv("INGRESS_TLS_CERT"), os.Getenv("INGRESS_TLS_KEY")
	if (certFile == "") != (keyFile == "") {
		log.Fatal("set both INGRESS_TLS_CERT and INGRESS_TLS_KEY, or neither")
	}
	useTLS := certFile != ""
	if useTLS {
		for _, server := range servers {
			server.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS12}
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	errCh := make(chan error, len(servers))
	for _, server := range servers {
		s := server
		go func() {
			if useTLS {
				errCh <- s.ListenAndServeTLS(certFile, keyFile)
			} else {
				errCh <- s.ListenAndServe()
			}
		}()
	}
	select {
	case <-ctx.Done():
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("ingress listener failed: %v", err)
		}
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for _, server := range servers {
		_ = server.Shutdown(shutdown)
	}
}
