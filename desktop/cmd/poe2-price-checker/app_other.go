//go:build !windows

package main

import (
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"poe2-price-checker/internal/server"
	"poe2-price-checker/internal/trade"
)

func runDesktopApp() {
	srv, err := server.Start(trade.NewClient())
	if err != nil {
		log.Fatalf("failed to start server: %v", err)
	}
	defer srv.Close()
	fmt.Printf("PoE2 Price Checker local server running at %s (Windows GUI overlay requires Windows build)\n", srv.URL())
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	<-sig
}
