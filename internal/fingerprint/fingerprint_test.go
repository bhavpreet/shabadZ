package fingerprint

import (
	"math"
	"math/cmplx"
	"testing"
)

func almostEqual(a, b, epsilon float64) bool {
	return math.Abs(a-b) < epsilon
}

func TestFFTIdentity(t *testing.T) {
	n := 8
	data := make([]complex128, n)
	for i := 0; i < n; i++ {
		data[i] = complex(float64(i), 0)
	}

	result := FFT(data)
	if len(result) != n {
		t.Fatalf("FFT output length %d, want %d", len(result), n)
	}

	reconstructed := FFTInverse(result)
	for i := 0; i < n; i++ {
		if !almostEqual(real(reconstructed[i]), real(data[i]), 1e-10) ||
			!almostEqual(imag(reconstructed[i]), imag(data[i]), 1e-10) {
			t.Errorf("FFT roundtrip[%d]: got (%.6f, %.6f), want (%.6f, %.6f)",
				i, real(reconstructed[i]), imag(reconstructed[i]),
				real(data[i]), imag(data[i]))
		}
	}
}

func TestFFTSineWave(t *testing.T) {
	n := 64
	data := make([]complex128, n)
	freq := 2
	for i := 0; i < n; i++ {
		data[i] = complex(math.Sin(2*math.Pi*float64(freq)*float64(i)/float64(n)), 0)
	}

	result := FFT(data)
	mags := make([]float64, n/2)
	for i := 0; i < n/2; i++ {
		mags[i] = cmplx.Abs(result[i])
	}

	peakBin := 0
	peakMag := 0.0
	for i, m := range mags {
		if m > peakMag {
			peakMag = m
			peakBin = i
		}
	}

	if peakBin != freq {
		t.Errorf("FFT peak at bin %d, want %d", peakBin, freq)
	}
}

func FFTInverse(data []complex128) []complex128 {
	n := len(data)
	conj := make([]complex128, n)
	for i, v := range data {
		conj[i] = complex(real(v), -imag(v))
	}
	result := FFT(conj)
	for i := range result {
		result[i] = complex(real(result[i])/float64(n), -imag(result[i])/float64(n))
	}
	return result
}

func TestComputeHashes(t *testing.T) {
	peaks := []Peak{
		{Time: 0, Freq: 100},
		{Time: 1, Freq: 200},
		{Time: 2, Freq: 300},
		{Time: 20, Freq: 150},
	}

	hashes := ComputeHashes(peaks, 42)
	if len(hashes) == 0 {
		t.Fatal("expected at least one hash")
	}

	for _, h := range hashes {
		if h.SongID != 42 {
			t.Errorf("hash has SongID %d, want 42", h.SongID)
		}
		if h.Hash == 0 {
			t.Error("hash value should not be zero")
		}
	}

	allDistinct := make(map[uint32]bool)
	for _, h := range hashes {
		if allDistinct[h.Hash] {
			t.Log("duplicate hash detected (may be valid if same freq pair)")
		}
		allDistinct[h.Hash] = true
	}
}

func TestHashFreqPairRoundtrip(t *testing.T) {
	tests := []struct {
		f1, f2, dt int
	}{
		{5, 10, 1},
		{100, 200, 15},
		{0, 0, 0},
		{1023, 1023, 1023},
	}

	for _, tt := range tests {
		h := hashFreqPair(tt.f1, tt.f2, tt.dt)

		gotF1 := int((h >> 20) & 0x3FF)
		gotF2 := int((h >> 10) & 0x3FF)
		gotDt := int(h & 0x3FF)

		if gotF1 != tt.f1 || gotF2 != tt.f2 || gotDt != tt.dt {
			t.Errorf("hashFreqPair(%d,%d,%d) = %d, roundtrip = (%d,%d,%d)",
				tt.f1, tt.f2, tt.dt, h, gotF1, gotF2, gotDt)
		}
	}
}

func TestMatchHashes(t *testing.T) {
	dbHashes := []Hash{
		{Hash: 1, Time: 10, SongID: 1},
		{Hash: 2, Time: 20, SongID: 1},
		{Hash: 3, Time: 30, SongID: 1},
		{Hash: 1, Time: 100, SongID: 2},
	}

	queryHashes := []Hash{
		{Hash: 1, Time: 0},
		{Hash: 2, Time: 10},
		{Hash: 3, Time: 20},
	}

	songHashes := map[int64][]Hash{
		1: dbHashes[:3],
		2: dbHashes[3:],
	}
	songHashMap := map[uint32][]Hash{
		1: {{Hash: 1, Time: 10}, {Hash: 1, Time: 100}},
		2: {{Hash: 2, Time: 20}},
		3: {{Hash: 3, Time: 30}},
	}

	matches := MatchHashes(queryHashes, songHashes, songHashMap)

	if len(matches) == 0 {
		t.Fatal("expected at least one match")
	}

	if matches[0].SongID != 1 {
		t.Errorf("top match is song %d, want 1", matches[0].SongID)
	}

	if matches[0].Score < 2 {
		t.Errorf("top match score %d, want >=2", matches[0].Score)
	}
}

func TestMagnitudes(t *testing.T) {
	spectrogram := [][]complex128{
		{complex(3, 4), complex(0, 1)},
		{complex(1, 0), complex(12, 5)},
	}

	mags := Magnitudes(spectrogram)
	if len(mags) != 2 || len(mags[0]) != 2 {
		t.Fatalf("magnitudes shape mismatch: got %dx%d", len(mags), len(mags[0]))
	}

	expected := []float64{5, 1, 1, 13}
	idx := 0
	for i := 0; i < 2; i++ {
		for j := 0; j < 2; j++ {
			if !almostEqual(mags[i][j], expected[idx], 1e-10) {
				t.Errorf("mags[%d][%d] = %.6f, want %.6f", i, j, mags[i][j], expected[idx])
			}
			idx++
		}
	}
}

func TestExtractPeaks(t *testing.T) {
	cols := 100
	rows := 50
	mags := make([][]float64, rows)
	for i := 0; i < rows; i++ {
		mags[i] = make([]float64, cols)
	}

	mags[10][50] = 10.0
	mags[30][80] = 15.0
	mags[25][5] = 8.0

	peaks := ExtractPeaks(mags)

	if len(peaks) < 2 {
		t.Fatalf("expected at least 2 peaks, got %d", len(peaks))
	}

	found := false
	for _, p := range peaks {
		if p.Time == 10 && p.Freq == 50 {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected peak at (10, 50), got peaks: %v", peaks)
	}
}
