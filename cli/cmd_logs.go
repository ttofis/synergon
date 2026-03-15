package main

import (
	"fmt"
	"strconv"

	"github.com/urfave/cli/v2"
)

func logsCommand() *cli.Command {
	return &cli.Command{
		Name:  "logs",
		Usage: "View container execution logs",
		Flags: []cli.Flag{
			&cli.IntFlag{Name: "limit", Aliases: []string{"n"}, Value: 50, Usage: "Max number of logs (max 1000)"},
			&cli.StringFlag{Name: "environment", Aliases: []string{"e"}, Usage: "Filter by environment"},
			&cli.Int64Flag{Name: "before", Usage: "Return logs before this ID (cursor pagination)"},
		},
		Action: func(c *cli.Context) error {
			data, err := clientFromCtx(c).Logs(c.Int("limit"), c.String("environment"), c.Int64("before"))
			if err != nil {
				return err
			}
			var logs []struct {
				ID          int64   `json:"id"`
				ContainerID string  `json:"container_id"`
				Name        string  `json:"name"`
				Image       string  `json:"image"`
				Environment string  `json:"environment"`
				StartedAt   string  `json:"started_at"`
				DurationSec float64 `json:"duration_sec"`
				ExitCode    *int    `json:"exit_code"`
			}
			if err := mustUnmarshal(data, &logs); err != nil {
				return err
			}
			rows := make([][]string, len(logs))
			for i, l := range logs {
				name := l.Name
				if name == "" {
					name = truncate(l.ContainerID, 12)
				}
				exit := "-"
				if l.ExitCode != nil {
					exit = strconv.Itoa(*l.ExitCode)
				}
				dur := "-"
				if l.DurationSec > 0 {
					dur = fmt.Sprintf("%.1fs", l.DurationSec)
				}
				rows[i] = []string{
					fmt.Sprintf("%d", l.ID),
					name,
					l.Image,
					l.Environment,
					fmtTime(l.StartedAt),
					dur,
					exit,
				}
			}
			printTable([]string{"ID", "NAME", "IMAGE", "ENVIRONMENT", "STARTED", "DURATION", "EXIT"}, rows)
			return nil
		},
		Subcommands: []*cli.Command{
			{
				Name:      "output",
				Usage:     "View captured stdout/stderr for a container log entry",
				ArgsUsage: "<log-id>",
				Action: func(c *cli.Context) error {
					if c.NArg() < 1 {
						return cli.Exit("log ID is required", 1)
					}
					id, err := strconv.Atoi(c.Args().First())
					if err != nil {
						return cli.Exit("invalid log ID", 1)
					}
					data, err := clientFromCtx(c).LogOutput(id)
					if err != nil {
						return err
					}
					var resp struct {
						Stdout string `json:"stdout"`
						Stderr string `json:"stderr"`
					}
					if err := mustUnmarshal(data, &resp); err != nil {
						return err
					}
					if resp.Stdout == "" && resp.Stderr == "" {
						fmt.Println("No output captured.")
						return nil
					}
					if resp.Stderr != "" {
						fmt.Println("===STDERR===")
						fmt.Println(resp.Stderr)
					}
					fmt.Println("===STDOUT===")
					if resp.Stdout != "" {
						fmt.Println(resp.Stdout)
					}
					return nil
				},
			},
		},
	}
}
