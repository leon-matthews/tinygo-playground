//go:build rp2040

package main

import "device/rp"

const (
	chipName = "RP2040"

	// Every PSM.WDSEL bit on RP2040.
	wdselAll = 0x0001ffff

	// Erratum RP2040-E1: the counter decrements twice per tick.
	loadFactor = 2

	expectedRate = "2.00"
)

// dumpTick prints the watchdog's built-in tick generator.
func dumpTick() {
	tick := rp.WATCHDOG.TICK.Get()
	println("WATCHDOG.TICK:", hex(tick))
	println("  ENABLE: ", tick&rp.WATCHDOG_TICK_ENABLE != 0)
	println("  RUNNING:", tick&rp.WATCHDOG_TICK_RUNNING != 0)
	println("  CYCLES: ", tick&rp.WATCHDOG_TICK_CYCLES_Msk, "(expected 12)")
}

// fixTick does nothing on RP2040, where TinyGo already sets the tick up correctly.
func fixTick() {}
