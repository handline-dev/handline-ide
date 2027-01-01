package runner

import (
	"context"
	"time"
)

const probeLimit = 5 * time.Second

func defaultProbes(cfg *Config) (bool, bool) {
	battery, metered := cfg.Battery == nil, cfg.Metered == nil
	if battery {
		cfg.Battery = OnBattery
	}
	if metered {
		cfg.Metered = OnMeteredLink
	}
	return battery, metered
}

func (r *Runner) configureProbes(battery, metered bool) {
	if battery {
		r.cfg.Battery = func() bool { return batteryUntil(r.stop) }
	}
	if metered {
		r.cfg.Metered = func() string { return meteredUntil(r.stop) }
	}
}

// probeValue stops waiting when the runner stops or the read times out, even if a killed operating-system process has not exited yet.
func probeValue[T any](stop <-chan struct{}, read func(context.Context) T) T {
	ctx, cancel := context.WithTimeout(context.Background(), probeLimit)
	defer cancel()
	done := make(chan T, 1)
	go func() { done <- read(ctx) }()
	select {
	case value := <-done:
		return value
	case <-stop:
	case <-ctx.Done():
	}
	var zero T
	return zero
}
