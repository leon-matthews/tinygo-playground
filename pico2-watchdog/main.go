// Hardware test for TinyGo's RP2040/RP2350 watchdog driver.
//
// Checks three suspected RP2350 bugs: unset watchdog tick divider, RP2040-only
// PSM.WDSEL reset mask, and RP2040-E1 doubled load value. See README.md.
package main

import (
	"device/rp"
	"machine"
	"time"
)

// applyFixes overrides TinyGo's watchdog setup with SDK-equivalent register values.
const applyFixes = false

const (
	// Marks scratch registers as written by a stage 3 run.
	scratchMagic = 0x57444f47

	// Timeout used to measure the count rate in stage 2.
	rateTimeoutMs = 5000

	// Timeout used for the real reset in stage 3.
	resetTimeoutMs = 1000

	// Stage 3 gives up if the watchdog has not fired after this long.
	giveUpMs = 5 * resetTimeoutMs
)

func main() {
	// Read and capture state left by a previous run before anything changes it.
	reason := rp.WATCHDOG.REASON.Get()
	magic := rp.WATCHDOG.SCRATCH1.Get()
	lastElapsed := rp.WATCHDOG.SCRATCH2.Get()
	lastTimeout := rp.WATCHDOG.SCRATCH3.Get()
	lastFixes := rp.WATCHDOG.SCRATCH0.Get()

	// The watchdog block survives its own reset, so stop it re-firing during boot.
	rp.WATCHDOG.CTRL.ClearBits(rp.WATCHDOG_CTRL_ENABLE)

	led.Configure(machine.PinConfig{Mode: machine.PinOutput})
	waitForMonitor()

	println()
	println("=== watchdog test:", chipName, "applyFixes =", applyFixes, "===")
	println("WATCHDOG.REASON at boot:", hex(reason), decodeReason(reason))

	if magic == scratchMagic {
		reportPreviousRun(reason, lastElapsed, lastTimeout, lastFixes != 0)
		rp.WATCHDOG.SCRATCH1.Set(0)
		println()
		println("Done. Replug USB to run the test again.")
		halt(time.Second)
	}

	stage1()
	stage2()
	stage3()
}

// waitForMonitor blinks for a few seconds so the host can reattach USB serial.
func waitForMonitor() {
	for range 20 {
		led.High()
		time.Sleep(100 * time.Millisecond)
		led.Low()
		time.Sleep(100 * time.Millisecond)
	}
}

// configure sets up the watchdog through TinyGo, then optionally applies the fixes.
func configure(timeoutMs uint32) {
	machine.Watchdog.Configure(machine.WatchdogConfig{TimeoutMillis: timeoutMs})
	if applyFixes {
		fixTick()
		rp.PSM.WDSEL.Set(wdselAll &^ (rp.PSM_WDSEL_ROSC | rp.PSM_WDSEL_XOSC))
		rp.WATCHDOG.LOAD.Set(timeoutMs * 1000 * loadFactor)
	}
}

// stage1 dumps the tick generator and reset-select registers after Configure.
func stage1() {
	println()
	println("--- Stage 1: registers after Configure ---")
	configure(rateTimeoutMs)
	dumpTick()

	wdsel := rp.PSM.WDSEL.Get()
	println("PSM.WDSEL:", hex(wdsel), "expected:", hex(wdselAll&^(rp.PSM_WDSEL_ROSC|rp.PSM_WDSEL_XOSC)))
	println("  PROC0 reset:", wdsel&rp.PSM_WDSEL_PROC0 != 0)
	println("  PROC1 reset:", wdsel&rp.PSM_WDSEL_PROC1 != 0)
	println("counter after Configure:", remaining(), "expected:", rateTimeoutMs*1000*loadFactor)
}

// stage2 measures how fast the watchdog counter decrements against the system timer.
func stage2() {
	println()
	println("--- Stage 2: counter decrement rate ---")
	configure(rateTimeoutMs)
	machine.Watchdog.Start()

	t0 := remaining()
	start := time.Now()
	time.Sleep(100 * time.Millisecond)
	t1 := remaining()
	us := time.Since(start).Microseconds()
	rp.WATCHDOG.CTRL.ClearBits(rp.WATCHDOG_CTRL_ENABLE)

	println("counter:", t0, "->", t1, "over", us, "us")
	if t1 >= t0 {
		println("RESULT: counter is NOT moving; the watchdog tick is not running")
		return
	}
	// Integer maths in hundredths, to avoid float formatting.
	rate := uint64(t0-t1) * 100 / uint64(us)
	println("RESULT: decrements per us:", rate/100, ".", pad2(rate%100), "expected:", expectedRate)
}

