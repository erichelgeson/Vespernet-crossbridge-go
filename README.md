# VesperNet Crossbridge

VesperNet Crossbridge connects vintage computers and emulators to the VesperNet dial-up PPP service. It bridges serial connections (physical ports, PTY, Unix sockets, or TCP sockets) to a remote PPP server with optional Hayes-compatible modem emulation.

## Features

- **Hayes AT command modem emulation** - Responds to standard AT commands (ATZ, ATDT, ATH, etc.)
- **Authentic modem sounds** - Plays dial tone, DTMF dialing, ringback, and modem handshake sounds
- **Direct PPP bridge mode** - Bypass modem emulation for direct PPP connections
- **Multiple connection types** - Physical serial ports, PTY devices, Unix sockets, TCP sockets
- **Real-time activity indicators** - TX/RX LEDs show data transfer activity
- **Connection statistics** - Track bytes sent/received and session duration
- **Cross-platform** - Runs on Linux, macOS, and Windows

## Getting a VesperNet Account

To use this bridge, you need a VesperNet account. Sign up for free at:

**https://macdomain.net**

## Installation

Download the latest release for your platform from the [Releases](https://github.com/fogWraith/crossbridge-go/releases) page.

### Building from Source

Requirements:
- Go 1.21 or later
- C compiler (for Fyne GUI toolkit)

```bash
# Clone the repository
git clone https://github.com/fogWraith/crossbridge-go.git
cd crossbridge-go

# Build for your current platform
make native

# Or build for all platforms
make all
```

## Usage

### GUI Mode (Default)

Simply run the application:

```bash
./crossbridge
```

The GUI provides fields for:
- **Server**: VesperNet server host and port
- **Credentials**: Your VesperNet username and password
- **Serial Port**: The serial device to use (with refresh button to scan for ports)
- **Emulate Modem**: Enable/disable Hayes AT command emulation
- **Sounds**: Play authentic modem sounds during dial-up (when emulation is enabled)
- **Speed**: Reported modem speed, also determines which modem handshake sound profile to use

### Headless Mode

Run without GUI for servers or automated setups:

```bash
./crossbridge --headless
```

### Command Line Options

```
--config PATH    Path to configuration file
--headless       Run in CLI mode without GUI
--play PROFILE   Play modem sounds and exit (V.21, V.22bis, V.32bis, V.34, V.90, V.92)
--volume N       Volume for modem sounds (0.0 to 1.0, default 0.7)
--export FILE    Export modem sounds to WAV file instead of playing
--help           Show help message
```

#### Modem Sound Demo

You can preview the modem sounds without connecting:

```bash
# Play V.34 (33.6k) modem sounds
./crossbridge --play V.34

# Play at lower volume
./crossbridge --play V.90 --volume 0.5

# Export to WAV file
./crossbridge --play V.34 --export modem-sounds.wav
```

### Configuration

Configuration is stored in a JSON file in your system's config directory:

- **Linux**: `~/.config/crossbridge/bridge-config.json`
- **macOS**: `~/Library/Application Support/crossbridge/bridge-config.json`
- **Windows**: `%APPDATA%\crossbridge\bridge-config.json`

A default configuration is created on first run.

Example configuration:

```json
{
  "server_host": "vespernet.example.com",
  "server_port": 6060,
  "username": "your_username",
  "password": "your_password",
  "device": "/dev/ttyUSB0",
  "baud_rate": 115200,
  "connect_speed": 33600,
  "emulate_modem": true,
  "play_sounds": true,
  "sound_volume": 0.7,
  "debug": false
}
```

### Device Types

The `device` field supports multiple connection types:

- **Physical serial port**: `/dev/ttyUSB0`, `COM3`, etc.
- **PTY device**: `/dev/pts/X`
- **Unix socket**: `unix:/path/to/socket`
- **TCP socket**: `tcp:hostname:port`

## Modem Emulation

When `emulate_modem` is enabled, the bridge responds to Hayes AT commands:

| Command | Description |
|---------|-------------|
| `AT` | Attention, returns OK |
| `ATZ` | Reset modem |
| `ATH` | Hang up |
| `ATH0` | Hang up |
| `ATH1` | Go off-hook |
| `ATE0` | Disable echo |
| `ATE1` | Enable echo |
| `ATDT[number]` | Dial (connects to VesperNet) |
| `ATSn=x` | Set S-register n to value x |
| `ATSn?` | Query S-register n |
| `+++` | Escape to command mode (with guard time) |

The modem emulator supports the standard S12 guard time for the `+++` escape sequence.

## Modem Sounds

When sounds are enabled, dialing plays an authentic modem experience:

1. **Dial tone** - Synthesized US dial tone
2. **DTMF dialing** - Touch-tone sounds for each digit dialed
3. **Ringback** - One ring cycle while "waiting for answer"
4. **Modem handshake** - Real recorded modem negotiation sounds

The handshake sound is selected based on connection speed:

| Speed | Profile | Era |
|-------|---------|-----|
| ≤300 bps | V.21 | 1970s |
| ≤2400 bps | V.22bis | 1980s |
| ≤14400 bps | V.32bis | Early 1990s |
| ≤33600 bps | V.34 | Mid 1990s |
| ≤56000 bps | V.90 | Late 1990s |
| >56000 bps | V.92 | 2000s |

## License

Copyright (C) 2025 Christian "fogWraith" Bergman

This program is free software: you can redistribute it and/or modify it under the terms of the GNU General Public License as published by the Free Software Foundation, version 3 of the License, or (at your option) any later version.

See [LICENSE](LICENSE) for the full license text.
