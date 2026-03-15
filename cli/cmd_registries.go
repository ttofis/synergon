package main

import (
	"fmt"

	"github.com/urfave/cli/v2"
)

func registriesCommand() *cli.Command {
	return &cli.Command{
		Name:    "registries",
		Aliases: []string{"reg"},
		Usage:   "Manage registry credentials",
		Subcommands: []*cli.Command{
			{
				Name:    "list",
				Aliases: []string{"ls"},
				Usage:   "List configured registries",
				Action: func(c *cli.Context) error {
					data, err := clientFromCtx(c).ListRegistries()
					if err != nil {
						return err
					}
					var resp struct {
						Registries []string `json:"registries"`
					}
					if err := mustUnmarshal(data, &resp); err != nil {
						return err
					}
					if len(resp.Registries) == 0 {
						fmt.Println("No registries configured.")
						return nil
					}
					for _, r := range resp.Registries {
						fmt.Println(r)
					}
					return nil
				},
			},
			{
				Name:      "add",
				Usage:     "Add or update registry credentials",
				ArgsUsage: "<host>",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "username", Aliases: []string{"u"}, Usage: "Username"},
					&cli.StringFlag{Name: "password", Aliases: []string{"p"}, Usage: "Password"},
					&cli.StringFlag{Name: "identity-token", Usage: "Identity token"},
					&cli.StringFlag{Name: "registry-token", Usage: "Registry token"},
				},
				Action: func(c *cli.Context) error {
					host := c.Args().First()
					if host == "" {
						return fmt.Errorf("registry host required (e.g. ghcr.io)")
					}
					_, err := clientFromCtx(c).AddRegistry(RegistryAddRequest{
						Host:          host,
						Username:      c.String("username"),
						Password:      c.String("password"),
						IdentityToken: c.String("identity-token"),
						RegistryToken: c.String("registry-token"),
					})
					if err != nil {
						return err
					}
					printOK(fmt.Sprintf("Saved credentials for %s", host))
					return nil
				},
			},
			{
				Name:      "remove",
				Aliases:   []string{"rm"},
				Usage:     "Remove registry credentials",
				ArgsUsage: "<host>",
				Action: func(c *cli.Context) error {
					host := c.Args().First()
					if host == "" {
						return fmt.Errorf("registry host required")
					}
					_, err := clientFromCtx(c).RemoveRegistry(host)
					if err != nil {
						return err
					}
					printOK(fmt.Sprintf("Removed credentials for %s", host))
					return nil
				},
			},
		},
	}
}
