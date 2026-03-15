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
				Name:      "list",
				Aliases:   []string{"ls"},
				Usage:     "List secret keys in an environment",
				ArgsUsage: "<environment>",
				Action: func(c *cli.Context) error {
					name := c.Args().First()
					if name == "" {
						return fmt.Errorf("environment name required")
					}
					data, err := clientFromCtx(c).ListSecrets(name)
					if err != nil {
						return err
					}
					var resp struct {
						Keys []string `json:"keys"`
					}
					if err := mustUnmarshal(data, &resp); err != nil {
						return err
					}
					if len(resp.Keys) == 0 {
						fmt.Println("No secrets configured.")
						return nil
					}
					for _, k := range resp.Keys {
						fmt.Println(k)
					}
					return nil
				},
			},
			{
				Name:      "set",
				Usage:     "Set a secret in an environment",
				ArgsUsage: "<environment> <key> <value>",
				Action: func(c *cli.Context) error {
					if c.NArg() < 3 {
						return fmt.Errorf("usage: secrets set <environment> <key> <value>")
					}
					env := c.Args().Get(0)
					key := c.Args().Get(1)
					value := c.Args().Get(2)
					_, err := clientFromCtx(c).SetSecret(env, key, value)
					if err != nil {
						return err
					}
					printOK(fmt.Sprintf("Set %s in %s", key, env))
					return nil
				},
			},
			{
				Name:      "remove",
				Aliases:   []string{"rm"},
				Usage:     "Remove a secret from an environment",
				ArgsUsage: "<environment> <key>",
				Action: func(c *cli.Context) error {
					if c.NArg() < 2 {
						return fmt.Errorf("usage: secrets rm <environment> <key>")
					}
					env := c.Args().Get(0)
					key := c.Args().Get(1)
					_, err := clientFromCtx(c).RemoveSecret(env, key)
					if err != nil {
						return err
					}
					printOK(fmt.Sprintf("Removed %s from %s", key, env))
					return nil
				},
			},
		},
	}
}
