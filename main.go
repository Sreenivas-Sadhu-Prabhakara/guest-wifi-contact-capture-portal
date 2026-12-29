// Command guest-wifi-contact-capture-portal is a self-hosted captive-portal
// splash for a small property's guest WiFi. It shows a branded page and, with
// the guest's explicit consent, captures an email or phone and offers a review
// prompt before sending them on to the network. The point is that the property
// — not the OTA — comes to know who its guest is, so it can invite them back for
// a direct stay.
//
// Consent is treated as what it is: a legally significant record. Every capture,
// withdrawal and erasure goes into an append-only, hash-chained ledger, and
// every figure the operator sees (who may be marketed, who is due for erasure)
// is derived by replaying it. A WiFi sign-in is never by itself marketing
// consent.
//
// It is one binary with no dependencies outside the Go standard library, serves
// its pages on the loopback address, and stores everything in one local JSON
// file. It makes no outbound network connection of any kind: no telemetry, no
// update check. The property's router is what actually grants internet access;
// this tool is the splash and the consent record behind it.
package main

import (
	"embed"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"time"
)

//go:embed web
var webFiles embed.FS

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "address to listen on; loopback only unless you deliberately change it")
	data := flag.String("data", "./guest-wifi-contact-capture-portal-data.json", "path to the local data file")
	flag.Parse()

	if err := run(*addr, *data); err != nil {
		log.Fatalf("guest-wifi-contact-capture-portal: %v", err)
	}
}

func run(addr, data string) error {
	store, err := OpenStore(data)
	if err != nil {
		return err
	}

	ui, err := fs.Sub(webFiles, "web")
	if err != nil {
		return fmt.Errorf("could not open the embedded interface: %w", err)
	}

	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("could not listen on %s: %w", addr, err)
	}

	server := &http.Server{
		Handler:           NewServer(store, ui),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}

	out := log.New(os.Stdout, "", 0)
	out.Printf("Guest-WiFi contact capture portal")
	out.Printf("  dashboard http://%s/", listener.Addr().String())
	out.Printf("  splash    http://%s/portal", listener.Addr().String())
	out.Printf("  data file %s", store.Path())
	out.Printf("  offline   nothing is sent anywhere; stop with Ctrl-C")

	if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
