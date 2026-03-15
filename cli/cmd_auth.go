package main

import (
	"fmt"

	"github.com/urfave/cli/v2"
)

func authCommand() *cli.Command {
	return &cli.Command{
		Name:  "auth",
		Usage: "Manage API connection settings",
		Subcommands: []*cli.Command{
			{
				Name:  "set",
				Usage: "Store host and token for future requests",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "host", Usage: "API host (e.g. myserver:8080 — HTTPS assumed unless localhost)"},
					&cli.StringFlag{Name: "token", Usage: "API bearer token"},
				},
				Action: func(c *cli.Context) error {
					cfg := loadConfig()
					if v := c.String("host"); v != "" {
						cfg.Host = v
					}
					if v := c.String("token"); v != "" {
						cfg.Token = v
					}
					if err := saveConfig(cfg); err != nil {
						return err
					}
					fmt.Printf("Config saved to %s\n", configPath())
					return nil
				},
			},
			{
				Name:  "show",
				Usage: "Display current connection settings",
				Action: func(c *cli.Context) error {
					cfg := loadConfig()
					fmt.Printf("Host:  %s\n", cfg.Host)
					masked := ""
					if cfg.Token != "" {
						if len(cfg.Token) > 8 {
							masked = cfg.Token[:4] + "..." + cfg.Token[len(cfg.Token)-4:]
						} else {
							masked = "****"
						}
					}
					fmt.Printf("Token: %s\n", masked)
					return nil
				},
			},
		},
	}
}
