package main

import (
	"fmt"

	"github.com/urfave/cli/v2"
)

func healthzCommand() *cli.Command {
	return &cli.Command{
		Name:  "healthz",
		Usage: "Check if the server is reachable (unauthenticated)",
		Action: func(c *cli.Context) error {
			data, err := clientFromCtx(c).Healthz()
			if err != nil {
				return err
			}
			var resp struct {
				Status string `json:"status"`
			}
			if err := mustUnmarshal(data, &resp); err != nil {
				return err
			}
			fmt.Println(resp.Status)
			return nil
		},
	}
}