// stage3 lets the watchdog time out and records progress in scratch registers.
func stage3() {
	println()
	println("--- Stage 3: real timeout of", resetTimeoutMs, "ms ---")
	println("Expect the board to reboot about", resetTimeoutMs, "ms after start.")
	println("If output and LED stop with no reboot, the cores were not reset.")
	time.Sleep(100 * time.Millisecond)

	if applyFixes {
		rp.WATCHDOG.SCRATCH0.Set(1)
	} else {
		rp.WATCHDOG.SCRATCH0.Set(0)
	}
	rp.WATCHDOG.SCRATCH2.Set(0)
	rp.WATCHDOG.SCRATCH3.Set(resetTimeoutMs)
	rp.WATCHDOG.SCRATCH1.Set(scratchMagic)

	configure(resetTimeoutMs)
	start := time.Now()
	machine.Watchdog.Start()

	var lastPrint, lastBlink int64
	for {
		elapsed := time.Since(start).Milliseconds()
		rp.WATCHDOG.SCRATCH2.Set(uint32(elapsed))

		if elapsed-lastBlink >= 100 {
			led.Set(!led.Get())
			lastBlink = elapsed
		}
		if elapsed-lastPrint >= 250 {
			println("  elapsed ms:", elapsed, "counter:", remaining())
			lastPrint = elapsed
		}
		if elapsed >= giveUpMs {
			rp.WATCHDOG.CTRL.ClearBits(rp.WATCHDOG_CTRL_ENABLE)
			rp.WATCHDOG.SCRATCH1.Set(0)
			if rp.WATCHDOG.REASON.Get()&rp.WATCHDOG_REASON_TIMER != 0 {
				println("RESULT: watchdog FIRED but this core was NOT reset")
			} else {
				println("RESULT: watchdog did NOT fire within", giveUpMs, "ms")
			}
			halt(time.Second)
		}
	}
}

// reportPreviousRun prints how the last stage 3 run ended.
func reportPreviousRun(reason, elapsed, timeout uint32, fixes bool) {
	println()
	println("--- Stage 3 result (from previous boot) ---")
	println("applyFixes during that run:", fixes)
	println("configured timeout ms:", timeout)
	println("last elapsed ms before reset:", elapsed)
	if reason&rp.WATCHDOG_REASON_TIMER == 0 {
		println("RESULT: reset was NOT caused by the watchdog timer")
		return
	}
	switch {
	case elapsed < timeout*3/4:
		println("RESULT: watchdog fired EARLY")
	case elapsed > timeout*3/2:
		println("RESULT: watchdog fired LATE (about", elapsed*10/timeout, "/ 10 x timeout)")
	default:
		println("RESULT: watchdog fired on time")
	}
}

// remaining returns the watchdog counter's current value.
func remaining() uint32 {
	return rp.WATCHDOG.CTRL.Get() & rp.WATCHDOG_CTRL_TIME_Msk
}

// halt blinks the LED forever at the given half-period.
func halt(period time.Duration) {
	for {
		led.Set(!led.Get())
		time.Sleep(period)
	}
}

// decodeReason names the bits set in WATCHDOG.REASON.
func decodeReason(reason uint32) string {
	switch {
	case reason&rp.WATCHDOG_REASON_TIMER != 0:
		return "(timer)"
	case reason&rp.WATCHDOG_REASON_FORCE != 0:
		return "(force)"
	default:
		return "(none)"
	}
}

// hex formats a register value as 0x-prefixed, zero-padded hexadecimal.
func hex(v uint32) string {
	const digits = "0123456789abcdef"
	buf := []byte("0x00000000")
	for i := 9; i >= 2; i-- {
		buf[i] = digits[v&0xf]
		v >>= 4
	}
	return string(buf)
}

// pad2 formats a value below 100 as two digits.
func pad2(v uint64) string {
	return string([]byte{byte('0' + v/10), byte('0' + v%10)})
}
