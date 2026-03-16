package main

import (
	"fmt"
	"strings"

	"github.com/urfave/cli/v2"
)

func cronsCommand() *cli.Command {
	return &cli.Command{
		Name:    "crons",
		Aliases: []string{"cron"},
		Usage:   "Manage cron jobs",
		Subcommands: []*cli.Command{
			{
				Name:    "list",
				Aliases: []string{"ls"},
				Usage:   "List cron jobs (sorted by next run time)",
				Action: func(c *cli.Context) error {
					data, err := clientFromCtx(c).ListCrons()
					if err != nil {
						return err
					}
					var jobs []struct {
						ID          int64   `json:"id"`
						Name        string  `json:"name"`
						Schedule    string  `json:"schedule"`
						IntervalSec int     `json:"interval_sec"`
						Image       string  `json:"image"`
						Environment string  `json:"environment"`
						MemoryMB    int64   `json:"memory_mb"`
						CPUs        int64   `json:"cpus"`
						Pool        string  `json:"pool"`
						Force       bool    `json:"force"`
						LastRunAt   *string `json:"last_run_at"`
						NextRunAt   string  `json:"next_run_at"`
					}
					if err := mustUnmarshal(data, &jobs); err != nil {
						return err
					}
					rows := make([][]string, len(jobs))
					for i, j := range jobs {
						sched := j.Schedule
						if sched == "" {
							sched = fmt.Sprintf("every %s", fmtInterval(j.IntervalSec))
						}
						forceStr := ""
						if j.Force {
							forceStr = "yes"
						}
						lastRun := "-"
						if j.LastRunAt != nil {
							lastRun = fmtTime(*j.LastRunAt)
						}
						rows[i] = []string{
							j.Name,
							j.Image,
							sched,
							j.Environment,
							j.Pool,
							fmt.Sprintf("%d", j.CPUs),
							fmt.Sprintf("%d", j.MemoryMB),
							forceStr,
							lastRun,
							fmtTime(j.NextRunAt),
						}
					}
					printTable([]string{"NAME", "IMAGE", "SCHEDULE", "ENVIRONMENT", "POOL", "CPUS", "MEMORY", "FORCE", "LAST RUN", "NEXT RUN"}, rows)
					return nil
				},
			},
			{
				Name:      "add",
				Usage:     "Add a cron job",
				ArgsUsage: "<name> <image> [-- command ...]",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "schedule", Aliases: []string{"s"}, Usage: "Cron expression (e.g. \"*/5 * * * *\")"},
					&cli.StringFlag{Name: "interval", Aliases: []string{"i"}, Usage: "Run interval (e.g. \"5m\", \"2h\", \"30s\")"},
					&cli.StringFlag{Name: "environment", Aliases: []string{"e"}, Usage: "Environment name"},
					&cli.IntFlag{Name: "timeout", Usage: "Timeout in seconds (0 = none)"},
					&cli.Int64Flag{Name: "memory", Aliases: []string{"m"}, Required: true, Usage: "Memory in MB"},
					&cli.Int64Flag{Name: "cpus", Required: true, Usage: "Number of CPUs"},
					&cli.StringFlag{Name: "pool", Usage: "Resource pool: \"dedicated\" (default) or \"shared\""},
					&cli.BoolFlag{Name: "force", Aliases: []string{"f"}, Usage: "Skip resource checks when running"},
				},
				Action: func(c *cli.Context) error {
					name := c.Args().First()
					if name == "" {
						return fmt.Errorf("cron name required")
					}
					image := c.Args().Get(1)
					if image == "" {
						return fmt.Errorf("image required")
					}
					if c.String("schedule") == "" && c.String("interval") == "" {
						return fmt.Errorf("--schedule or --interval is required")
					}
					if c.String("schedule") != "" && c.String("interval") != "" {
						return fmt.Errorf("provide --schedule or --interval, not both")
					}

					var cmd []string
					if c.NArg() > 2 {
						rest := c.Args().Slice()[2:]
						if rest[0] == "--" {
							rest = rest[1:]
						}
						cmd = rest
					}

					data, err := clientFromCtx(c).CreateCron(CronCreateRequest{
						Name:        name,
						Schedule:    c.String("schedule"),
						Interval:    c.String("interval"),
						Image:       image,
						Command:     cmd,
						Environment: c.String("environment"),
						TimeoutSec:  c.Int("timeout"),
						MemoryMB:    c.Int64("memory"),
						CPUs:        c.Int64("cpus"),
						Pool:        c.String("pool"),
						Force:       c.Bool("force"),
					})
					if err != nil {
						return err
					}
					var resp struct {
						Name      string `json:"name"`
						NextRunAt string `json:"next_run_at"`
					}
					if err := mustUnmarshal(data, &resp); err != nil {
						return err
					}
					printKV(
						"Name", resp.Name,
						"Next Run", fmtTime(resp.NextRunAt),
					)
					return nil
				},
			},
			{
				Name:      "remove",
				Aliases:   []string{"rm"},
				Usage:     "Remove a cron job",
				ArgsUsage: "<name>",
				Action: func(c *cli.Context) error {
					name := c.Args().First()
					if name == "" {
						return fmt.Errorf("cron name required")
					}
					_, err := clientFromCtx(c).DeleteCron(name)
					if err != nil {
						return err
					}
					printOK(fmt.Sprintf("Removed cron %s", name))
					return nil
				},
			},
			{
				Name:  "set-next",
				Usage: "Set the next run time for a cron job",
				Description: `Time can be a timestamp (UTC) or a duration from now.

  Timestamps (implied next occurrence):
    45                next :45 of the current/next hour
    14-30             next 14:30
    20-14-30          next 20th at 14:30
    03-20-14-30       next March 20th at 14:30
    2026-03-20-14-30  exact date and time

  Durations (from now):
    30s, 5m, 2h, 1h30m
    "5 minutes", "2 hours"`,
				ArgsUsage: "<name> <time>",
				Action: func(c *cli.Context) error {
					name := c.Args().First()
					if name == "" {
						return fmt.Errorf("cron name required")
					}
					timeStr := c.Args().Get(1)
					if timeStr == "" {
						return fmt.Errorf("time required (e.g. \"14-30\", \"2026-03-20-14-30\", \"5m\", \"2h\")")
					}
					// Join remaining args in case duration has spaces like "5 minutes"
					if c.NArg() > 2 {
						timeStr = strings.Join(c.Args().Slice()[1:], " ")
					}
					data, err := clientFromCtx(c).SetCronNext(name, timeStr)
					if err != nil {
						return err
					}
					var resp struct {
						Name      string `json:"name"`
						NextRunAt string `json:"next_run_at"`
					}
					if err := mustUnmarshal(data, &resp); err != nil {
						return err
					}
					printKV(
						"Name", resp.Name,
						"Next Run", fmtTime(resp.NextRunAt),
					)
					return nil
				},
			},
		},
	}
}

// fmtInterval formats seconds into a human-readable duration string.
func fmtInterval(secs int) string {
	if secs <= 0 {
		return "-"
	}
	h := secs / 3600
	m := (secs % 3600) / 60
	s := secs % 60
	var parts []string
	if h > 0 {
		parts = append(parts, fmt.Sprintf("%dh", h))
	}
	if m > 0 {
		parts = append(parts, fmt.Sprintf("%dm", m))
	}
	if s > 0 {
		parts = append(parts, fmt.Sprintf("%ds", s))
	}
	if len(parts) == 0 {
		return "0s"
	}
	return strings.Join(parts, "")
}
