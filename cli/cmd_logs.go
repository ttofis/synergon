package main

import "github.com/urfave/cli/v2"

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
	}
}
