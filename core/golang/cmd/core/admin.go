package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/term"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/identity"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/identity/app"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/config"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/postgres"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/xid"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/migrations"
)

func readPassword() (string, error) {
	if term.IsTerminal(0) {
		b, e := term.ReadPassword(0)
		return string(b), e
	}
	line, e := bufio.NewReader(io.LimitReader(os.Stdin, 2048)).ReadString('\n')
	if e != nil && !errors.Is(e, io.EOF) {
		return "", e
	}
	return strings.TrimRight(line, "\r\n"), nil
}

func admin(ctx context.Context, c config.Config, args []string) error {
	if len(args) == 0 {
		return errUsage
	}
	cmd := app.AdminCommand{Action: args[0]}
	flags := flag.NewFlagSet("admin", flag.ContinueOnError)
	flags.StringVar(&cmd.Name, "name", "", "имя")
	flags.StringVar(&cmd.Login, "login", "", "логин")
	flags.StringVar(&cmd.Code, "code", "", "код участка")
	flags.StringVar(&cmd.Role, "role", "", "роль")
	flags.StringVar(&cmd.Zone, "tz", c.String("app.default_time_zone"), "часовой пояс")
	flags.Func("desk", "код участка", func(v string) error { cmd.Desks = append(cmd.Desks, v); return nil })
	flags.Func("id", "идентификатор ключа", func(v string) error { id, e := xid.Parse(v); cmd.ID = id; return e })
	if e := flags.Parse(args[1:]); e != nil {
		return e
	}
	if flags.NArg() != 0 {
		return errUsage
	}
	pool, e := postgres.Open(ctx, c)
	if e != nil {
		return e
	}
	defer pool.Close()
	if e = migrations.Run(ctx, pool, "check", io.Discard); e != nil {
		return e
	}
	var pwd string
	if cmd.Action == "create-user" || cmd.Action == "set-password" {
		pwd, e = readPassword()
		if e != nil {
			return e
		}
	}
	out, e := identity.New(c, pool).Service.Admin(ctx, cmd, pwd)
	if e != nil {
		return e
	}
	_, e = fmt.Fprintln(os.Stdout, out)
	return e
}
