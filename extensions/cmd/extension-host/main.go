// Command extension-host runs the independent local AgentRAG Extension Host.
package main

import (
	"context"
	"errors"
	"flag"
	"io"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/ybochuan/LanRAG-Next/extensions/host"
	"github.com/ybochuan/LanRAG-Next/extensions/store"
)

func main() {
	parentStdin := flag.Bool("parent-stdin", false, "stop gracefully when the desktop parent closes stdin")
	profile := flag.String("desktop-merge-profile", "", "locked, offline desktop profile directory")
	staging := flag.String("desktop-merge-staging", "", "private staging directory for the shared database")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if *profile != "" || *staging != "" {
		if err := store.MergeDesktopDB(ctx, *profile, *staging); err != nil {
			log.Print(err)
			os.Exit(1)
		}
		return
	}
	if *parentStdin {
		go func() {
			_, _ = io.Copy(io.Discard, os.Stdin)
			stop()
		}()
	}
	if err := run(ctx, os.Getenv, func(code string) { log.Print(code) }); err != nil && !errors.Is(err, context.Canceled) {
		log.Print(err)
		os.Exit(1)
	}
}

func run(ctx context.Context, getenv func(string) string, report func(string)) error {
	cfg, err := host.LoadConfig(getenv)
	if err != nil {
		return err
	}
	return host.Run(ctx, cfg, report)
}
