package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/bootstrap"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/buildinfo"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/config"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/postgres"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/migrations"
)

var errUsage = errors.New("core version | serve [--role api|worker|all] | migrate up|down 1|status | admin <действие> | import trips --file plans.json | import demo")

func main() { os.Exit(run(os.Args[1:])) }
func run(args []string) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, errUsage)
		return 2
	}
	if args[0] == "version" {
		fmt.Println(buildinfo.Version, buildinfo.Commit, buildinfo.BuiltAt)
		return 0
	}
	opts := flag.NewFlagSet("core", flag.ContinueOnError)
	path := opts.String("config", "configs/config.example.yaml", "путь к YAML")
	role := opts.String("role", "all", "роль процесса")
	var flags []string
	rest := args[1:]
	for i := 0; i < len(rest); i++ {
		if rest[i] == "--config" && i+1 < len(rest) {
			*path = rest[i+1]
			i++
			continue
		}
		if value, ok := strings.CutPrefix(rest[i], "--config="); ok {
			*path = value
			continue
		}
		flags = append(flags, rest[i])
	}
	if e := opts.Parse(flags); e != nil {
		return 2
	}
	c, e := config.Load(*path)
	if e != nil {
		fmt.Fprintln(os.Stderr, e)
		return 2
	}
	switch args[0] {
	case "serve":
		e = bootstrap.Run(ctx, c, *role)
	case "import":
		e = importData(ctx, c, opts.Args())
	case "admin":
		e = admin(ctx, c, opts.Args())
	case "migrate":
		pool, err := postgres.Open(ctx, c)
		if err != nil {
			e = err
			break
		}
		defer pool.Close()
		e = migrations.Run(ctx, pool, strings.Join(opts.Args(), " "), os.Stdout)
	default:
		e = errUsage
	}
	if e != nil {
		fmt.Fprintln(os.Stderr, e)
		return 1
	}
	return 0
}
