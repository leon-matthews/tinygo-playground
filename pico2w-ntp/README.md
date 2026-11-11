# pico2w-ntp

Keeps the Raspberry Pi Pico 2 W system clock in step with `pool.ntp.org`. It joins a WiFi
network, takes a DHCP lease, then resolves the pool and queries NTP every 15 minutes,
logging each correction over USB serial.

Networking uses the [cyw43439](https://github.com/soypat/cyw43439) radio driver and the
[lneto](https://github.com/soypat/lneto) TCP/IP stack.

## Building

WiFi credentials are linked into the firmware, so set them before building:

    export WIFI_SSID=...
    export WIFI_PASSWORD=...
    make           # build main.uf2
    make flash     # flash and open the serial monitor

The default `-scheduler=cores` is not supported; the `Makefile` passes `-scheduler=tasks`.

## TODO

- Supply `StackConfig.Entropy` and `RandSeed` from `machine.GetRNG()` instead of timing
  the WiFi join. TinyGo's `GetRNG` on rp2 reads the ring oscillator and is not
  cryptographically secure; the RP2350's hardware TRNG would be needed before using TCP.
- Confirm the RP2350 watchdog fix in `patWatchdogForever` (`watchdog.go`). With TinyGo's
  `machine.Watchdog` calls alone, the board once failed to enumerate on USB after
  `make flash` (`device not accepting address`, error -71). A watchdog-free build flashed
  cleanly.

  Suspected cause: TinyGo's shared `machine_rp2_watchdog.go` sets
  `PSM.WDSEL = 0x0001ffff &^ (ROSC | XOSC)`. That mask covers all 17 RP2040 power domains
  but only bits 0-16 of the RP2350's 25, so a watchdog reset skips SRAM6-9, XIP, SIO,
  ACCESSCTRL and both cores (PROC0, PROC1). If that setting survives into the bootrom's
  reboot after flashing, the new firmware starts from a half-reset chip.

  Workaround in place: `rp.PSM.WDSEL` is set to `0x01ffffff &^ (ROSC | XOSC)` straight
  after `Configure`. `main` logs a `reset state` line at boot with `wdsel` and the
  watchdog `reason`, read before the watchdog is configured.

  Results so far:
  - Watchdog with workaround: 1 clean flash.
  - Watchdog without workaround: 1 failed flash.

  Still unconfirmed: that `WDSEL` persists across non-power-on resets, and that the
  bootrom reuses it. To do:
  - Reproduce the failure: comment out the `WDSEL` line, power-cycle, then flash several
    times without unplugging.
  - Flash the workaround build several times the same way. After each reflash, check
    whether `reset state` shows `wdsel=0x1fffff3` (the setting survived) or a default.
  - Check the Pico SDK's RP2350 watchdog code, then report the issue to TinyGo.
