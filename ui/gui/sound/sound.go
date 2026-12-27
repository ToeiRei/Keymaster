// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package sound makes the few sounds of the graphical interface and plays them
// with what the system brings along.
package sound

import (
	"bytes"
	_ "embed"
	"encoding/binary"
	"math"
	"math/rand/v2"
)

const (
	rate = 44100
	// loudest is the peak of a sound; it is not to startle anyone.
	loudest = .3
)

// tone glides from one pitch to another, in Hz. Times are in milliseconds:
// when it begins, how long it takes to be there and until it has faded.
type tone struct {
	at, from, to, gain, rise, fade float64
	// noise is how much of it is a hiss
	noise float64
}

// opening goes with the opening of the window: something heavy slides, the
// teeth of the key catch at 603 and 663 ms and the arms of the K at 1040 and
// 1100 ms, as in the pictures.
//
//go:embed opening.wav
var opening []byte

// off tells that there is no sound from now on.
var off = []tone{
	{at: 0, from: 659, to: 659, gain: .3, rise: 4, fade: 200},
	{at: 130, from: 440, to: 440, gain: .3, rise: 4, fade: 320},
}

// Opening is the sound of the opening window, as a WAV file.
func Opening() []byte { return opening }

// Off is the short sound for the end of all sounds, as a WAV file.
func Off() []byte { return wav(mix(off)) }

// mix is what the tones sound like together, with a little room around them.
func mix(tones []tone) []float64 {
	long := 0.0
	for _, t := range tones {
		long = max(long, t.at+t.rise+t.fade)
	}
	const echo, echoes = rate * 90 / 1000, 4
	out := make([]float64, int(long*rate/1000)+echo*echoes)
	hiss := rand.New(rand.NewPCG(1, 2))
	for _, t := range tones {
		phase, first := 0.0, int(t.at*rate/1000)
		for i := range int((t.rise + t.fade) * rate / 1000) {
			ms := float64(i) * 1000 / rate
			phase += 2 * math.Pi * (t.from + (t.to-t.from)*min(1, ms/t.rise)) / rate
			loud := min(1, ms/t.rise)
			if ms > t.rise {
				gone := (ms - t.rise) / t.fade
				loud = math.Exp(-4*gone) * (1 - gone)
			}
			v := math.Sin(phase) + .18*math.Sin(2*phase) + .05*math.Sin(3*phase)
			out[first+i] += t.gain * loud * (v*(1-t.noise) + t.noise*(2*hiss.Float64()-1))
		}
	}
	for i := echo; i < len(out); i++ {
		out[i] += .22 * out[i-echo]
	}
	peak := 0.0
	for _, v := range out {
		peak = max(peak, math.Abs(v))
	}
	for i := range out {
		out[i] *= loudest / peak
	}
	return out
}

// wav is a file with one channel of 16 bits.
func wav(samples []float64) []byte {
	var b bytes.Buffer
	size := uint32(2 * len(samples)) //nolint:gosec // a few seconds
	put := func(v any) { _ = binary.Write(&b, binary.LittleEndian, v) }
	b.WriteString("RIFF")
	put(36 + size)
	b.WriteString("WAVEfmt ")
	put([]uint32{16, 1 | 1<<16, rate, 2 * rate, 2 | 16<<16})
	b.WriteString("data")
	put(size)
	for _, v := range samples {
		put(int16(v * math.MaxInt16))
	}
	return b.Bytes()
}
