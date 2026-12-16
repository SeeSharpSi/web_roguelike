// Command devserver runs a loopback local development server with deterministic
// room generation and the JSON /api endpoints for AI playtesting. It is not
// part of the production container.
package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"seesharpsi/web_roguelike/handlers"
	"seesharpsi/web_roguelike/match"
	"seesharpsi/web_roguelike/session"
)

func main() {
	port := flag.Int("port", 19779, "loopback port the dev server runs on")
	address := flag.String("address", "http://127.0.0.1", "loopback base URL scheme and host")
	seed := flag.Uint64("seed", 1, "deterministic seed for room codes, maps, players, items, and roles")
	flag.Parse()

	ip := *address + ":" + strconv.Itoa(*port)
	rootIP, err := url.Parse(ip)
	if err != nil {
		log.Panic(err)
	}
	if rootIP.Host == "" {
		log.Fatalf("invalid -address %q: use a URL with scheme and host, e.g. http://127.0.0.1", *address)
	}

	sessionManager := session.NewManager()
	matchRegistry := match.NewSeededRegistry(*seed)

	sseCtx, cancelSSE := context.WithCancel(context.Background())
	defer cancelSSE()

	h := &handlers.Handler{
		Manager:     sessionManager,
		Matches:     matchRegistry,
		ShutdownCtx: sseCtx,
	}

	mux := http.NewServeMux()
	fs := http.FileServer(http.Dir("./static"))
	mux.Handle("/static/", http.StripPrefix("/static/", fs))
	mux.Handle("/", h.Routes())

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go cleanupLoop(ctx, sessionManager, matchRegistry)

	server := http.Server{
		Addr:              rootIP.Host,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		BaseContext:       func(net.Listener) context.Context { return context.Background() },
	}
	server.RegisterOnShutdown(cancelSSE)
	shutdownDone := make(chan struct{})
	go func() {
		defer close(shutdownDone)
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			log.Printf("server shutdown: %v", err)
		}
	}()

	log.Printf("dev server listening on %s (seed=%d)", rootIP.Host, *seed)
	defer server.Close()
	err = server.ListenAndServe()
	if errors.Is(err, http.ErrServerClosed) {
		<-shutdownDone
		log.Printf("server closed\n")
	} else if err != nil {
		log.Printf("error starting server: %s\n", err)
		os.Exit(1)
	}
}

func cleanupLoop(ctx context.Context, sessions *session.Manager, matches *match.Registry) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case now := <-ticker.C:
			sessions.Cleanup(now, 24*time.Hour)
			matches.Cleanup(now, 2*time.Hour)
		case <-ctx.Done():
			return
		}
	}
}
