package main

import (
	"strconv"

	"github.com/urfave/cli/v2"
)

func logsCommand() *cli.Command {
	return &cli.Command{
		Name:  "logs",
		Usage: "View container execution logs",
		Flags: []cli.Flag{
			&cli.IntFlag{Name: "limit", Aliases: []string{"n"}, Value: 50, Usage: "Max number of logs"},
			&cli.StringFlag{Name: "environment", Aliases: []string{"e"}, Usage: "Filter by environment"},
		},
		Action: func(c *cli.Context) error {
			data, err := clientFromCtx(c).Logs(c.Int("limit"), c.String("environment"))
			if err != nil {
				return err
			}
			printJSON(data)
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
					printJSON(data)
					return nil
				},
			},
		},
	}
}
