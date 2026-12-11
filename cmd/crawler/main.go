package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/LiLQD/DeltaPrice/internal/crawler"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

func run(ctx context.Context, args []string, out, diagnostics io.Writer) int {
	c := crawler.DefaultConfig()
	flags := flag.NewFlagSet("crawler", flag.ContinueOnError)
	flags.SetOutput(diagnostics)
	live := flags.Bool("live", false, "explicitly enable requests to public GearVN pages")
	flags.DurationVar(&c.Interval, "interval", c.Interval, "minimum request-start spacing (at least 2s)")
	flags.DurationVar(&c.RequestTimeout, "request-timeout", c.RequestTimeout, "per-request timeout (at most 25s)")
	flags.DurationVar(&c.RunTimeout, "run-timeout", c.RunTimeout, "run deadline (at most 3m)")
	flags.IntVar(&c.MaxRequests, "max-requests", c.MaxRequests, "total HTTP request budget (at most 10)")
	flags.Int64Var(&c.MaxBodyBytes, "max-body-bytes", c.MaxBodyBytes, "decompressed body limit (at most 5242880)")
	flags.IntVar(&c.Retries, "retries", c.Retries, "transient retries per request (0 or 1)")
	flags.Usage = func() {
		fmt.Fprintln(diagnostics, "Usage: crawler -live [flags] https://gearvn.com/products/<slug> ...")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if !*live || flags.NArg() < 1 || flags.NArg() > 5 {
		flags.Usage()
		return 2
	}
	f, err := crawler.NewFetcher(c)
	if err != nil {
		fmt.Fprintln(diagnostics, err)
		return 2
	}
	defer f.Close()
	summary, err := crawler.Run(ctx, f, flags.Args(), out)
	if e := json.NewEncoder(diagnostics).Encode(summary); e != nil {
		return 1
	}
	if err != nil {
		fmt.Fprintln(diagnostics, err)
		return 1
	}
	return 0
}
