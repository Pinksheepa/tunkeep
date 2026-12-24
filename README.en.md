<div align="center">

<img src="assets/banner.svg" alt="tunkeep: keep your SSH tunnels alive" width="860">

[![Release](https://img.shields.io/github/v/release/Pinksheepa/tunkeep?style=flat-square&label=release)](https://github.com/Pinksheepa/tunkeep/releases)
[![Release workflow](https://img.shields.io/github/actions/workflow/status/Pinksheepa/tunkeep/release.yml?style=flat-square&label=release%20workflow)](https://github.com/Pinksheepa/tunkeep/actions/workflows/release.yml)
[![Go 1.27+](https://img.shields.io/badge/Go-1.27%2B-00ADD8?style=flat-square&logo=go&logoColor=white)](https://go.dev)
[![Platform](https://img.shields.io/badge/platform-Windows%20%7C%20Linux%20%7C%20macOS-475569?style=flat-square)](#platform-support)
[![License](https://img.shields.io/badge/license-MIT-16a34a?style=flat-square)](LICENSE)

[![Why](https://img.shields.io/badge/🤔_Why-334155?style=flat)](#why) · [![Features](https://img.shields.io/badge/✨_Features-0d9488?style=flat)](#features) · [![Install](https://img.shields.io/badge/📦_Install-1e40af?style=flat)](#install) · [![Quick start](https://img.shields.io/badge/🚀_Quick_start-16a34a?style=flat)](#quick-start) · [![Commands](https://img.shields.io/badge/⌨️_Commands-7c3aed?style=flat)](#command-reference) · [![How it works](https://img.shields.io/badge/🔍_How_it_works-0891b2?style=flat)](#how-it-works) · [![Comparison](https://img.shields.io/badge/⚖️_Comparison-b45309?style=flat)](#comparison) · [![Platforms](https://img.shields.io/badge/🖥️_Platforms-475569?style=flat)](#platform-support) · [![Security](https://img.shields.io/badge/🔒_Security-b91c1c?style=flat)](#security)

<sub><a href="README.md">简体中文</a></sub>

</div>

## Contents

1. [Why](#why) · the problem it solves
2. [Features](#features)
3. [Install](#install) · prebuilt / source
4. [Quick start](#quick-start) · config + first run
5. [Command reference](#command-reference)
6. [How it works](#how-it-works)
7. [Comparison](#comparison)
8. [Platform support](#platform-support)
9. [Security](#security)
10. [Star History](#star-history)

---

<a id="why"></a>

## 1. 🤔 Why

Picture this: you have a remote machine, maybe a lab GPU server or a shared cloud VM. It has no public ingress and you have no root on it. You want it to reach a service running on your own machine, say a local Clash proxy at `127.0.0.1:9974`. The way to do that is an SSH reverse tunnel that maps your local port onto the remote.

Opening one tunnel is easy. Keeping it up so it recovers on its own and nobody has to babysit it is the hard part. The existing tools each leave a gap:

| Tool | Gap |
|---|---|
| `autossh` | No native Windows build (needs WSL / MSYS2 / Cygwin); wrapping it as a service needs NSSM/winsw on top; **does not clean up stale remote sshd sessions** |
| `frp` / `rathole` / `chisel` | Feature-complete, but every remote host needs a long-running server process; a shared host without root does not suit that |
| Hand-rolled `ssh -N -R` + scheduled task | After a network drop, the half-open remote session keeps the forwarded port bound, so every reconnect dies with `remote port forwarding failed`; a watchdog probe process can also hang on Windows |

> tunkeep does one simple job: it watches the `ssh -N -R` / `ssh -N -L` processes for you. When a reverse tunnel exits, it first clears the stale sshd session still holding the port on the remote, then reconnects, so you stop hitting `remote port forwarding failed`. For local forwards it dials the local listening port to check the tunnel is still alive. That lets a zero-remote-install tunnel run unattended on Windows too.

<a id="features"></a>

## 2. ✨ Features

- 🪟 **Native Windows single binary**: one Go-compiled exe, no WSL / Cygwin, drives the OpenSSH that ships with the system.
- 🛰️ **Zero remote install**: uses the sshd already on the host, installs nothing there, needs no root.
- 🗂️ **Many hosts, many ports**: one TOML file covers every host. Both reverse forwards (e.g. `10974→9974`) and local forwards (e.g. `local_forwards = ["22043:22"]`, mapping local `127.0.0.1:22043` to remote `127.0.0.1:22`).
- 🔄 **Recovers on its own**: after a reverse tunnel exits, it kills the stale `sshd: <user>` sessions that belong to your own account and still hold the port, then reconnects.
- 📡 **Periodic probing**: reverse forwards check the remote listening ports, local forwards dial the local listening ports. Both use a hard timeout so a hung OpenSSH on Windows cannot stall it. A few consecutive failures restart the tunnel.
- 🧩 **Single instance**: only one supervisor per state directory. It uses an OS-level file lock that the system releases on exit or reboot, so no stale lock is left behind.
- ⏰ **No-admin autostart**: on Windows, a scheduled task (current-user logon trigger) plus a hidden VBS launcher; on Linux/macOS, `systemd --user` / `crontab` snippets.
- 🔦 **Startup failures are visible** (Windows): if `tunkeep up` fails under the hidden launcher, the fatal error goes to `_supervisor.err.log`, and the VBS launcher retries every 60 seconds, up to 3 times.
- 🩺 **One-pass checkup**: `doctor` checks the ssh client, connectivity, remote ports, local target ports and autostart registration in one go.
- 📜 **Logs and status**: size-based log rotation (5 MB × 3) and a per-host table from `tunkeep status`.

<a id="install"></a>

## 3. 📦 Install

### Prebuilt binaries

Download the archive for your platform from [Releases](https://github.com/Pinksheepa/tunkeep/releases/latest); `checksums.txt` is on the same page:

| Platform | Artifact |
|---|---|
| Windows 10/11 (amd64) | `tunkeep_<version>_windows_amd64.zip` |
| Linux (amd64 / arm64) | `tunkeep_<version>_linux_amd64.zip`, `tunkeep_<version>_linux_arm64.zip` |
| macOS (amd64 / arm64) | `tunkeep_<version>_darwin_amd64.zip`, `tunkeep_<version>_darwin_arm64.zip` |

Unpack it and put `tunkeep` (`tunkeep.exe` on Windows) on your `PATH`, or run it by full path.

### Build from source

Requires Go 1.27+:

```bash
go build -o tunkeep.exe ./cmd/tunkeep   # Windows
go build -o tunkeep ./cmd/tunkeep       # Linux / macOS
```

<a id="quick-start"></a>

## 4. 🚀 Quick start

### 1. Write the config

```toml
# Windows: %APPDATA%\tunkeep\config.toml
# Linux:   ~/.config/tunkeep/config.toml

[[hosts]]
name = "gpu-a"
target = "my-ssh-alias"                   # a Host alias from ~/.ssh/config, or user@host
forwards = ["9974:9974", "9975:9975"]     # remotePort:localPort

[[hosts]]
name = "gpu-b"
target = "user@host-b"
forwards = ["9974:9974"]
```

<details>
<summary><b>Full example config (with defaults)</b></summary>
<br/>

```toml
[defaults]
[defaults.ssh]
# config = ""                  # -F path; empty = OpenSSH default (~/.ssh/config)
# identity = ""                # -i path; empty = default keys
server_alive_interval_sec = 15
server_alive_count_max = 3
connect_timeout_sec = 15
# extra_args = []

[defaults.heal]
cleanup_stale_sessions = true
min_age_sec = 15

[defaults.probe]
enabled = true
interval_sec = 600
timeout_sec = 15
failures_to_restart = 2

[defaults.retry]
base_sec = 5
max_sec = 30
fast_fail_sec = 10

[[hosts]]
name = "gpu-a"
target = "my-ssh-alias"
forwards = ["9974:9974", "9975:9975"]

[[hosts]]
name = "gpu-b"
target = "user@host-b"
forwards = ["9974:9974"]
```

</details>

### 2. Run

```powershell
tunkeep up            # run the supervisor in the foreground (Ctrl+C to stop)
tunkeep status        # per-host status table
tunkeep doctor        # health checks
tunkeep install       # register current-user logon autostart (Windows task, no admin needed)
tunkeep logs -f       # follow logs
```

> [!TIP]
> Run `tunkeep doctor` once before registering autostart: ssh client, connectivity, remote ports, local target ports and autostart state, all in one report.

<a id="command-reference"></a>

## 5. ⌨️ Command reference

| Command | Purpose | Common flags |
|---|---|---|
| `tunkeep up` | Run the supervisor in the foreground | `--host NAME` (repeatable), `--config`, `--state-dir`, `--ssh-bin` |
| `tunkeep status` | Per-host status table (HEAL KILLED / PROBE columns) | `--json`, `--state-dir` |
| `tunkeep doctor` | One-pass checkup (ssh / connectivity / ports / autostart); exit code 4 on FAIL/warn | `--host NAME`, `--config`, `--state-dir`, `--ssh-bin` |
| `tunkeep install` | Register logon autostart (Windows task + hidden VBS; Linux/macOS `systemd --user` unit) | `--config`, `--state-dir`, `--apply` (Linux/macOS: add `@reboot` crontab) |
| `tunkeep uninstall` | Remove autostart registration and generated files | `--state-dir` |
| `tunkeep logs` | Show / follow logs | `--host NAME`, `-n N`, `-f` |
| `tunkeep version` | Version info | - |

> [!NOTE]
> On Windows, after `tunkeep up` exits with an error the VBS launcher retries every 60 seconds, up to 3 times. Fatal startup errors under the hidden launcher (bad config, missing ssh, single-instance lock conflict) are written to `logs/_supervisor.err.log` (default location: `%LOCALAPPDATA%\tunkeep`).

<a id="how-it-works"></a>

## 6. 🔍 How it works

```mermaid
flowchart LR
    subgraph remote["Remote host (no root)"]
        direction TB
        app["remote app<br/>curl / agent"] --> rport["127.0.0.1:10974<br/>sshd listener"]
    end
    subgraph local["Local machine (Windows)"]
        direction TB
        sup["tunkeep supervisor"] -.->|spawn / monitor| sshx["ssh.exe -N -R"]
        sshx --> lport["127.0.0.1:9974<br/>local Clash / service"]
    end
    rport <-->|SSH reverse tunnel| sshx
```

One ssh child process and one state machine per host:

```mermaid
stateDiagram-v2
    direction LR
    [*] --> Connecting
    Connecting --> Up: alive ≥ fast_fail_sec
    Connecting --> Healing: quick exit / bind failure
    Up --> Healing: ssh exit / probe failures
    Healing --> Backoff: stale sessions cleaned (or skipped)
    Backoff --> Connecting: backoff elapsed
```

<a id="comparison"></a>

## 7. ⚖️ Comparison

| | autossh | frp / rathole | **tunkeep** |
|---|:---:|:---:|:---:|
| Native Windows (no WSL) | ✗ | ✓ | ✓ |
| Zero remote install, no root | needs remote sshd | ✗ needs a server process | ✓ |
| Stale remote forward cleanup | ✗ | (not an issue by design) | ✓ |
| No-admin autostart | needs WSL / NSSM wrapper | needs extra wrapping | ✓ task + VBS |
| One config for many hosts | hand-written scripts | ✓ | ✓ |

<a id="platform-support"></a>

## 8. 🖥️ Platform support

| Platform | `up` / `status` / `doctor` / `logs` | Autostart |
|---|:---:|---|
| **Windows 10/11** (primary) | ✓ | `tunkeep install` → current-user logon task + hidden VBS launcher (no admin) |
| **Linux / macOS** | ✓ | `tunkeep install` writes `~/.config/systemd/user/tunkeep.service`; `--apply` adds a `@reboot` crontab entry |

```bash
# Linux / macOS autostart
tunkeep install
systemctl --user daemon-reload && systemctl --user enable --now tunkeep
# For boot start without login: loginctl enable-linger $USER
# Or use cron: tunkeep install --apply
```

<a id="security"></a>

## 9. 🔒 Security

- Stores no passwords or keys. Authentication is left entirely to OpenSSH and your `~/.ssh/config` (`BatchMode=yes` turns off interactive prompts).
- Self-healing stays conservative: it only touches sshd sessions **owned by your login user**, **without an `@pts`/`@notty` suffix** (the signature of an `ssh -N` session), and **older than `min_age`**. It never touches anyone else's sessions.
- Forwarded ports bind to `127.0.0.1` only (remote side for reverse forwards, local side for local forwards).

<a id="star-history"></a>

## 10. 📈 Star History

[![Star History Chart](https://api.star-history.com/svg?repos=Pinksheepa/tunkeep&type=Date)](https://star-history.com/#Pinksheepa/tunkeep&Date)

## License

[MIT](LICENSE)
