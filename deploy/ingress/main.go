package main

import (
	"context"
	"errors"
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

func main() {
	gatewayTarget := strings.TrimSpace(os.Getenv("INGRESS_GATEWAY_UPSTREAM"))
	if gatewayTarget == "" {
		gatewayTarget = "http://gateway:8080"
	}
	webTarget := strings.TrimSpace(os.Getenv("INGRESS_WEB_UPSTREAM"))
	if webTarget == "" {
		webTarget = "http://web:3000"
	}
	gateway, err := proxyHandler(gatewayTarget)
	if err != nil {
		log.Fatal("invalid gateway upstream")
	}
	web, err := proxyHandler(webTarget)
	if err != nil {
		log.Fatal("invalid web upstream")
	}

	servers := []*http.Server{
		{Addr: ":8080", Handler: gateway, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 90 * time.Second},
		{Addr: ":3000", Handler: web, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 90 * time.Second},
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	errCh := make(chan error, len(servers))
	for _, server := range servers {
		s := server
		go func() { errCh <- s.ListenAndServe() }()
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
