package main

import (
	"fmt"

	"github.com/urfave/cli/v2"
)

func queueCommand() *cli.Command {
	return &cli.Command{
		Name:    "queue",
		Aliases: []string{"q"},
		Usage:   "Manage the container run queue",
		Subcommands: []*cli.Command{
			{
				Name:    "list",
				Aliases: []string{"ls"},
				Usage:   "List queued containers",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "environment", Aliases: []string{"e"}, Usage: "Filter by environment"},
				},
				Action: func(c *cli.Context) error {
					data, err := clientFromCtx(c).ListQueue(c.String("environment"))
					if err != nil {
						return err
					}
					var items []struct {
						ID          int64  `json:"id"`
						Image       string `json:"image"`
						Command     string `json:"command"`
						Name        string `json:"name"`
						Environment string `json:"environment"`
						MemoryMB    int64  `json:"memory_mb"`
						CPUs        int64  `json:"cpus"`
						Pool        string `json:"pool"`
						CreatedAt   string `json:"created_at"`
					}
					if err := mustUnmarshal(data, &items); err != nil {
						return err
					}
					rows := make([][]string, len(items))
					for i, it := range items {
						name := it.Name
						if name == "" {
							name = "-"
						}
						rows[i] = []string{
							fmt.Sprintf("%d", it.ID),
							it.Image,
							name,
							it.Pool,
							fmt.Sprintf("%d", it.CPUs),
							fmt.Sprintf("%d", it.MemoryMB),
							it.Environment,
							fmtTime(it.CreatedAt),
						}
					}
					printTable([]string{"ID", "IMAGE", "NAME", "POOL", "CPUS", "MEMORY", "ENVIRONMENT", "CREATED"}, rows)
					return nil
				},
			},
			{
				Name:      "delete",
				Aliases:   []string{"rm"},
				Usage:     "Remove a queued item by ID",
				ArgsUsage: "<queue-id>",
				Action: func(c *cli.Context) error {
					id := c.Args().First()
					if id == "" {
						return fmt.Errorf("queue ID required")
					}
					_, err := clientFromCtx(c).DeleteQueueItem(id)
					if err != nil {
						return err
					}
					printOK(fmt.Sprintf("Removed queue item %s", id))
					return nil
				},
			},
			{
				Name:  "clear",
				Usage: "Remove all queued items",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "environment", Aliases: []string{"e"}, Usage: "Filter by environment"},
				},
				Action: func(c *cli.Context) error {
					data, err := clientFromCtx(c).ClearQueue(c.String("environment"))
					if err != nil {
						return err
					}
					var resp struct {
						Count int64 `json:"count"`
					}
					if err := mustUnmarshal(data, &resp); err != nil {
						return err
					}
					printOK(fmt.Sprintf("Cleared %d queued item(s)", resp.Count))
					return nil
				},
			},
		},
	}
}
