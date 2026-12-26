package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"poe2-price-checker/internal/server"
	"poe2-price-checker/internal/trade"
)

func main() {
	serverOnly := flag.String("server-only", "", "Run only the local HTTP UI/proxy server on the given address (e.g. 127.0.0.1:18765)")
	flag.Parse()

	if *serverOnly != "" {
		srv, err := server.StartOn(trade.NewClient(), *serverOnly)
		if err != nil {
			log.Fatalf("failed to start server: %v", err)
		}
		defer srv.Close()
		fmt.Printf("READY %s\n", srv.URL())
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
		<-sig
		return
	}

	runDesktopApp()
}
