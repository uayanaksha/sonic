// Command sonic is the music-radio service. It has three subcommands:
//
//	sonic serve        run the HTTP front door (default)
//	sonic gen-config   scan the music volume and write a Liquidsoap script
//	sonic wait         block until a TCP address accepts connections
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"sonic/internal/catalog"
	"sonic/internal/config"
	"sonic/internal/liqgen"
	"sonic/internal/server"
)

func main() {
	log.SetFlags(log.LstdFlags | log.Lmsgprefix)
	log.SetPrefix("sonic: ")

	cmd := "serve"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}

	var err error
	switch cmd {
	case "serve":
		err = runServe()
	case "gen-config":
		err = runGenConfig(os.Args[2:])
	case "wait":
		err = runWait(os.Args[2:])
	case "help", "-h", "--help":
		usage()
	default:
		usage()
		err = fmt.Errorf("unknown command %q", cmd)
	}
	if err != nil {
		log.Fatal(err)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `sonic — shared-broadcast music radio

usage:
  sonic serve                          run the HTTP server (default)
  sonic gen-config [flags]             write radio.liq from the music volume
  sonic wait --addr host:port          block until the address is reachable

serve reads SONIC_MUSIC_DIR, SONIC_LISTEN_ADDR, SONIC_ICECAST_HOST,
SONIC_ICECAST_PORT from the environment.
`)
}

func runServe() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	srv, err := server.New(cfg)
	if err != nil {
		return err
	}
	httpServer := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpServer.Shutdown(shutCtx)
	}()

	log.Printf("serving on %s (music=%s, icecast=%s:%d)",
		cfg.ListenAddr, cfg.MusicDir, cfg.IcecastHost, cfg.IcecastPort)
	if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}

func runGenConfig(args []string) error {
	fs := flag.NewFlagSet("gen-config", flag.ContinueOnError)
	music := fs.String("music", config.Getenv("SONIC_MUSIC_DIR", "/music"), "music root directory")
	out := fs.String("out", "/etc/liquidsoap/radio.liq", "output path for the generated radio.liq")
	host := fs.String("icecast-host", "127.0.0.1", "icecast host the source connects to")
	port := fs.Int("icecast-port", 8000, "icecast port the source connects to")
	bitrate := fs.Int("bitrate", 128, "mp3 stream bitrate (kbps)")
	if err := fs.Parse(args); err != nil {
		return err
	}

	cats, err := catalog.Discover(*music)
	if err != nil {
		return err
	}
	script := liqgen.Render(liqgen.Options{
		Categories:  cats,
		IcecastHost: *host,
		IcecastPort: *port,
		Bitrate:     *bitrate,
	})
	if err := os.WriteFile(*out, []byte(script), 0o644); err != nil {
		return err
	}
	log.Printf("wrote %s (%d station(s))", *out, len(cats))
	for _, c := range cats {
		log.Printf("  station %q -> mount /%s", c.Name, c.Mount)
	}
	return nil
}

func runWait(args []string) error {
	fs := flag.NewFlagSet("wait", flag.ContinueOnError)
	addr := fs.String("addr", "127.0.0.1:8000", "host:port to wait for")
	timeout := fs.Duration("timeout", 60*time.Second, "maximum time to wait")
	if err := fs.Parse(args); err != nil {
		return err
	}

	deadline := time.Now().Add(*timeout)
	for {
		conn, err := net.DialTimeout("tcp", *addr, 2*time.Second)
		if err == nil {
			_ = conn.Close()
			log.Printf("%s is up", *addr)
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("timed out waiting for %s", *addr)
		}
		time.Sleep(500 * time.Millisecond)
	}
}
