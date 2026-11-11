package main

import (
	"log/slog"
	"sync/atomic"
	"time"

	"device/rp"
	"machine"
)

const (
	// watchdogTimeout must stay under machine.WatchdogMaxTimeout (about 8.3s).
	watchdogTimeout = 5 * time.Second
	patEvery        = 1 * time.Second

	// ntpGrace allows for several failed joins at the longest connectBackoff.
	ntpGrace = 10 * time.Minute

	// ntpMaxGap is how long the clock may go without a successful sync.
	ntpMaxGap = 1 * time.Hour
)

// boot anchors the monotonic clock; wall time jumps when the clock is first synced.
var boot = time.Now()

// heartbeat tracks one subsystem that must report in regularly.
type heartbeat struct {
	name     string
	maxGap   time.Duration	// How long can you survive without a heartbeat?
	deadline atomic.Int64   // As time.Since(boot), in nanoseconds.
}

// newHeartbeat returns a heartbeat that stays alive for grace before its first beat.
func newHeartbeat(name string, grace, maxGap time.Duration) *heartbeat {
	b := &heartbeat{name: name, maxGap: maxGap}
	b.deadline.Store(int64(time.Since(boot) + grace))
	return b
}

// beat records that the subsystem is working.
func (b *heartbeat) beat() {
	b.deadline.Store(int64(time.Since(boot) + b.maxGap))
}

// alive reports whether the subsystem reported in recently enough.
func (b *heartbeat) alive() bool {
	return int64(time.Since(boot)) < b.deadline.Load()
}

// health combines the heartbeats that keep the watchdog patted.
type health struct {
	ntp *heartbeat
}

// newHealth returns a health whose heartbeats are all within their grace periods.
func newHealth() *health {
	return &health{
		ntp: newHeartbeat("ntp", ntpGrace, ntpMaxGap),
	}
}

// dead returns the first heartbeat that has stopped, or nil if all are alive.
func (h *health) dead() *heartbeat {
	for _, b := range [...]*heartbeat{h.ntp} { // Add new heartbeats here too.
		if !b.alive() {
			return b
		}
	}
	return nil
}

// patWatchdogForever resets the board once any heartbeat in h stops.
func patWatchdogForever(h *health, logger *slog.Logger) {
	machine.Watchdog.Configure(machine.WatchdogConfig{
		TimeoutMillis: uint32(watchdogTimeout.Milliseconds()),
	})
	// TinyGo's mask only covers the RP2040's 17 reset domains; the RP2350 has 25.
	rp.PSM.WDSEL.Set(0x01ffffff &^ (rp.PSM_WDSEL_ROSC | rp.PSM_WDSEL_XOSC))
	logger.Info("watchdog configure", slog.Duration("timeout", watchdogTimeout))
	machine.Watchdog.Start()
	logger.Info("watchdog start")

	for {
		if b := h.dead(); b != nil {
			logger.Error("heartbeat stopped, resetting", slog.String("dead", b.name))
			select {} // Hardware reset follows within watchdogTimeout.
		}
		machine.Watchdog.Update()
		time.Sleep(patEvery)
	}
}
