package term

// ChatBackground is the headless stream's own background list, without falling back to a screen or hooks.
func (t *Term) ChatBackground(handle string) (string, bool) {
	if !t.headless(handle) {
		return "", false
	}
	return t.Chat.Background(handle)
}

// ScreenBackground is a terminal's visible background work, without falling back to hook state.
func (t *Term) ScreenBackground(handle string) (string, bool) {
	if t.headless(handle) {
		return "", false
	}
	screen := t.screen(handle, 40)
	if screen == nil {
		return "", false
	}
	if reader, ok := t.driver(handle).(screenBackgroundReader); ok {
		return reader.ScreenBackground(screen.Tail)
	}
	return FooterBackground(screen.Tail)
}

// BackgroundWork is what the session itself says is still running behind its prompt ("2 monitors"), "" when it says nothing; ok
// is false when its screen could not be read.
func (t *Term) BackgroundWork(handle string) (string, bool) {
	if t.headless(handle) {
		if running, known := t.Chat.Background(handle); known {
			return running, true
		}
	}
	if reader, ok := t.driver(handle).(screenBackgroundReader); ok {
		if scr := t.screen(handle, 40); scr != nil {
			return reader.ScreenBackground(scr.Tail)
		}
		return "", false
	}
	if running, known := t.hookBackground(handle); known {
		return running, true
	}
	scr := t.screen(handle, 40)
	if scr == nil {
		return "", false
	}
	return FooterBackground(scr.Tail)
}

// IdleWithBackground is whether the screen shows a session idle at its prompt with work running behind it.
func (t *Term) IdleWithBackground(handle string) bool {
	if t.headless(handle) {
		idle, idleKnown := t.Chat.Idle(handle)
		running, known := t.Chat.Background(handle)
		if idleKnown && known {
			return idle && running != ""
		}
	}
	driver := t.driver(handle)
	if _, readsScreen := driver.(screenBackgroundReader); !readsScreen {
		if running, known := t.hookBackground(handle); known {
			return running != ""
		}
	}
	scr := t.screen(handle, 40)
	return scr != nil && driver.IdleWithBackground(scr.Tail)
}

// hookBackground is what the last Stop said still runs, unless a readable footer shows nothing behind the prompt: the Stop's list can
// keep an entry the session no longer shows, and the footer is what the user sees.
func (t *Term) hookBackground(handle string) (string, bool) {
	if t.Turns == nil {
		return "", false
	}
	running, known := t.Turns.Background(handle)
	if !known || running == "" {
		return running, known
	}
	if scr := t.screen(handle, 40); scr != nil {
		if shown, ok := FooterBackground(scr.Tail); ok && shown == "" {
			return "", true
		}
	}
	return running, true
}
