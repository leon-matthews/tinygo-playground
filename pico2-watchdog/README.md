# pico2-watchdog

Hardware test for TinyGo's RP2040/RP2350 watchdog driver. It checks three suspected bugs on
RP2350 (Pico 2 / Pico 2W) using the RP2040 (Pico) as a known-good control.

## Suspected bugs

Compared against the Pico SDK's `hardware_watchdog` and `hardware_ticks` libraries. TinyGo
0.44.0 sources:

1. **Tick divider never set.** `startTick()` in `src/machine/machine_rp2_2350.go` sets
   `TICKS.WATCHDOG_CTRL.ENABLE` but never writes `TICKS.WATCHDOG_CYCLES`, which resets to 0.
   The SDK writes 12 (clk_ref MHz). Expected effect: the counter never moves, or moves at the
   wrong rate.
2. **RP2040 reset mask used on RP2350.** `Configure()` in `src/machine/machine_rp2_watchdog.go`
   writes `PSM.WDSEL` with `0x0001ffff`. On RP2350 the register is 25 bits wide and
   `PROC0`/`PROC1` are bits 23/24, so the cores are not reset when the watchdog fires.
3. **RP2040-E1 doubling applied to RP2350.** `Configure()` always loads `ms * 1000 * 2`.
   RP2350 has no such erratum, so timeouts should be twice as long as requested.

## Building and running

The Makefile is the same as `blink`'s; `TARGET` selects the board:

    make flash TARGET=pico
    make flash TARGET=pico2

The program blinks for 4 seconds after boot so USB serial can reattach, then runs three
stages. Stage 3 deliberately lets the watchdog reset the board, and its result is printed on
the *next* boot, so keep a monitor running across the reboot. If `tinygo monitor` exits when
the port disappears, retry it in a loop:

    while true; do make monitor TARGET=pico2; sleep 0.2; done

After reporting the stage 3 result the program halts with a slow blink. Replug USB to run it
again.

### Fixed mode

Set `const applyFixes = true` in `main.go` to override TinyGo's setup with SDK-equivalent
values after each `Configure()`: tick divider 12, full `PSM.WDSEL` mask, and no doubling on
RP2350. On RP2040 it changes nothing, as TinyGo is already correct there.

## Stages

| Stage | What it does                                      | Findings |
|-------|---------------------------------------------------|----------|
| 1     | Dumps tick generator, `PSM.WDSEL` and counter     | 1, 2, 3  |
| 2     | Measures counter decrements per µs over 100 ms    | 1, 3     |
| 3     | Real 1000 ms timeout, progress kept in scratch    | 1, 2, 3  |

Stage 3 writes elapsed milliseconds to `WATCHDOG.SCRATCH2` every loop. The scratch
registers survive a watchdog reset but not power-on, so the next boot can report how long the
watchdog took to fire. Scratch 4–7 are left alone as the bootrom uses them.

## Expected results

| Check                     | Pico         | Pico 2, bugs present           | Pico 2, `applyFixes` |
|---------------------------|--------------|--------------------------------|----------------------|
| Tick `CYCLES`             | 12           | 0                              | 12                   |
| `PROC0` / `PROC1` reset   | true / true  | false / false                  | true / true          |
| Counter after `Configure` | 10000000     | 10000000 (expected 5000000)    | 5000000              |
| Decrements per µs         | about 2.00   | 0 (not moving) or wrong        | about 1.00           |
| Stage 3                   | fires on time | never fires, or hangs         | fires on time        |

How to read the stage 3 outcome:

| What you see                                       | Meaning                              |
|----------------------------------------------------|--------------------------------------|
| Reboot, `fired on time`                            | Watchdog works                       |
| `did NOT fire within 5000 ms`                      | Tick not running (finding 1)         |
| `FIRED but this core was NOT reset`                | Reset mask wrong (finding 2)         |
| Output and LED stop, no reboot report              | Fired, cores not reset (finding 2)   |
| Reboot, `fired LATE (about 20 / 10 x timeout)`     | Doubled load (finding 3)             |
| Reboot, `fired EARLY`                              | Tick running too fast (finding 1)    |

With the bugs present, finding 1 may hide findings 2 and 3 in stage 3, because the watchdog
never fires. Stage 1 still shows them, and the `applyFixes` run checks each fix end to end.

## Results

| Board  | `applyFixes` | Stage 1 | Stage 2 | Stage 3 |
|--------|--------------|---------|---------|---------|
| Pico   | false        |         |         |         |
| Pico 2 | false        |         |         |         |
| Pico 2 | true         |         |         |         |
