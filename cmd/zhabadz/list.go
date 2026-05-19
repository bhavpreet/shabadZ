package main

import (
	"fmt"
	"os"
	"text/tabwriter"

	"github.com/bhav-agarwal/zhabadz/internal/db"
)

func cmdList(database *db.DB) {
	shabads, err := database.ListShabads()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error listing shabads: %v\n", err)
		os.Exit(1)
	}

	if len(shabads) == 0 {
		fmt.Println("No shabads in the library.")
		return
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 3, ' ', 0)
	fmt.Fprintf(w, "ID\tTitle\tRaag\tWriter\tDuration\tFingerprints\n")
	fmt.Fprintf(w, "--\t-----\t----\t------\t--------\t-------------\n")

	for _, s := range shabads {
		count, err := database.GetFingerprintCount(s.ID)
		fpCount := "?"
		if err == nil {
			fpCount = fmt.Sprintf("%d", count)
		}
		fmt.Fprintf(w, "%d\t%s\t%s\t%s\t%.1fs\t%s\n", s.ID, s.Title, s.Raag, s.Writer, s.Duration, fpCount)
	}
	w.Flush()
}
