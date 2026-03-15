package main

import "github.com/urfave/cli/v2"

func actionsCommand() *cli.Command {
	return &cli.Command{
		Name:  "actions",
		Usage: "View API action audit log",
		Flags: []cli.Flag{
			&cli.IntFlag{Name: "limit", Aliases: []string{"n"}, Value: 50, Usage: "Max number of actions"},
			&cli.StringFlag{Name: "environment", Aliases: []string{"e"}, Usage: "Filter by environment"},
		},
		Action: func(c *cli.Context) error {
			data, err := clientFromCtx(c).Actions(c.Int("limit"), c.String("environment"))
			if err != nil {
				return err
			}
			printJSON(data)
			return nil
		},
	}
}
