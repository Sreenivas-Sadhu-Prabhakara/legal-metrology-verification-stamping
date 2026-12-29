// Command legal-metrology-verification-stamping keeps a weighing-and-measuring
// service firm's whole book of client instruments in one register and answers
// the question that keeps a client trading lawfully: which instruments are due
// for reverification and stamping, and which are already past it?
//
// Every weighing or measuring instrument used in trade must be reverified and
// stamped periodically under the Legal Metrology Act 2009 and rule 27(2) of the
// Legal Metrology (General) Rules 2011. A firm managing hundreds of client
// instruments loses track of the dates, and a client ends up trading on an
// illegal, unstamped scale. This tool registers each instrument with its last
// verification date, works out when the next one falls due from the instrument
// type's interval, and rolls the book up into a worklist worst-first and a
// per-client register.
//
// It is one binary with no dependencies outside the Go standard library. It
// serves a small web interface on the loopback address and stores everything in
// a plain JSON file on the same machine. It makes no outbound network connection
// of any kind: no telemetry, no update check, no link to any government portal.
//
// No certificate is ever uploaded or stored. Each instrument carries a reference
// — a path or a note in the firm's own words — to where the stamping certificate
// is kept.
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
	data := flag.String("data", "./legal-metrology-verification-stamping-data.json", "path to the local data file")
	flag.Parse()

	if err := run(*addr, *data); err != nil {
		log.Fatalf("legal-metrology-verification-stamping: %v", err)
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
	out.Printf("Legal Metrology verification & stamping tracker")
	out.Printf("  open      http://%s", listener.Addr().String())
	out.Printf("  data file %s", store.Path())
	out.Printf("  offline   nothing is sent anywhere; stop with Ctrl-C")

	if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
