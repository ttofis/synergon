package main

import (
	"fmt"

	"github.com/urfave/cli/v2"
)

func deadLetterCommand() *cli.Command {
	return &cli.Command{
		Name:    "dead-letters",
		Aliases: []string{"dl"},
		Usage:   "Manage the dead-letter queue",
		Subcommands: []*cli.Command{
			{
				Name:    "list",
				Aliases: []string{"ls"},
				Usage:   "List dead-lettered items",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "environment", Aliases: []string{"e"}, Usage: "Filter by environment"},
				},
				Action: func(c *cli.Context) error {
					data, err := clientFromCtx(c).ListDeadLetters(c.String("environment"))
					if err != nil {
						return err
					}
					var items []struct {
						ID             int64  `json:"id"`
						QueueID        int64  `json:"queue_id"`
						Image          string `json:"image"`
						Name           string `json:"name"`
						Environment    string `json:"environment"`
						MemoryMB       int64  `json:"memory_mb"`
						CPUs           int64  `json:"cpus"`
						Pool           string `json:"pool"`
						Reason         string `json:"reason"`
						QueuedAt       string `json:"queued_at"`
						DeadLetteredAt string `json:"dead_lettered_at"`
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
							truncate(it.Reason, 40),
							fmtTime(it.QueuedAt),
							fmtTime(it.DeadLetteredAt),
						}
					}
					printTable([]string{"ID", "IMAGE", "NAME", "POOL", "CPUS", "MEMORY", "ENVIRONMENT", "REASON", "QUEUED", "DEAD-LETTERED"}, rows)
					return nil
				},
			},
			{
				Name:      "delete",
				Aliases:   []string{"rm"},
				Usage:     "Remove a dead-letter item by ID",
				ArgsUsage: "<dead-letter-id>",
				Action: func(c *cli.Context) error {
					id := c.Args().First()
					if id == "" {
						return fmt.Errorf("dead-letter ID required")
					}
					_, err := clientFromCtx(c).DeleteDeadLetter(id)
					if err != nil {
						return err
					}
					printOK(fmt.Sprintf("Removed dead-letter item %s", id))
					return nil
				},
			},
			{
				Name:  "clear",
				Usage: "Remove all dead-letter items",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "environment", Aliases: []string{"e"}, Usage: "Filter by environment"},
				},
				Action: func(c *cli.Context) error {
					data, err := clientFromCtx(c).ClearDeadLetters(c.String("environment"))
					if err != nil {
						return err
					}
					var resp struct {
						Count int64 `json:"count"`
					}
					if err := mustUnmarshal(data, &resp); err != nil {
						return err
					}
					printOK(fmt.Sprintf("Cleared %d dead-letter item(s)", resp.Count))
					return nil
				},
			},
		},
	}
}
