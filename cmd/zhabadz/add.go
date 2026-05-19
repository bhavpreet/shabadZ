package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/bhav-agarwal/zhabadz/internal/audio"
	"github.com/bhav-agarwal/zhabadz/internal/db"
	"github.com/bhav-agarwal/zhabadz/internal/fingerprint"
)

func cmdAdd(database *db.DB, args []string) {
	fs := flag.NewFlagSet("add", flag.ExitOnError)
	title := fs.String("title", "", "Title of the shabad")
	raag := fs.String("raag", "", "Raag (raga) of the shabad")
	writer := fs.String("writer", "", "Writer/composer of the shabad")
	fs.Parse(args)

	audioPath := fs.Arg(0)
	if audioPath == "" {
		fmt.Fprintln(os.Stderr, "error: audio file path is required")
		os.Exit(1)
	}
	if *title == "" {
		fmt.Fprintln(os.Stderr, "error: --title is required")
		os.Exit(1)
	}

	fmt.Printf("Reading audio: %s\n", audioPath)
	decoder, err := audio.ReadWAV(audioPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error reading audio: %v\n", err)
		os.Exit(1)
	}

	duration := decoder.Duration()
	fmt.Printf("Duration: %.2f seconds, Sample rate: %d Hz\n", duration, decoder.SampleRate())

	decoder.Resample(fingerprint.SampleRate())
	decoder.ApplyHighpass(fingerprint.HighpassCutoff())

	fmt.Println("Computing fingerprints...")
	spectrogram := fingerprint.ComputeFFT(decoder.Samples())
	mags := fingerprint.Magnitudes(spectrogram)
	peaks := fingerprint.ExtractPeaks(mags)
	fmt.Printf("Found %d peaks\n", len(peaks))

	shabadID, err := database.AddShabad(*title, *raag, *writer, duration, audioPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error saving shabad: %v\n", err)
		os.Exit(1)
	}

	hashes := fingerprint.ComputeHashes(peaks, shabadID)
	fmt.Printf("Computed %d hash fingerprints\n", len(hashes))

	dbEntries := make([]db.HashEntry, len(hashes))
	for i, h := range hashes {
		dbEntries[i] = db.HashEntry{Hash: h.Hash, Offset: h.Time}
	}

	if err := database.InsertFingerprints(shabadID, dbEntries); err != nil {
		fmt.Fprintf(os.Stderr, "error saving fingerprints: %v\n", err)
		database.DeleteShabad(shabadID)
		os.Exit(1)
	}

	fmt.Printf("Added shabad #%d: %s\n", shabadID, *title)
}
