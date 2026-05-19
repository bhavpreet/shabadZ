package main

import (
	"fmt"
	"os"

	"github.com/bhav-agarwal/zhabadz/internal/audio"
	"github.com/bhav-agarwal/zhabadz/internal/db"
	"github.com/bhav-agarwal/zhabadz/internal/fingerprint"
)

func cmdRecognize(database *db.DB, args []string) {
	if len(args) < 1 {
		fmt.Fprintln(os.Stderr, "error: audio file path is required")
		fmt.Fprintln(os.Stderr, "Usage: zhabadz recognize <audio-file>")
		os.Exit(1)
	}

	audioPath := args[0]

	fmt.Printf("Reading audio: %s\n", audioPath)
	decoder, err := audio.ReadWAV(audioPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error reading audio: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Duration: %.2f seconds\n", decoder.Duration())

	decoder.Resample(fingerprint.SampleRate())
	decoder.ApplyHighpass(fingerprint.HighpassCutoff())

	fmt.Println("Computing fingerprints...")
	spectrogram := fingerprint.ComputeFFT(decoder.Samples())
	mags := fingerprint.Magnitudes(spectrogram)
	peaks := fingerprint.ExtractPeaks(mags)
	fmt.Printf("Found %d peaks\n", len(peaks))

	queryHashes := fingerprint.ComputeHashes(peaks, 0)
	fmt.Printf("Computed %d query hashes\n", len(queryHashes))

	uniqueHashes := make(map[uint32]bool)
	for _, h := range queryHashes {
		uniqueHashes[h.Hash] = true
	}

	hashList := make([]uint32, 0, len(uniqueHashes))
	for h := range uniqueHashes {
		hashList = append(hashList, h)
	}

	dbResults, err := database.GetFingerprintsByHash(hashList)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error querying fingerprints: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Found %d matching database entries\n", len(dbResults))

	songHashes := make(map[int64][]fingerprint.Hash)
	songHashMap := make(map[uint32][]fingerprint.Hash)
	for _, fh := range dbResults {
		h := fingerprint.Hash{Hash: fh.HashValue, Time: fh.Offset}
		songHashes[fh.ShabadID] = append(songHashes[fh.ShabadID], h)
		songHashMap[fh.HashValue] = append(songHashMap[fh.HashValue], h)
	}

	matches := fingerprint.MatchHashes(queryHashes, songHashes, songHashMap)

	if len(matches) == 0 {
		fmt.Println("\nNo matches found.")
		return
	}

	fmt.Printf("\nTop matches:\n")
	for i, m := range matches {
		if i >= 5 {
			break
		}
		shabad, err := database.GetShabad(m.SongID)
		if err != nil {
			continue
		}
		confidence := m.Confidence * 100
		fmt.Printf("  #%d: %s (confidence: %.1f%%, score: %d)\n", i+1, shabad.Title, confidence, m.Score)
	}
}
