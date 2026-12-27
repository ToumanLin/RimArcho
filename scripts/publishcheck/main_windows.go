// Command publishcheck verifies the staged publisher library without loading it.
package main

import (
	"debug/pe"
	"fmt"
	"os"

	"github.com/ToumanLin/RimArcho/internal/steamworks"
)

func main() {
	if len(os.Args) != 2 {
		panic("publishcheck PATH_TO_STEAM_API64_DLL")
	}
	path := os.Args[1]
	if err := steamworks.CheckLib(path); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	f, err := pe.Open(path)
	if err != nil || f.Machine != pe.IMAGE_FILE_MACHINE_AMD64 || f.Characteristics&pe.IMAGE_FILE_DLL == 0 {
		fmt.Fprintln(os.Stderr, "expected an x64 Steam API DLL")
		os.Exit(1)
	}
	f.Close()
}
