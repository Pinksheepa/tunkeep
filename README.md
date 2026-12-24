<div align="center">

<img src="assets/banner.svg" alt="tunkeep: keep your SSH tunnels alive" width="860">

[![Release](https://img.shields.io/github/v/release/Pinksheepa/tunkeep?style=flat-square&label=release)](https://github.com/Pinksheepa/tunkeep/releases)
[![Release workflow](https://img.shields.io/github/actions/workflow/status/Pinksheepa/tunkeep/release.yml?style=flat-square&label=release%20workflow)](https://github.com/Pinksheepa/tunkeep/actions/workflows/release.yml)
[![Go 1.27+](https://img.shields.io/badge/Go-1.27%2B-00ADD8?style=flat-square&logo=go&logoColor=white)](https://go.dev)
[![Platform](https://img.shields.io/badge/platform-Windows%20%7C%20Linux%20%7C%20macOS-475569?style=flat-square)](#platform-support)
[![License](https://img.shields.io/badge/license-MIT-16a34a?style=flat-square)](LICENSE)

[![为什么](https://img.shields.io/badge/🤔_为什么-334155?style=flat)](#why) · [![特性](https://img.shields.io/badge/✨_特性-0d9488?style=flat)](#features) · [![安装](https://img.shields.io/badge/📦_安装-1e40af?style=flat)](#install) · [![快速开始](https://img.shields.io/badge/🚀_快速开始-16a34a?style=flat)](#quick-start) · [![命令](https://img.shields.io/badge/⌨️_命令-7c3aed?style=flat)](#command-reference) · [![原理](https://img.shields.io/badge/🔍_原理-0891b2?style=flat)](#how-it-works) · [![对比](https://img.shields.io/badge/⚖️_对比-b45309?style=flat)](#comparison) · [![平台](https://img.shields.io/badge/🖥️_平台-475569?style=flat)](#platform-support) · [![安全](https://img.shields.io/badge/🔒_安全-b91c1c?style=flat)](#security)

<sub><a href="README.en.md">English</a></sub>

</div>

## 目录

1. [为什么](#why) · 它解决什么麻烦
2. [特性](#features)
3. [安装](#install) · 预编译 / 源码
4. [快速开始](#quick-start) · 配置 + 第一次运行
5. [命令参考](#command-reference)
6. [工作原理](#how-it-works)
7. [与现成工具对比](#comparison)
8. [平台支持](#platform-support)
9. [安全说明](#security)
10. [Star History](#star-history)

---

<a id="why"></a>

## 1. 🤔 为什么

设想这么一个场景：你有一台远程机器，可能是实验室的 GPU 服务器，也可能是一台共享的云主机。它没有公网入口，你也没有 root。你想让它用上你本机跑着的一个服务，比如本机的 Clash 代理（`127.0.0.1:9974`）。办法是开一条 SSH 反向隧道，把本机的端口映射到远端去。

开一条隧道不难，难的是让它「断了能自己爬起来、平时不用人管」。现成的工具各有各的缺口：

| 方案 | 短板 |
|---|---|
| `autossh` | 没有原生 Windows 版（必须 WSL / MSYS2 / Cygwin）；做成服务要再包 NSSM/winsw；**不清理远端僵死 sshd 会话** |
| `frp` / `rathole` / `chisel` | 功能完备，但每台远端都要常驻服务端进程；无 root 的共享机不适合 |
| 手写 `ssh -N -R` + 计划任务 | 断网后远端半开会话占着转发端口，之后每次重连都 `remote port forwarding failed` 死循环；watchdog 探活进程还会在 Windows 上挂死 |

> tunkeep 做的事很单纯：替你盯着 `ssh -N -R` / `ssh -N -L` 这几个进程。反向隧道退出后，它先把远端那个还占着端口的僵死 sshd 会话清掉，再重连，免得一直报 `remote port forwarding failed`；本地转发则靠拨号本机的监听端口来判断隧道还活着。这样零远端安装的隧道，在 Windows 上也能没人值守地跑。

<a id="features"></a>

## 2. ✨ 特性

- 🪟 **Windows 原生单二进制**：Go 编译出一个 exe，不依赖 WSL / Cygwin，直接调用系统自带的 OpenSSH。
- 🛰️ **远端零安装**：只用远端本来就有的 sshd，不往上装任何东西，也不需要 root。
- 🗂️ **多主机、多端口**：一份 TOML 配置管所有主机。反向转发（如 `10974→9974`）和本地转发（如 `local_forwards = ["22043:22"]`，把本机 `127.0.0.1:22043` 映射到远端 `127.0.0.1:22`）都支持。
- 🔄 **断了能自愈**：反向隧道退出后，先清掉远端那些占着端口、属于你自己账号的僵死 `sshd: <user>` 会话，再重连。
- 📡 **定时探活**：反向转发去查远端的监听端口，本地转发直接拨本机的监听端口；都带硬超时，防止 Windows 上的 OpenSSH 卡死。连续几次探不通就重启隧道。
- 🧩 **单实例**：同一个 state 目录只让一个 supervisor 跑。用的是操作系统级文件锁，进程退出或机器重启后系统会自动放开，不会留下死锁。
- ⏰ **免管理员自启**：Windows 用计划任务（当前用户登录时触发）加一个隐藏的 VBS 启动器；Linux/macOS 给 `systemd --user` / `crontab` 片段。
- 🔦 **启动失败看得见**（Windows）：隐藏启动时如果 `tunkeep up` 起不来，致命错误会写进 `_supervisor.err.log`；VBS 启动器每 60 秒重试一次，最多重试 3 次。
- 🩺 **一键体检**：`doctor` 一次查完 ssh 客户端、连通性、远端端口、本机目标端口、自启注册这些。
- 📜 **日志和状态**：日志按大小轮转（5 MB × 3），`tunkeep status` 给出每台主机的状态表。

<a id="install"></a>

## 3. 📦 安装

### 下载预编译二进制

从 [Releases](https://github.com/Pinksheepa/tunkeep/releases/latest) 下载对应平台的压缩包，同页附 `checksums.txt`：

| 平台 | 产物 |
|---|---|
| Windows 10/11 (amd64) | `tunkeep_<version>_windows_amd64.zip` |
| Linux (amd64 / arm64) | `tunkeep_<version>_linux_amd64.zip`、`tunkeep_<version>_linux_arm64.zip` |
| macOS (amd64 / arm64) | `tunkeep_<version>_darwin_amd64.zip`、`tunkeep_<version>_darwin_arm64.zip` |

解压后把 `tunkeep`（Windows 上为 `tunkeep.exe`）放进 `PATH`，或直接用完整路径运行。

### 从源码构建

需要 Go 1.27+：

```bash
go build -o tunkeep.exe ./cmd/tunkeep   # Windows
go build -o tunkeep ./cmd/tunkeep       # Linux / macOS
```

<a id="quick-start"></a>

## 4. 🚀 快速开始

### 1. 编写配置

```toml
# Windows: %APPDATA%\tunkeep\config.toml
# Linux:   ~/.config/tunkeep/config.toml

[[hosts]]
name = "gpu-a"
target = "my-ssh-alias"                   # ~/.ssh/config 的 Host 别名或 user@host
forwards = ["9974:9974", "9975:9975"]     # 远端端口:本机端口

[[hosts]]
name = "gpu-b"
target = "user@host-b"
forwards = ["9974:9974"]
```

<details>
<summary><b>完整配置示例（含默认值）</b></summary>
<br/>

```toml
# tunkeep example config
# Windows default path: %APPDATA%\tunkeep\config.toml
# Linux/macOS default:  ~/.config/tunkeep/config.toml
# (override with --config or TUNKEEP_CONFIG)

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

### 2. 运行

```powershell
tunkeep up            # 前台运行 supervisor（Ctrl+C 停止）
tunkeep status        # 各主机状态表
tunkeep doctor        # 体检
tunkeep install       # 注册当前用户登录自启（Windows 计划任务，无需管理员）
tunkeep logs -f       # 查看日志
```

> [!TIP]
> 注册自启前先跑一次 `tunkeep doctor`：ssh 客户端、连通性、远端端口、本机目标端口、自启状态，一次看清。

<a id="command-reference"></a>

## 5. ⌨️ 命令参考

| 命令 | 作用 | 常用参数 |
|---|---|---|
| `tunkeep up` | 前台运行 supervisor | `--host NAME`（可重复）、`--config`、`--state-dir`、`--ssh-bin` |
| `tunkeep status` | 各主机状态表（含 HEAL KILLED / PROBE 列） | `--json`、`--state-dir` |
| `tunkeep doctor` | 一键体检（ssh / 连通性 / 端口 / 自启等），有 FAIL/warn 时退出码 4 | `--host NAME`、`--config`、`--state-dir`、`--ssh-bin` |
| `tunkeep install` | 注册登录自启（Windows 计划任务 + VBS 隐藏启动；Linux/macOS 写 `systemd --user` 单元） | `--config`、`--state-dir`、`--apply`（Linux/macOS 追加 `@reboot` crontab） |
| `tunkeep uninstall` | 删除自启注册与生成文件 | `--state-dir` |
| `tunkeep logs` | 查看 / 跟踪日志 | `--host NAME`、`-n N`、`-f` |
| `tunkeep version` | 版本信息 | - |

> [!NOTE]
> Windows 下，`tunkeep up` 异常退出后 VBS 启动器会每 60 秒重试一次，最多重试 3 次。隐藏启动期间的致命错误（配置错、找不到 ssh、单实例锁冲突等）记在 `logs/_supervisor.err.log`（默认在 `%LOCALAPPDATA%\tunkeep`）。

<a id="how-it-works"></a>

## 6. 🔍 工作原理

```mermaid
flowchart LR
    subgraph remote["远端主机（无 root）"]
        direction TB
        app["远端程序<br/>curl / agent"] --> rport["127.0.0.1:10974<br/>sshd 监听"]
    end
    subgraph local["本机（Windows）"]
        direction TB
        sup["tunkeep supervisor"] -.->|派生 / 监控| sshx["ssh.exe -N -R"]
        sshx --> lport["127.0.0.1:9974<br/>本机 Clash / 服务"]
    end
    rport <-->|SSH 反向隧道| sshx
```

每台主机一个 ssh 子进程，配一个状态机：

```mermaid
stateDiagram-v2
    direction LR
    [*] --> Connecting
    Connecting --> Up: 存活 ≥ fast_fail_sec
    Connecting --> Healing: 快速退出 / 绑定失败
    Up --> Healing: ssh 退出 / 探活连续失败
    Healing --> Backoff: 清理僵死会话（或跳过）
    Backoff --> Connecting: 退避到期
```

<a id="comparison"></a>

## 7. ⚖️ 与现成工具对比

| | autossh | frp / rathole | **tunkeep** |
|---|:---:|:---:|:---:|
| Windows 原生（无 WSL） | ✗ | ✓ | ✓ |
| 远端零安装、免 root | 需远端有 sshd | ✗ 需常驻服务端 | ✓ |
| 清理远端僵死转发会话 | ✗ | （协议上无此问题） | ✓ |
| 无管理员自启 | 需 WSL / NSSM 包一层 | 需额外包装 | ✓ 计划任务 + VBS |
| 多主机一份配置 | 需手写脚本 | ✓ | ✓ |

<a id="platform-support"></a>

## 8. 🖥️ 平台支持

| 平台 | `up` / `status` / `doctor` / `logs` | 自启方式 |
|---|:---:|---|
| **Windows 10/11**（主目标） | ✓ | `tunkeep install` → 当前用户计划任务 + VBS 隐藏启动（无需管理员） |
| **Linux / macOS** | ✓ | `tunkeep install` 写 `~/.config/systemd/user/tunkeep.service`；`--apply` 追加 `@reboot` crontab |

```bash
# Linux / macOS 自启
tunkeep install
systemctl --user daemon-reload && systemctl --user enable --now tunkeep
# 开机免登录启动需：loginctl enable-linger $USER
# 或改用 cron：tunkeep install --apply
```

<a id="security"></a>

## 9. 🔒 安全说明

- 不存任何密码或密钥。登录认证完全交给 OpenSSH 和你的 `~/.ssh/config`（`BatchMode=yes` 关掉交互式输入）。
- 自愈下手很克制：只动**和你登录账号同名**、**没有 `@pts/@notty` 后缀**（这正是 `ssh -N` 会话的样子）、**存活时间 ≥ `min_age`** 的 sshd 会话，别人的会话一概不碰。
- 转发端口只绑 `127.0.0.1`（反向转发绑在远端，本地转发绑在本机）。

<a id="star-history"></a>

## 10. 📈 Star History

[![Star History Chart](https://api.star-history.com/svg?repos=Pinksheepa/tunkeep&type=Date)](https://star-history.com/#Pinksheepa/tunkeep&Date)

## License

[MIT](LICENSE)
