package main

import (
	"fmt"

	"github.com/urfave/cli/v2"
)

func statusCommand() *cli.Command {
	return &cli.Command{
		Name:  "status",
		Usage: "Show server resource allocation status",
		Action: func(c *cli.Context) error {
			data, err := clientFromCtx(c).Status()
			if err != nil {
				return err
			}
			var s struct {
				TotalCPUs             int64 `json:"total_cpus"`
				TotalMemMB            int64 `json:"total_mem_mb"`
				DedicatedCPUs         int64 `json:"dedicated_cpus"`
				DedicatedCPUsAlloc    int64 `json:"dedicated_cpus_allocated"`
				SharedCPUs            int64 `json:"shared_cpus"`
				SharedCPUsAlloc       int64 `json:"shared_cpus_allocated"`
				SharedCoresPerCore    int64 `json:"shared_cores_per_core"`
				PhysicalCoresUsed     int64 `json:"physical_cores_used"`
				DedicatedMemMB        int64 `json:"dedicated_mem_mb"`
				DedicatedMemMBAlloc   int64 `json:"dedicated_mem_mb_allocated"`
				SharedMemMB           int64 `json:"shared_mem_mb"`
				SharedMemMBAlloc      int64 `json:"shared_mem_mb_allocated"`
				Running               int   `json:"running"`
				MaxContainers         int   `json:"max_containers"`
			}
			if err := mustUnmarshal(data, &s); err != nil {
				return err
			}

			maxStr := "unlimited"
			if s.MaxContainers > 0 {
				maxStr = fmt.Sprintf("%d", s.MaxContainers)
			}

			printKV(
				"Running containers", fmt.Sprintf("%d / %s", s.Running, maxStr),
				"Total CPUs", fmt.Sprintf("%d", s.TotalCPUs),
				"Physical cores used", fmt.Sprintf("%d / %d", s.PhysicalCoresUsed, s.TotalCPUs),
				"Total memory", fmt.Sprintf("%d MB", s.TotalMemMB),
				"Dedicated CPUs", fmt.Sprintf("%d / %d used", s.DedicatedCPUsAlloc, s.DedicatedCPUs),
				"Dedicated memory", fmt.Sprintf("%d / %d MB used", s.DedicatedMemMBAlloc, s.DedicatedMemMB),
				"Shared CPUs", fmt.Sprintf("%d / %d used (%d per core)", s.SharedCPUsAlloc, s.SharedCPUs, s.SharedCoresPerCore),
				"Shared memory", fmt.Sprintf("%d / %d MB used", s.SharedMemMBAlloc, s.SharedMemMB),
			)
			return nil
		},
	}
}
