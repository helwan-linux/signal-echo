package main

import (
	"bytes"
	"encoding/binary"
	"math"

	"github.com/hajimehoshi/ebiten/v2/audio"
)

const sampleRate = 44100

type SoundBank struct {
	ctx         *audio.Context
	pulseWave   []byte
	decoyWave   []byte
	stepWave    []byte
	bumpWave    []byte
	keyWave     []byte
	alertWave   []byte
	winWave     []byte
	loseWave    []byte
	achieveWave []byte
	uiWave      []byte
	heartWave   []byte
	starWave    []byte
	ambientWave []byte
	ambient     *audio.Player
}

func NewSoundBank() *SoundBank {
	ctx := audio.NewContext(sampleRate)
	return &SoundBank{
		ctx:         ctx,
		pulseWave:   generateTone(520, 180, 0.35, 0.30),
		decoyWave:   generateTone(780, 320, 0.25, 0.25),
		stepWave:    generateTone(160, 110, 0.06, 0.14),
		bumpWave:    generateTone(120, 75, 0.12, 0.22),
		keyWave:     generateTone(600, 950, 0.25, 0.30),
		alertWave:   generateTone(220, 440, 0.30, 0.32),
		winWave:     generateTone(440, 880, 0.50, 0.35),
		loseWave:    generateTone(300, 90, 0.50, 0.35),
		achieveWave: generateChord(523.25, 659.25, 783.99, 0.45, 0.28),
		uiWave:      generateTone(420, 560, 0.05, 0.12),
		heartWave:   generateHeartbeat(),
		starWave:    generateArpeggio([]float64{523.25, 659.25, 783.99, 1046.5}, 0.09, 0.26),
		ambientWave: generateDrone(),
	}
}

const ambientVolume = 0.2

// generateHeartbeat builds a soft "lub-dub" thump used as the proximity warning.
func generateHeartbeat() []byte {
	first := generateTone(78, 42, 0.10, 0.55)
	gap := make([]byte, int(sampleRate*0.07)*4)
	second := generateTone(66, 38, 0.13, 0.45)
	out := make([]byte, 0, len(first)+len(gap)+len(second))
	out = append(out, first...)
	out = append(out, gap...)
	out = append(out, second...)
	return out
}

// generateArpeggio plays the given notes one after another (used for the star jingle).
func generateArpeggio(freqs []float64, noteSec, volume float64) []byte {
	var out []byte
	for _, f := range freqs {
		out = append(out, generateTone(f, f, noteSec, volume)...)
	}
	return out
}

// generateDrone makes an 8 second seamless loop: every frequency completes a whole number
// of cycles inside the buffer, so the loop point is inaudible.
func generateDrone() []byte {
	const seconds = 8
	n := sampleRate * seconds
	buf := make([]byte, n*4)
	for i := 0; i < n; i++ {
		t := float64(i) / sampleRate
		shimmer := 0.5 + 0.5*math.Sin(2*math.Pi*0.25*t)
		v := 0.50*math.Sin(2*math.Pi*55*t) +
			0.35*math.Sin(2*math.Pi*82.5*t) +
			0.12*shimmer*math.Sin(2*math.Pi*220*t)
		val := int16(v * 0.35 * 32767)
		binary.LittleEndian.PutUint16(buf[i*4:], uint16(val))
		binary.LittleEndian.PutUint16(buf[i*4+2:], uint16(val))
	}
	return buf
}

// StartAmbient begins the looping background drone (safe to call more than once).
func (s *SoundBank) StartAmbient() {
	if s == nil || s.ctx == nil || s.ambient != nil || len(s.ambientWave) == 0 {
		return
	}
	loop := audio.NewInfiniteLoop(bytes.NewReader(s.ambientWave), int64(len(s.ambientWave)))
	p, err := s.ctx.NewPlayer(loop)
	if err != nil {
		return
	}
	p.SetVolume(ambientVolume)
	p.Play()
	s.ambient = p
}

// SetAmbientLevel scales the drone volume (0 mutes it).
func (s *SoundBank) SetAmbientLevel(scale float64) {
	if s == nil || s.ambient == nil {
		return
	}
	s.ambient.SetVolume(ambientVolume * scale)
}

func generateTone(startFreq, endFreq, durationSec, volume float64) []byte {
	numSamples := int(sampleRate * durationSec)
	buf := new(bytes.Buffer)
	for i := 0; i < numSamples; i++ {
		t := float64(i) / float64(numSamples)
		freq := startFreq + (endFreq-startFreq)*t
		env := 1.0 - t
		sample := math.Sin(2.0*math.Pi*freq*(float64(i)/sampleRate)) * volume * env
		val := int16(sample * 32767)
		_ = binary.Write(buf, binary.LittleEndian, val)
		_ = binary.Write(buf, binary.LittleEndian, val)
	}
	return buf.Bytes()
}

func generateChord(f1, f2, f3, durationSec, volume float64) []byte {
	numSamples := int(sampleRate * durationSec)
	buf := new(bytes.Buffer)
	for i := 0; i < numSamples; i++ {
		t := float64(i) / float64(numSamples)
		env := 1.0 - t
		phase := float64(i) / sampleRate
		s := (math.Sin(2*math.Pi*f1*phase) + math.Sin(2*math.Pi*f2*phase) + math.Sin(2*math.Pi*f3*phase)) / 3.0
		val := int16(s * volume * env * 32767)
		_ = binary.Write(buf, binary.LittleEndian, val)
		_ = binary.Write(buf, binary.LittleEndian, val)
	}
	return buf.Bytes()
}

func (s *SoundBank) Play(data []byte) {
	if s == nil || s.ctx == nil || len(data) == 0 {
		return
	}
	p := s.ctx.NewPlayerFromBytes(data)
	p.Play()
}
