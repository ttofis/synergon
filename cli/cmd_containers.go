package main

import (
	"fmt"

	"github.com/urfave/cli/v2"
)

func containersCommand() *cli.Command {
	return &cli.Command{
		Name:    "containers",
		Aliases: []string{"c"},
		Usage:   "Manage containers",
		Subcommands: []*cli.Command{
			{
				Name:    "list",
				Aliases: []string{"ls"},
				Usage:   "List running containers",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "environment", Aliases: []string{"e"}, Usage: "Filter by environment"},
				},
				Action: func(c *cli.Context) error {
					data, err := clientFromCtx(c).ListContainers(c.String("environment"))
					if err != nil {
						return err
					}
					printJSON(data)
					return nil
				},
			},
			{
				Name:  "run",
				Usage: "Run a new container",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "image", Aliases: []string{"i"}, Required: true, Usage: "Container image"},
					&cli.StringFlag{Name: "name", Aliases: []string{"n"}, Usage: "Container name (must be unique among running containers)"},
					&cli.StringFlag{Name: "environment", Aliases: []string{"e"}, Usage: "Environment name"},
					&cli.IntFlag{Name: "timeout", Usage: "Timeout in seconds (0 = none)"},
					&cli.Int64Flag{Name: "memory", Aliases: []string{"m"}, Required: true, Usage: "Memory in MB"},
					&cli.Int64Flag{Name: "cpus", Required: true, Usage: "Number of CPUs"},
				},
				ArgsUsage: "[-- command ...]",
				Action: func(c *cli.Context) error {
					data, err := clientFromCtx(c).RunContainer(RunContainerRequest{
						Image:       c.String("image"),
						Command:     c.Args().Slice(),
						Name:        c.String("name"),
						Environment: c.String("environment"),
						TimeoutSec:  c.Int("timeout"),
						MemoryMB:    c.Int64("memory"),
						CPUs:        c.Int64("cpus"),
					})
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
				Usage:   "Remove a container by ID or name",
				Action: func(c *cli.Context) error {
					id := c.Args().First()
					if id == "" {
						return fmt.Errorf("container ID or name required")
					}
					data, err := clientFromCtx(c).RemoveContainer(id)
					if err != nil {
						return err
					}
					printJSON(data)
					return nil
				},
			},
			{
				Name:  "rm-all",
				Usage: "Remove all containers",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "environment", Aliases: []string{"e"}, Usage: "Filter by environment"},
				},
				Action: func(c *cli.Context) error {
					data, err := clientFromCtx(c).RemoveAllContainers(c.String("environment"))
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
