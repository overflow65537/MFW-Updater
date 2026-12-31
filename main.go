// SPDX-License-Identifier: MIT
package main

import (
	"fmt"
	"os"

	"github.com/overflow65537/MFW-Updater/internal/updater"
)

var version = "dev"

func main() {
	if err := updater.Run(os.Args[1:], version); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
