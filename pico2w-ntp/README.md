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
