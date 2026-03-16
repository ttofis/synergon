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
					var containers []struct {
						ContainerID string  `json:"container_id"`
						Name        string  `json:"name"`
						Image       string  `json:"image"`
						Command     string  `json:"command"`
						State       string  `json:"state"`
						Status      string  `json:"status"`
						Environment string  `json:"environment"`
						CreatedAt   float64 `json:"created_at"`
					}
					if err := mustUnmarshal(data, &containers); err != nil {
						return err
					}
					rows := make([][]string, len(containers))
					for i, ct := range containers {
						name := ct.Name
						if name == "" {
							name = "-"
						}
						rows[i] = []string{
							truncate(ct.ContainerID, 12),
							name,
							ct.Image,
							ct.State,
							ct.Status,
							ct.Environment,
							fmtUnix(ct.CreatedAt),
						}
					}
					printTable([]string{"CONTAINER ID", "NAME", "IMAGE", "STATE", "STATUS", "ENVIRONMENT", "CREATED"}, rows)
					return nil
				},
			},
			{
				Name:      "run",
				Usage:     "Run a new container",
				ArgsUsage: "<image> [-- command ...]",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "name", Aliases: []string{"n"}, Usage: "Container name (must be unique among running containers)"},
					&cli.StringFlag{Name: "environment", Aliases: []string{"e"}, Usage: "Environment name"},
					&cli.IntFlag{Name: "timeout", Usage: "Timeout in seconds (0 = none)"},
					&cli.Int64Flag{Name: "memory", Aliases: []string{"m"}, Required: true, Usage: "Memory in MB"},
					&cli.Int64Flag{Name: "cpus", Required: true, Usage: "Number of CPUs"},
					&cli.StringFlag{Name: "pool", Usage: "Resource pool: \"dedicated\" (default) or \"shared\""},
					&cli.BoolFlag{Name: "queue", Aliases: []string{"q"}, Usage: "Queue the container to run when resources are available"},
					&cli.BoolFlag{Name: "force", Aliases: []string{"f"}, Usage: "Skip resource checks, let Docker handle limits"},
				},
				Action: func(c *cli.Context) error {
					image := c.Args().First()
					if image == "" {
						return fmt.Errorf("image name required")
					}
					if c.Bool("queue") && c.Bool("force") {
						return fmt.Errorf("--queue and --force cannot be used together")
					}
					// Everything after the image arg is the command; strip leading "--" separator
					var cmd []string
					if c.NArg() > 1 {
						rest := c.Args().Slice()[1:]
						if rest[0] == "--" {
							rest = rest[1:]
						}
						cmd = rest
					}
					data, status, err := clientFromCtx(c).RunContainer(RunContainerRequest{
						Image:       image,
						Command:     cmd,
						Name:        c.String("name"),
						Environment: c.String("environment"),
						TimeoutSec:  c.Int("timeout"),
						MemoryMB:    c.Int64("memory"),
						CPUs:        c.Int64("cpus"),
						Pool:        c.String("pool"),
						Queue:       c.Bool("queue"),
						Force:       c.Bool("force"),
					})
					if err != nil {
						return err
					}

					// 202 = queued, 201 = started immediately
					if status == 202 {
						var resp struct {
							QueueID int64  `json:"queue_id"`
							Status  string `json:"status"`
						}
						if err := mustUnmarshal(data, &resp); err != nil {
							return err
						}
						printKV(
							"Queue ID", fmt.Sprintf("%d", resp.QueueID),
							"Status", resp.Status,
						)
						return nil
					}

					var resp struct {
						ContainerID string `json:"container_id"`
						LogID       int64  `json:"log_id"`
					}
					if err := mustUnmarshal(data, &resp); err != nil {
						return err
					}
					printKV(
						"Container", resp.ContainerID,
						"Log ID", fmt.Sprintf("%d", resp.LogID),
					)
					return nil
				},
			},
			{
				Name:      "remove",
				Aliases:   []string{"rm"},
				Usage:     "Remove a container by ID or name",
				ArgsUsage: "<container>",
				Action: func(c *cli.Context) error {
					id := c.Args().First()
					if id == "" {
						return fmt.Errorf("container ID or name required")
					}
					_, err := clientFromCtx(c).RemoveContainer(id)
					if err != nil {
						return err
					}
					printOK(fmt.Sprintf("Removed %s", id))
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
					var resp struct {
						Count int `json:"count"`
					}
					if err := mustUnmarshal(data, &resp); err != nil {
						return err
					}
					printOK(fmt.Sprintf("Removed %d container(s)", resp.Count))
					return nil
				},
			},
		},
	}
}
