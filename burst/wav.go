package burst

import (
	"encoding/binary"
	"errors"
	"math"
)

var le = binary.LittleEndian
var errInvalidAudio = errors.New("use a 16-bit PCM WAV (mono or stereo, 8–96 kHz)")

func WAV(x []int16) []byte {
	b := make([]byte, 44+2*len(x))
	copy(b, "RIFF")
	le.PutUint32(b[4:], uint32(len(b)-8))
	copy(b[8:], "WAVEfmt ")
	le.PutUint32(b[16:], 16)
	le.PutUint16(b[20:], 1)
	le.PutUint16(b[22:], 1)
	le.PutUint32(b[24:], Rate)
	le.PutUint32(b[28:], Rate*2)
	le.PutUint16(b[32:], 2)
	le.PutUint16(b[34:], 16)
	copy(b[36:], "data")
	le.PutUint32(b[40:], uint32(len(x)*2))
	for i, v := range x {
		le.PutUint16(b[44+2*i:], uint16(v))
	}
	return b
}

func ReadWAV(b []byte) ([]int16, error) {
	if len(b) < 12 || string(b[:4]) != "RIFF" || string(b[8:12]) != "WAVE" {
		return nil, errInvalidAudio
	}
	var channels, rate int
	for b = b[12:]; len(b) >= 8; {
		n := int(le.Uint32(b[4:]))
		if n < 0 || n > len(b)-8 {
			return nil, errInvalidAudio
		}
		chunk := b[8 : 8+n]
		switch string(b[:4]) {
		case "fmt ":
			if n < 16 || le.Uint16(chunk) != 1 || le.Uint16(chunk[14:]) != 16 {
				return nil, errInvalidAudio
			}
			channels = int(le.Uint16(chunk[2:]))
			rate = int(le.Uint32(chunk[4:]))
		case "data":
			if channels != 1 && channels != 2 || n%(channels*2) != 0 {
				return nil, errInvalidAudio
			}
			return resample(rate, n/(channels*2), func(i int) float64 {
				p := chunk[i*channels*2:]
				a := float64(int16(le.Uint16(p)))
				if channels == 2 {
					a = (a + float64(int16(le.Uint16(p[2:])))) / 2
				}
				return a
			})
		}
		if n == len(b)-8 {
			break
		}
		b = b[8+n+n%2:]
	}
	return nil, errInvalidAudio
}

// ReadMicrophone accepts mono little-endian float32 samples from Web Audio.
func ReadMicrophone(b []byte, rate int) ([]int16, error) {
	if len(b)%4 != 0 {
		return nil, errInvalidAudio
	}
	return resample(rate, len(b)/4, func(i int) float64 {
		s := math.Float32frombits(le.Uint32(b[4*i:]))
		if math.IsNaN(float64(s)) {
			return 0
		}
		return float64(max(-1, min(1, s))) * 32767
	})
}

// Interpolate fractional positions and average over the decimation interval.
func resample(rate, n int, at func(int) float64) ([]int16, error) {
	if rate < 8000 || rate > 96000 || n < 1 {
		return nil, errInvalidAudio
	}
	if n > maxRecordingSeconds*rate {
		return nil, errRecordingTooLong
	}
	out := make([]int16, int(int64(n)*Rate/int64(rate)))
	step := float64(rate) / Rate
	count := int(math.Ceil(step))
	for i := range out {
		var sum float64
		for j := range count {
			pos := (float64(i) + float64(j)/float64(count)) * step
			k := min(n-1, int(pos))
			v := at(k)
			sum += v + (at(min(n-1, k+1))-v)*(pos-float64(k))
		}
		out[i] = int16(sum / float64(count))
	}
	return out, nil
}
