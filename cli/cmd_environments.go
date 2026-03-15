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
					var resp struct {
						Environments []struct {
							Name      string `json:"name"`
							CreatedAt string `json:"created_at"`
						} `json:"environments"`
					}
					if err := mustUnmarshal(data, &resp); err != nil {
						return err
					}
					rows := make([][]string, len(resp.Environments))
					for i, env := range resp.Environments {
						rows[i] = []string{env.Name, fmtTime(env.CreatedAt)}
					}
					printTable([]string{"NAME", "CREATED"}, rows)
					return nil
				},
			},
			{
				Name:      "create",
				Usage:     "Create an environment",
				ArgsUsage: "<name>",
				Action: func(c *cli.Context) error {
					name := c.Args().First()
					if name == "" {
						return fmt.Errorf("environment name required")
					}
					_, err := clientFromCtx(c).CreateEnvironment(name)
					if err != nil {
						return err
					}
					printOK(fmt.Sprintf("Created environment %q", name))
					return nil
				},
			},
			{
				Name:      "remove",
				Aliases:   []string{"rm"},
				Usage:     "Delete an environment",
				ArgsUsage: "<name>",
				Action: func(c *cli.Context) error {
					name := c.Args().First()
					if name == "" {
						return fmt.Errorf("environment name required")
					}
					_, err := clientFromCtx(c).RemoveEnvironment(name)
					if err != nil {
						return err
					}
					printOK(fmt.Sprintf("Removed environment %q", name))
					return nil
				},
			},
		},
	}
}
