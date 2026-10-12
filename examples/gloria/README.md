# Gloria Smoke Project

Run from the repository root:

```sh
./fz -gloria examples/gloria/main.glo -out /tmp/gloria-smoke.bin
```

The example imports the file syscall library and a separate report module. It
exercises public/private library calls, loop execution, conditional branches,
multi-value stdout, file creation/write, `fstat`/`mmap` readback, and the `|?`
error path. Success prints the progress lines and exits with status 0. File
output is written to `/tmp/forgezero-gloria-smoke.txt`.

## Echo Server

Build the standalone Linux/AMD64 server and client from the repository root:

```sh
./fz -gloria internal/gloria/server.glo -out gloria-server.bin
./fz -gloria internal/gloria/client.glo -out gloria-client.bin
```

Run `./gloria-server.bin` in one terminal, then run `./gloria-client.bin` in
another. The client sends two HTTP-like lines, half-closes its write side, and
prints the echoed lines. Press Ctrl+C in the server terminal for the SIGINT
shutdown message.

The compile-time port is `PORT_HOST` in `server.glo` and `PORT_NETWORK_ORDER` in
both Gloria sources. `PORT_NETWORK_ORDER` is the byte-swapped 16-bit port value
used by `sockaddr_in` on little-endian AMD64; update both constants when
changing the listener port.
