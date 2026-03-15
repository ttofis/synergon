package main

import "github.com/urfave/cli/v2"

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
					printJSON(data)
					return nil
				},
			},
			{
				Name:  "add",
				Usage: "Add or update registry credentials",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "host", Required: true, Usage: "Registry host (e.g. ghcr.io)"},
					&cli.StringFlag{Name: "username", Aliases: []string{"u"}, Usage: "Username"},
					&cli.StringFlag{Name: "password", Aliases: []string{"p"}, Usage: "Password"},
					&cli.StringFlag{Name: "identity-token", Usage: "Identity token"},
					&cli.StringFlag{Name: "registry-token", Usage: "Registry token"},
				},
				Action: func(c *cli.Context) error {
					data, err := clientFromCtx(c).AddRegistry(RegistryAddRequest{
						Host:          c.String("host"),
						Username:      c.String("username"),
						Password:      c.String("password"),
						IdentityToken: c.String("identity-token"),
						RegistryToken: c.String("registry-token"),
					})
					if err != nil {
						return err
					}
					printJSON(data)
					return nil
				},
			},
			{
				Name:    "remove",
				Aliases: []string{"rm"},
				Usage:   "Remove registry credentials",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "host", Required: true, Usage: "Registry host"},
				},
				Action: func(c *cli.Context) error {
					data, err := clientFromCtx(c).RemoveRegistry(c.String("host"))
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
