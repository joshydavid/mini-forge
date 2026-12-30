// Command probe deliberately fails readiness for the isolated live workflow.
package main

import (
	"fmt"
	"net/http"
	"os"
	"strings"
)

func main() {
	v := os.Getenv("APP_VERSION")
	host, _ := os.Hostname()
	canary := strings.Contains(host, "-canary-")
	fail := strings.HasSuffix(v, ".4") && !canary || strings.HasSuffix(v, ".5") && canary
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if fail {
			w.WriteHeader(503)
		}
		fmt.Fprintln(w, v)
	})
	panic(http.ListenAndServe(":8080", nil))
}
