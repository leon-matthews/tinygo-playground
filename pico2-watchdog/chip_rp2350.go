//go:build rp2350

package main

import "device/rp"

const (
	chipName = "RP2350"

	// Every PSM.WDSEL bit on RP2350.
	wdselAll = 0x01ffffff

	// RP2350 does not have erratum RP2040-E1.
	loadFactor = 1

	expectedRate = "1.00"

	// clk_ref cycles per 1us tick, assuming a 12MHz crystal.
	tickCycles = 12
)

// dumpTick prints the watchdog's tick generator in the TICKS block.
func dumpTick() {
	ctrl := rp.TICKS.WATCHDOG_CTRL.Get()
	cycles := rp.TICKS.WATCHDOG_CYCLES.Get() & rp.TICKS_WATCHDOG_CYCLES_WATCHDOG_CYCLES_Msk
	println("TICKS.WATCHDOG_CTRL:", hex(ctrl))
	println("  ENABLE: ", ctrl&rp.TICKS_WATCHDOG_CTRL_ENABLE != 0)
	println("  RUNNING:", ctrl&rp.TICKS_WATCHDOG_CTRL_RUNNING != 0)
	println("TICKS.WATCHDOG_CYCLES:", cycles, "(expected 12)")
}

// fixTick programs the watchdog tick divider the way the Pico SDK does.
func fixTick() {
	rp.TICKS.WATCHDOG_CTRL.ClearBits(rp.TICKS_WATCHDOG_CTRL_ENABLE)
	rp.TICKS.WATCHDOG_CYCLES.Set(tickCycles)
	rp.TICKS.WATCHDOG_CTRL.SetBits(rp.TICKS_WATCHDOG_CTRL_ENABLE)
}
