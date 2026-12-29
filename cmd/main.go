package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/argonaut0/ddd/pkg/config"
	"github.com/argonaut0/ddd/pkg/ddd"
	"github.com/argonaut0/ddd/pkg/providers"
)

const usage = `usage: ddd [-config file] [-once] [-check]
       ddd providers [name]

  -config  path to the YAML config (default $DDD_CONFIG or /etc/ddd/config.yaml)
  -once    update all records once, then exit (non-zero if any failed)
  -check   validate the config and exit
  providers  list supported DNS providers, or the config keys of one provider
`

func main() {
	if len(os.Args) > 1 && os.Args[1] == "providers" {
		listProviders(os.Args[2:])
		return
	}

	defPath := os.Getenv("DDD_CONFIG")
	if defPath == "" {
		defPath = "/etc/ddd/config.yaml"
	}
	path := flag.String("config", defPath, "path to config file")
	once := flag.Bool("once", false, "update once and exit")
	check := flag.Bool("check", false, "validate config and exit")
	flag.Usage = func() { fmt.Fprint(os.Stderr, usage) }
	flag.Parse()

	level := new(slog.LevelVar)
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level})))

	cfg, err := config.Load(*path)
	if err != nil {
		fatal("loading config", err)
	}
	if cfg.LogLevel != "" {
		if err := level.UnmarshalText([]byte(cfg.LogLevel)); err != nil {
			fatal("log_level", err)
		}
	}
	d, err := ddd.New(cfg)
	if err != nil {
		fatal("invalid config", err)
	}
	if *check {
		fmt.Printf("config ok: %d records\n", len(d.Records))
		return
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if *once {
		if d.Tick(ctx) > 0 {
			os.Exit(1)
		}
		return
	}
	d.Run(ctx)
}

func listProviders(args []string) {
	if len(args) == 0 {
		fmt.Println(strings.Join(providers.Names(), "\n"))
		return
	}
	fields, err := providers.Fields(args[0])
	if err != nil {
		fatal("providers", err)
	}
	fmt.Printf("%s config keys (case, '_' and '-' are ignored).\n", args[0])
	fmt.Println("Keys marked (secret) must come from ${VAR}, {file: path}, or the env var shown.")
	if len(fields) == 0 {
		fmt.Println("  (none)")
	}
	for _, f := range fields {
		note := ""
		if f.Type == "string" {
			note = "  env: " + strings.Replace(config.EnvName("x", f.Key), "DDD_X_", "DDD_<ENDPOINT>_", 1)
			if config.IsSecretKey(f.Key) {
				note += "  (secret)"
			}
		}
		fmt.Printf("  %-28s %-8s%s\n", f.Key, f.Type, note)
	}
}

func fatal(what string, err error) {
	slog.Error("fatal: "+what, "err", err)
	os.Exit(1)
}
