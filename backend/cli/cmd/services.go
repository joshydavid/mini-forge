package cmd

import (
	"encoding/json"
	"fmt"
	"net/http"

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

		fmt.Fprintf(out, "%-15s %-30s %-10s %-10s\n", "NAME", "TEAM", "VERSION", "STATUS")
		for _, s := range services {
			status := s.LatestStatus
			if status == "healthy" {
				status = "✓ healthy"
			}
			fmt.Fprintf(out, "%-15s %-30s %-10s %-10s\n",
				s.Name, s.OwnerTeam, s.LatestVersion, status)
		}
		return nil
	},
}

func init() {
	rootCmd.AddCommand(servicesCmd)
}
