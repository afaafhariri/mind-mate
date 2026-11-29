package voice

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/gen2brain/malgo"
)

const (
	SampleRate    = 16000
	Channels      = 1
	MinRecordTime = 250 * time.Millisecond
	MaxRecordTime = 90 * time.Second
	WaveBarCount  = 24
)

// ErrTooShort is returned when the user releases the voice button before speaking.
var ErrTooShort = errors.New("recording too short — hold the button while speaking")

// Recorder captures microphone audio via miniaudio (CoreAudio / WASAPI / PipeWire / ALSA)
// and provides live RMS amplitude bars for TUI waveform animations.
type Recorder struct {
	mu        sync.Mutex
	ctx       *malgo.AllocatedContext
	device    *malgo.Device
	recording bool
	startedAt time.Time
	pcmBuf    []byte
	waveBars  [WaveBarCount]float64
	peakRMS   float64
}

// NewRecorder initializes a new microphone recorder (audio context is opened lazily on first Start).
func NewRecorder() *Recorder {
	return &Recorder{}
}

// Start begins capturing 16kHz 16-bit mono PCM audio from the default system microphone.
func (r *Recorder) Start() error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.recording {
		return nil
	}

	if r.ctx == nil {
		ctx, err := malgo.InitContext(nil, malgo.ContextConfig{}, nil)
		if err != nil {
			return fmt.Errorf("init audio context: %w", err)
		}
		r.ctx = ctx
	}

	r.pcmBuf = make([]byte, 0, SampleRate*2*10) // pre-alloc 10s
	r.waveBars = [WaveBarCount]float64{}
	r.peakRMS = 0

	devCfg := malgo.DefaultDeviceConfig(malgo.Capture)
	devCfg.Capture.Format = malgo.FormatS16
	devCfg.Capture.Channels = Channels
	devCfg.SampleRate = SampleRate
	devCfg.Alsa.NoMMap = 1

	onRecvFrames := func(_ []byte, inputSample []byte, frameCount uint32) {
		if frameCount == 0 || len(inputSample) == 0 {
			return
		}
		rms := computeS16RMS(inputSample)
		// Normalize softly so conversational speech fills 30%-95% of bar height.
		level := math.Min(1.0, math.Pow(rms*6.5, 0.72))

		r.mu.Lock()
		if r.recording {
			// Guard max duration to avoid unbounded memory usage.
			maxBytes := int(MaxRecordTime.Seconds()) * SampleRate * 2
			if len(r.pcmBuf)+len(inputSample) <= maxBytes {
				r.pcmBuf = append(r.pcmBuf, inputSample...)
			}
			// Shift waveform ring left and append latest bar.
			copy(r.waveBars[:WaveBarCount-1], r.waveBars[1:])
			r.waveBars[WaveBarCount-1] = level
			if level > r.peakRMS {
				r.peakRMS = level
			}
		}
		r.mu.Unlock()
	}

	device, err := malgo.InitDevice(r.ctx.Context, devCfg, malgo.DeviceCallbacks{
		Data: onRecvFrames,
	})
	if err != nil {
		return fmt.Errorf("open microphone: %w", err)
	}

	if err := device.Start(); err != nil {
		device.Uninit()
		return fmt.Errorf("start microphone: %w", err)
	}

	r.device = device
	r.recording = true
	r.startedAt = time.Now()
	return nil
}

// Stop halts capture and returns the recorded WAV bytes and duration.
func (r *Recorder) Stop() ([]byte, time.Duration, error) {
	r.mu.Lock()
	if !r.recording {
		r.mu.Unlock()
		return nil, 0, nil
	}

	r.recording = false
	dev := r.device
	r.device = nil
	elapsed := time.Since(r.startedAt)
	pcm := make([]byte, len(r.pcmBuf))
	copy(pcm, r.pcmBuf)
	r.pcmBuf = nil
	r.mu.Unlock()

	if dev != nil {
		_ = dev.Stop()
		dev.Uninit()
	}

	if elapsed < MinRecordTime || len(pcm) < SampleRate/4 {
		return nil, elapsed, ErrTooShort
	}

	return EncodeWAV(pcm, SampleRate, Channels), elapsed, nil
}

// IsRecording returns whether capture is active.
func (r *Recorder) IsRecording() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.recording
}

// Elapsed returns how long the current recording has been running.
func (r *Recorder) Elapsed() time.Duration {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.recording {
		return 0
	}
	return time.Since(r.startedAt)
}

// WaveBars returns a snapshot of the last 24 normalized audio amplitude levels (0..1).
func (r *Recorder) WaveBars() [WaveBarCount]float64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.waveBars
}

// Close releases underlying OS audio context resources.
func (r *Recorder) Close() error {
	r.mu.Lock()
	dev := r.device
	r.device = nil
	r.recording = false
	ctx := r.ctx
	r.ctx = nil
	r.mu.Unlock()

	if dev != nil {
		_ = dev.Stop()
		dev.Uninit()
	}
	if ctx != nil {
		_ = ctx.Uninit()
		ctx.Free()
	}
	return nil
}

func computeS16RMS(pcm []byte) float64 {
	samples := len(pcm) / 2
	if samples == 0 {
		return 0
	}
	var sumSq float64
	for i := 0; i < samples; i++ {
		s := int16(binary.LittleEndian.Uint16(pcm[i*2:]))
		norm := float64(s) / 32768.0
		sumSq += norm * norm
	}
	return math.Sqrt(sumSq / float64(samples))
}
