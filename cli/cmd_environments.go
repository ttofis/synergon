package main

import (
	"fmt"

	"github.com/urfave/cli/v2"
)

func environmentsCommand() *cli.Command {
	return &cli.Command{
		Name:    "environments",
		Aliases: []string{"env"},
		Usage:   "Manage environments",
		Subcommands: []*cli.Command{
			{
				Name:    "list",
				Aliases: []string{"ls"},
				Usage:   "List environments",
				Action: func(c *cli.Context) error {
					data, err := clientFromCtx(c).ListEnvironments()
					if err != nil {
						return err
					}
					printJSON(data)
					return nil
				},
			},
			{
				Name:  "create",
				Usage: "Create an environment",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "name", Aliases: []string{"n"}, Required: true, Usage: "Environment name"},
				},
				Action: func(c *cli.Context) error {
					data, err := clientFromCtx(c).CreateEnvironment(c.String("name"))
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
				Usage:   "Delete an environment",
				Action: func(c *cli.Context) error {
					name := c.Args().First()
					if name == "" {
						return fmt.Errorf("environment name required")
					}
					data, err := clientFromCtx(c).RemoveEnvironment(name)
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
