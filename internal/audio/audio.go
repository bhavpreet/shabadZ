package audio

import (
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os"
)

type SampleFormat int

const (
	FormatU8    SampleFormat = iota
	FormatS16LE
	FormatS32LE
	FormatF32LE
)

type Info struct {
	SampleRate    int
	NumChannels   int
	BitsPerSample int
	NumSamples    int64
	Duration      float64
}

type Decoder struct {
	info    Info
	samples []float64
}

func ReadWAV(path string) (*Decoder, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open wav: %w", err)
	}
	defer f.Close()
	return DecodeWAV(f)
}

func DecodeWAV(r io.ReadSeeker) (*Decoder, error) {
	var d Decoder

	var riff [4]byte
	if _, err := io.ReadFull(r, riff[:]); err != nil {
		return nil, fmt.Errorf("read riff: %w", err)
	}
	if string(riff[:]) != "RIFF" {
		return nil, fmt.Errorf("not a RIFF file")
	}

	var fileSize uint32
	if err := binary.Read(r, binary.LittleEndian, &fileSize); err != nil {
		return nil, fmt.Errorf("read file size: %w", err)
	}

	var wave [4]byte
	if _, err := io.ReadFull(r, wave[:]); err != nil {
		return nil, fmt.Errorf("read wave: %w", err)
	}
	if string(wave[:]) != "WAVE" {
		return nil, fmt.Errorf("not a WAVE file")
	}

	var fmtFound bool
	audioData := []byte{}

	for {
		var chunkID [4]byte
		_, err := io.ReadFull(r, chunkID[:])
		if err != nil {
			break
		}

		var chunkSize uint32
		if err := binary.Read(r, binary.LittleEndian, &chunkSize); err != nil {
			break
		}

		switch string(chunkID[:]) {
		case "fmt ":
			fmtFound = true
			if chunkSize < 16 {
				return nil, fmt.Errorf("fmt chunk too small: %d", chunkSize)
			}
			var audioFormat uint16
			if err := binary.Read(r, binary.LittleEndian, &audioFormat); err != nil {
				return nil, fmt.Errorf("read audio format: %w", err)
			}
			if audioFormat != 1 {
				return nil, fmt.Errorf("unsupported audio format: %d (only PCM supported)", audioFormat)
			}
			if err := binary.Read(r, binary.LittleEndian, &d.info.NumChannels); err != nil {
				return nil, fmt.Errorf("read channels: %w", err)
			}
			var sampleRate uint32
			if err := binary.Read(r, binary.LittleEndian, &sampleRate); err != nil {
				return nil, fmt.Errorf("read sample rate: %w", err)
			}
			d.info.SampleRate = int(sampleRate)

			if _, err := io.ReadFull(r, make([]byte, 6)); err != nil {
				return nil, fmt.Errorf("skip byte rate/block align: %w", err)
			}

			var bitsPerSample uint16
			if err := binary.Read(r, binary.LittleEndian, &bitsPerSample); err != nil {
				return nil, fmt.Errorf("read bits per sample: %w", err)
			}
			d.info.BitsPerSample = int(bitsPerSample)

			remaining := int64(chunkSize) - 16
			if remaining > 0 {
				if _, err := io.ReadFull(r, make([]byte, remaining)); err != nil {
					return nil, fmt.Errorf("skip extra fmt: %w", err)
				}
			}

		case "data":
			audioData = make([]byte, chunkSize)
			if _, err := io.ReadFull(r, audioData); err != nil {
				return nil, fmt.Errorf("read audio data: %w", err)
			}

		default:
			if _, err := io.ReadFull(r, make([]byte, chunkSize)); err != nil {
				return nil, fmt.Errorf("skip chunk %s: %w", string(chunkID[:]), err)
			}
		}
	}

	if !fmtFound {
		return nil, fmt.Errorf("no fmt chunk found")
	}
	if len(audioData) == 0 {
		return nil, fmt.Errorf("no data chunk found")
	}

	var rawSamples []float64
	bytesPerSample := d.info.BitsPerSample / 8
	totalSamples := len(audioData) / bytesPerSample

	for i := 0; i < totalSamples; i++ {
		offset := i * bytesPerSample
		switch d.info.BitsPerSample {
		case 8:
			rawSamples = append(rawSamples, float64(audioData[offset])/128.0-1.0)
		case 16:
			val := int16(binary.LittleEndian.Uint16(audioData[offset : offset+2]))
			rawSamples = append(rawSamples, float64(val)/32768.0)
		case 32:
			val := int32(binary.LittleEndian.Uint32(audioData[offset : offset+4]))
			rawSamples = append(rawSamples, float64(val)/2147483648.0)
		default:
			return nil, fmt.Errorf("unsupported bits per sample: %d", d.info.BitsPerSample)
		}
	}

	if d.info.NumChannels > 1 {
		mono := make([]float64, len(rawSamples)/d.info.NumChannels)
		for i := 0; i < len(mono); i++ {
			var sum float64
			for ch := 0; ch < d.info.NumChannels; ch++ {
				sum += rawSamples[i*d.info.NumChannels+ch]
			}
			mono[i] = sum / float64(d.info.NumChannels)
		}
		d.samples = mono
	} else {
		d.samples = rawSamples
	}

	d.info.NumSamples = int64(len(d.samples))
	d.info.Duration = float64(len(d.samples)) / float64(d.info.SampleRate)

	return &d, nil
}

func (d *Decoder) Samples() []float64   { return d.samples }
func (d *Decoder) SampleRate() int      { return d.info.SampleRate }
func (d *Decoder) Duration() float64    { return d.info.Duration }
func (d *Decoder) NumSamples() int64    { return d.info.NumSamples }

func (d *Decoder) Resample(targetRate int) {
	if d.info.SampleRate == targetRate {
		return
	}
	ratio := float64(d.info.SampleRate) / float64(targetRate)
	newLen := int(float64(len(d.samples)) / ratio)
	resampled := make([]float64, newLen)
	for i := 0; i < newLen; i++ {
		srcPos := float64(i) * ratio
		srcIdx := int(srcPos)
		frac := srcPos - float64(srcIdx)
		if srcIdx+1 < len(d.samples) {
			resampled[i] = d.samples[srcIdx]*(1-frac) + d.samples[srcIdx+1]*frac
		} else {
			resampled[i] = d.samples[srcIdx]
		}
	}
	d.samples = resampled
	d.info.SampleRate = targetRate
	d.info.NumSamples = int64(len(d.samples))
	d.info.Duration = float64(len(d.samples)) / float64(targetRate)
}

func (d *Decoder) ApplyHighpass(cutoffHz float64) {
	rc := 1.0 / (2 * math.Pi * cutoffHz)
	dt := 1.0 / float64(d.info.SampleRate)
	alpha := rc / (rc + dt)
	filtered := make([]float64, len(d.samples))
	filtered[0] = d.samples[0]
	for i := 1; i < len(d.samples); i++ {
		filtered[i] = alpha * (filtered[i-1] + d.samples[i] - d.samples[i-1])
	}
	d.samples = filtered
}
