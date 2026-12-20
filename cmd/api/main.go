// Command api runs the Şirket Karnesi HTTP service.
package main

import (
	"fmt"
	"os"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/config"
)

func main() {
	if _, err := config.Load(os.LookupEnv); err != nil {
		fmt.Fprintln(os.Stderr, "api:", err)
		os.Exit(1)
	}
}
