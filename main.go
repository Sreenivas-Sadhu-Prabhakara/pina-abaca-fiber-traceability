// Command pina-abaca-fiber-traceability records the journey of a batch of
// Philippine natural fibre — pina, jusi or abaca — through the hands and places
// it passes on its way to cloth, and produces a provenance sheet a buyer or a
// government uniform tender can read.
//
// The record is append-only and hash-chained: an entry is never edited or
// deleted, a mistake is fixed by a correction that references it, and any
// hand-edit of the stored file is detectable. It is one binary with no
// dependency outside the Go standard library, serves a small web interface on
// the loopback address, and stores everything in a plain JSON file on the same
// machine. It makes no outbound network connection of any kind.
//
// It records facts; it does not certify anything. The legal definition of a
// Philippine tropical fabric under Republic Act No. 9242 turns on where each
// step happened, so the tool records those places as separate facts and shows
// them — it never prints a pass mark, a fibre-content percentage, or a claim of
// PhilFIDA certification.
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
	data := flag.String("data", "./pina-abaca-fiber-traceability-data.json", "path to the local data file")
	flag.Parse()

	if err := run(*addr, *data); err != nil {
		log.Fatalf("pina-abaca-fiber-traceability: %v", err)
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
	out.Printf("Pina & abaca fibre traceability")
	out.Printf("  open      http://%s", listener.Addr().String())
	out.Printf("  data file %s", store.Path())
	out.Printf("  offline   nothing is sent anywhere; stop with Ctrl-C")

	if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
