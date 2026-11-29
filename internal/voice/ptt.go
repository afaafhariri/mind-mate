package voice

import "time"

// PTTMode represents how the current voice capture session was triggered.
type PTTMode int

const (
	PTTIdle         PTTMode = iota
	PTTMouseHold            // True MousePress -> MouseRelease on the TUI mic button
	PTTKeyboardHold         // Hold hotkey (F2 / Alt+V) with repeat-watchdog release detection
	PTTToggle               // Explicit Ctrl+R toggle fallback
)

// PTTState manages press-and-hold timing across mouse hold, keyboard hold, and toggle fallback.
type PTTState struct {
	Mode          PTTMode
	LastKeyBeat   time.Time
	KeyRepeatSeen bool
}

const (
	// InitialHoldGrace covers macOS/Linux/Windows initial key-repeat delay (~350-500ms).
	InitialHoldGrace = 650 * time.Millisecond
	// RepeatReleaseTimeout triggers release shortly after key repeats stop arriving.
	RepeatReleaseTimeout = 280 * time.Millisecond
)

// Active returns true if any push-to-talk or toggle recording mode is engaged.
func (p *PTTState) Active() bool {
	return p.Mode != PTTIdle
}

// BeginMouseHold enters true mouse press-and-hold mode.
func (p *PTTState) BeginMouseHold() {
	p.Mode = PTTMouseHold
	p.KeyRepeatSeen = false
}

// OnKeyHoldBeat starts keyboard hold mode on first press or refreshes the watchdog on key repeats.
// Returns true if this beat initiated a brand-new recording session.
func (p *PTTState) OnKeyHoldBeat(now time.Time) bool {
	if p.Mode == PTTIdle {
		p.Mode = PTTKeyboardHold
		p.LastKeyBeat = now
		p.KeyRepeatSeen = false
		return true
	}
	if p.Mode == PTTKeyboardHold {
		p.LastKeyBeat = now
		p.KeyRepeatSeen = true
	}
	return false
}

// Toggle engages or disengages explicit toggle recording mode.
// Returns true if recording should start, false if it should stop.
func (p *PTTState) Toggle() bool {
	if p.Mode == PTTIdle {
		p.Mode = PTTToggle
		p.KeyRepeatSeen = false
		return true
	}
	p.Reset()
	return false
}

// ShouldAutoRelease returns true when a keyboard-hold session's repeat stream has ended.
func (p *PTTState) ShouldAutoRelease(now time.Time) bool {
	if p.Mode != PTTKeyboardHold {
		return false
	}
	timeout := InitialHoldGrace
	if p.KeyRepeatSeen {
		timeout = RepeatReleaseTimeout
	}
	return now.Sub(p.LastKeyBeat) >= timeout
}

// Reset returns the state machine to idle.
func (p *PTTState) Reset() {
	p.Mode = PTTIdle
	p.KeyRepeatSeen = false
	p.LastKeyBeat = time.Time{}
}
