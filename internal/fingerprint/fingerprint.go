package fingerprint

import (
	"math"
	"math/cmplx"
	"sort"
)

type Peak struct {
	Time int
	Freq int
}

type Hash struct {
	Hash   uint32
	Time   int
	SongID int64
}

type Match struct {
	SongID     int64
	Score      int
	Offset     int
	Confidence float64
}

const (
	sampleRate     = 44100
	fftSize        = 1024
	overlap        = 512
	peakWindowSize = 20
	fanValue       = 15

	minFreqBin = 5
	maxFreqBin = 250

	highpassCutoff = 200.0
)

func ComputeFFT(samples []float64) [][]complex128 {
	step := fftSize - overlap
	numWindows := (len(samples) - fftSize) / step
	if numWindows < 1 {
		numWindows = 1
	}

	result := make([][]complex128, numWindows)

	hann := make([]float64, fftSize)
	for i := 0; i < fftSize; i++ {
		hann[i] = 0.5 * (1 - math.Cos(2*math.Pi*float64(i)/float64(fftSize-1)))
	}

	for t := 0; t < numWindows; t++ {
		windowStart := t * step

		input := make([]complex128, fftSize)
		for i := 0; i < fftSize; i++ {
			if windowStart+i < len(samples) {
				input[i] = complex(samples[windowStart+i]*hann[i], 0)
			}
		}

		spectrum := FFT(input)
		result[t] = spectrum[:fftSize/2]
	}

	return result
}

func FFT(data []complex128) []complex128 {
	n := len(data)
	if n <= 1 {
		return data
	}

	even := make([]complex128, n/2)
	odd := make([]complex128, n/2)
	for i := 0; i < n/2; i++ {
		even[i] = data[2*i]
		odd[i] = data[2*i+1]
	}

	even = FFT(even)
	odd = FFT(odd)

	result := make([]complex128, n)
	for k := 0; k < n/2; k++ {
		t := cmplx.Exp(complex(0, -2*math.Pi*float64(k)/float64(n))) * odd[k]
		result[k] = even[k] + t
		result[k+n/2] = even[k] - t
	}
	return result
}

func Magnitudes(spectrogram [][]complex128) [][]float64 {
	rows := len(spectrogram)
	if rows == 0 {
		return nil
	}
	cols := len(spectrogram[0])

	mags := make([][]float64, rows)
	for t := 0; t < rows; t++ {
		mags[t] = make([]float64, cols)
		for f := 0; f < cols; f++ {
			mags[t][f] = cmplx.Abs(spectrogram[t][f])
		}
	}
	return mags
}

func ExtractPeaks(mags [][]float64) []Peak {
	if len(mags) == 0 {
		return nil
	}
	rows := len(mags)
	cols := len(mags[0])

	var peaks []Peak
	halfWindow := peakWindowSize / 2

	for t := halfWindow; t < rows-halfWindow; t++ {
		for f := minFreqBin; f < cols && f < maxFreqBin; f++ {
			val := mags[t][f]
			if val < 0.1 {
				continue
			}

			isMax := true
		check:
			for dt := -halfWindow; dt <= halfWindow; dt++ {
				for df := -halfWindow; df <= halfWindow; df++ {
					if dt == 0 && df == 0 {
						continue
					}
					nt := t + dt
					nf := f + df
					if nt >= 0 && nt < rows && nf >= 0 && nf < cols {
						if mags[nt][nf] >= val {
							isMax = false
							break check
						}
					}
				}
			}

			if isMax {
				peaks = append(peaks, Peak{Time: t, Freq: f})
			}
		}
	}

	return peaks
}

func ComputeHashes(peaks []Peak, songID int64) []Hash {
	sort.Slice(peaks, func(i, j int) bool {
		if peaks[i].Time != peaks[j].Time {
			return peaks[i].Time < peaks[j].Time
		}
		return peaks[i].Freq < peaks[j].Freq
	})

	var hashes []Hash

	for i := 0; i < len(peaks); i++ {
		anchor := peaks[i]
		maxTime := anchor.Time + fanValue

		for j := i + 1; j < len(peaks) && peaks[j].Time <= maxTime; j++ {
			target := peaks[j]
			dt := target.Time - anchor.Time
			if dt <= 0 {
				continue
			}

			h := hashFreqPair(anchor.Freq, target.Freq, dt)
			hashes = append(hashes, Hash{
				Hash:   h,
				Time:   anchor.Time,
				SongID: songID,
			})
		}
	}

	return hashes
}

func hashFreqPair(f1, f2, dt int) uint32 {
	return (uint32(f1&0x3FF) << 20) |
		(uint32(f2&0x3FF) << 10) |
		uint32(dt&0x3FF)
}

func MatchHashes(queryHashes []Hash, dbHashesBySong map[int64][]Hash, dbHashesByHash map[uint32][]Hash) []Match {
	var matches []Match

	type offsetCount struct {
		offset int
		count  int
	}

	for songID, songRefHashes := range dbHashesBySong {
		songHashMap := make(map[uint32][]int)
		for _, h := range songRefHashes {
			songHashMap[h.Hash] = append(songHashMap[h.Hash], h.Time)
		}

		offsetMap := make(map[int]int)
		totalMatches := 0

		for _, qh := range queryHashes {
			if times, ok := songHashMap[qh.Hash]; ok {
				for _, t := range times {
					offset := t - qh.Time
					offsetMap[offset]++
					totalMatches++
				}
			}
		}

		if totalMatches < 2 {
			continue
		}

		bestOffset := 0
		bestCount := 0
		for offset, count := range offsetMap {
			if count > bestCount {
				bestCount = count
				bestOffset = offset
			}
		}

		confidence := float64(bestCount) / math.Max(float64(len(queryHashes)), 1)
		if confidence > 1.0 {
			confidence = 1.0
		}

		matches = append(matches, Match{
			SongID:     songID,
			Score:      bestCount,
			Offset:     bestOffset,
			Confidence: confidence,
		})
	}

	sort.Slice(matches, func(i, j int) bool {
		return matches[i].Score > matches[j].Score
	})

	return matches
}
