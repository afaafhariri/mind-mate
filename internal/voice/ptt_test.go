package voice

import (
	"testing"
	"time"
)

func TestEncodeWAVHeader(t *testing.T) {
	pcm := make([]byte, 3200)
	wav := EncodeWAV(pcm, SampleRate, Channels)
	if len(wav) != 44+len(pcm) {
		t.Fatalf("expected WAV length %d, got %d", 44+len(pcm), len(wav))
	}
	if string(wav[0:4]) != "RIFF" || string(wav[8:12]) != "WAVE" || string(wav[36:40]) != "data" {
		t.Fatalf("invalid WAV header markers")
	}
}

func TestPTTStateMachine(t *testing.T) {
	var ptt PTTState
	t0 := time.Now()

	// Keyboard hold starts on first beat
	if !ptt.OnKeyHoldBeat(t0) {
		t.Fatalf("expected first key beat to start recording")
	}
	if ptt.ShouldAutoRelease(t0.Add(400 * time.Millisecond)) {
		t.Fatalf("should not auto-release within initial OS key-repeat grace window")
	}

	// Simulated repeat arrives
	if ptt.OnKeyHoldBeat(t0.Add(450 * time.Millisecond)) {
		t.Fatalf("repeat beat must not re-start recording")
	}
	if ptt.ShouldAutoRelease(t0.Add(600 * time.Millisecond)) {
		t.Fatalf("should stay active while key repeats are arriving")
	}
	// Key released -> watchdog triggers after RepeatReleaseTimeout
	if !ptt.ShouldAutoRelease(t0.Add(800 * time.Millisecond)) {
		t.Fatalf("expected auto-release after repeat stream stopped")
	}

	ptt.Reset()
	// Mouse hold must NOT auto-release on timer (waits for explicit MouseRelease)
	ptt.BeginMouseHold()
	if ptt.ShouldAutoRelease(t0.Add(5 * time.Second)) {
		t.Fatalf("mouse hold must only release on explicit MouseRelease")
	}

	ptt.Reset()
	if !ptt.Toggle() || !ptt.Active() {
		t.Fatalf("expected Toggle() to activate")
	}
	if ptt.Toggle() || ptt.Active() {
		t.Fatalf("expected second Toggle() to deactivate")
	}
}
