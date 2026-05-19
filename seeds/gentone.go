package main

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
)

func main() {
	if len(os.Args) < 4 {
		fmt.Println("Usage: gentone <output-dir> <filename.wav> <freq1> [freq2 ...]")
		fmt.Println("Generates a WAV file with a mix of sine tones for testing.")
		os.Exit(1)
	}

	outDir := os.Args[1]
	filename := os.Args[2]
	freqs := make([]float64, 0)
	for _, s := range os.Args[3:] {
		var f float64
		fmt.Sscanf(s, "%f", &f)
		freqs = append(freqs, f)
	}

	if len(freqs) == 0 {
		freqs = []float64{440}
	}

	sampleRate := 44100
	duration := 10
	numSamples := sampleRate * duration
	numChannels := 1
	bitsPerSample := 16

	os.MkdirAll(outDir, 0755)
	path := filepath.Join(outDir, filename)
	f, err := os.Create(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "create: %v\n", err)
		os.Exit(1)
	}
	defer f.Close()

	dataSize := numSamples * numChannels * bitsPerSample / 8
	fileSize := 36 + dataSize

	writeStr := func(s string) { f.Write([]byte(s)) }
	writeLE := func(v interface{}) { binary.Write(f, binary.LittleEndian, v) }

	writeStr("RIFF")
	writeLE(uint32(fileSize))
	writeStr("WAVE")
	writeStr("fmt ")
	writeLE(uint32(16))
	writeLE(uint16(1))
	writeLE(uint16(numChannels))
	writeLE(uint32(sampleRate))
	writeLE(uint32(sampleRate * numChannels * bitsPerSample / 8))
	writeLE(uint16(numChannels * bitsPerSample / 8))
	writeLE(uint16(bitsPerSample))
	writeStr("data")
	writeLE(uint32(dataSize))

	amplitude := 0.7 * 32767
	for i := 0; i < numSamples; i++ {
		t := float64(i) / float64(sampleRate)
		var sample float64
		for _, freq := range freqs {
			sample += math.Sin(2 * math.Pi * freq * t)
		}
		sample /= float64(len(freqs))
		sample *= amplitude
		writeLE(int16(sample))
	}

	fmt.Printf("Generated %s (%.1f seconds)\n", path, float64(duration))
	return
}
