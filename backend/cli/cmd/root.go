package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

var baseURL string
var rootCmd = &cobra.Command{
	Use:   "forge",
	Short: "Mini-Forge CLI",
	Run: func(cmd *cobra.Command, args []string) {
		fmt.Print(banner)
		fmt.Println()
		cmd.Help()
	},
}

const banner = `
  ______ ____  _____   ____ ______
 |  ____/ __ \|  __ \ / ____|  ____|
 | |__ | |  | | |__) | |  __| |__
 |  __|| |  | |  _  /| | |_ |  __|
 | |   | |__| | | \ \| |__| | |____
 |_|    \____/|_|  \_\\_____|______|

  🔥 Mini-Forge — Ship services. Watch them stay healthy.
`

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

func init() {
	baseURL = os.Getenv("MINI_FORGE_URL")
	if baseURL == "" {
		baseURL = "http://YOUR-VM-IP:8080"
	}
	rootCmd.PersistentFlags().StringVar(&baseURL, "url", baseURL, "Mini-Forge backend URL")
}
