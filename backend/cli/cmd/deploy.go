package cmd

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/spf13/cobra"
)

var deployCmd = &cobra.Command{
	Use:   "deploy <service> <version>",
	Short: "Deploy a service version",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		name, version := args[0], args[1]
		payload, _ := json.Marshal(map[string]string{
			"version":     version,
			"deployed_by": "forge-cli",
		})
		req, err := http.NewRequest("POST",
			baseURL+"/api/v1/services/"+name+"/deployments",
			bytes.NewReader(payload))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Team", "platform")
		req.Header.Set("Idempotency-Key", fmt.Sprintf("forge-cli-%s-%s", name, version))
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		fmt.Fprintf(cmd.OutOrStdout(), "status: %s\n%s\n", resp.Status, string(body))
		return nil
	},
}

func init() {
	rootCmd.AddCommand(deployCmd)
}
