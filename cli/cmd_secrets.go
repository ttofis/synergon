package main

import (
	"fmt"

	"github.com/urfave/cli/v2"
)

func secretsCommand() *cli.Command {
	return &cli.Command{
		Name:    "secrets",
		Aliases: []string{"s"},
		Usage:   "Manage environment secrets",
		Subcommands: []*cli.Command{
			{
				Name:    "list",
				Aliases: []string{"ls"},
				Usage:   "List secret keys in an environment",
				Action: func(c *cli.Context) error {
					name := c.Args().First()
					if name == "" {
						return fmt.Errorf("environment name required")
					}
					data, err := clientFromCtx(c).ListSecrets(name)
					if err != nil {
						return err
					}
					printJSON(data)
					return nil
				},
			},
			{
				Name:  "set",
				Usage: "Set a secret in an environment",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "key", Aliases: []string{"k"}, Required: true, Usage: "Secret key"},
					&cli.StringFlag{Name: "value", Aliases: []string{"v"}, Required: true, Usage: "Secret value"},
				},
				Action: func(c *cli.Context) error {
					name := c.Args().First()
					if name == "" {
						return fmt.Errorf("environment name required as first argument")
					}
					data, err := clientFromCtx(c).SetSecret(name, c.String("key"), c.String("value"))
					if err != nil {
						return err
					}
					printJSON(data)
					return nil
				},
			},
			{
				Name:    "remove",
				Aliases: []string{"rm"},
				Usage:   "Remove a secret from an environment",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "key", Aliases: []string{"k"}, Required: true, Usage: "Secret key"},
				},
				Action: func(c *cli.Context) error {
					name := c.Args().First()
					if name == "" {
						return fmt.Errorf("environment name required as first argument")
					}
					data, err := clientFromCtx(c).RemoveSecret(name, c.String("key"))
					if err != nil {
						return err
					}
					printJSON(data)
					return nil
				},
			},
		},
	}
}
