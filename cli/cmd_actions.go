package main

import (
	"fmt"

	"github.com/urfave/cli/v2"
)

func actionsCommand() *cli.Command {
	return &cli.Command{
		Name:  "actions",
		Usage: "View API action audit log",
		Flags: []cli.Flag{
			&cli.IntFlag{Name: "limit", Aliases: []string{"n"}, Value: 50, Usage: "Max number of actions (max 1000)"},
			&cli.StringFlag{Name: "environment", Aliases: []string{"e"}, Usage: "Filter by environment"},
			&cli.Int64Flag{Name: "before", Usage: "Return actions before this ID (cursor pagination)"},
		},
		Action: func(c *cli.Context) error {
			data, err := clientFromCtx(c).Actions(c.Int("limit"), c.String("environment"), c.Int64("before"))
			if err != nil {
				return err
			}
			var actions []struct {
				ID          int64  `json:"id"`
				Action      string `json:"action"`
				Detail      string `json:"detail"`
				IP          string `json:"ip"`
				Environment string `json:"environment"`
				CreatedAt   string `json:"created_at"`
			}
			if err := mustUnmarshal(data, &actions); err != nil {
				return err
			}
			rows := make([][]string, len(actions))
			for i, a := range actions {
				rows[i] = []string{
					fmt.Sprintf("%d", a.ID),
					a.Action,
					truncate(a.Detail, 40),
					a.Environment,
					a.IP,
					fmtTime(a.CreatedAt),
				}
			}
			printTable([]string{"ID", "ACTION", "DETAIL", "ENVIRONMENT", "IP", "TIME"}, rows)
			return nil
		},
	}
}
