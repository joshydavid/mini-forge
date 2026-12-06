package cmd

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/olekukonko/tablewriter"
	"github.com/spf13/cobra"
)

type Service struct {
	ID            int    `json:"id"`
	Name          string `json:"name"`
	OwnerTeam     string `json:"owner_team"`
	LatestVersion string `json:"latest_version"`
	LatestStatus  string `json:"latest_status"`
}

var servicesCmd = &cobra.Command{
	Use:   "services",
	Short: "List services",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		req, err := http.NewRequest("GET", baseURL+"/api/v1/services", nil)
		if err != nil {
			return err
		}
		req.Header.Set("X-Team", "platform")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()

		var services []Service
		if err := json.NewDecoder(resp.Body).Decode(&services); err != nil {
			return err
		}

		out := cmd.OutOrStdout()
		if len(services) == 0 {
			fmt.Fprintln(out, "No services yet.")
			return nil
		}

		table := tablewriter.NewTable(out)
		table.Header("Name", "Team", "Version", "Status")
		for _, s := range services {
			status := s.LatestStatus
			if status == "healthy" {
				status = "✓ healthy"
			}
			table.Append(s.Name, s.OwnerTeam, s.LatestVersion, status)
		}
		table.Render()
		return nil
	},
}

func init() {
	rootCmd.AddCommand(servicesCmd)
}
