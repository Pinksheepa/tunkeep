<div align="center">

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="assets/logo-dark.svg">
  <source media="(prefers-color-scheme: light)" srcset="assets/logo-light.svg">
  <img src="assets/logo-light.svg" alt="tunkeep" width="108" height="108">
</picture>

# tunkeep

**Windows 原生、零远端安装、无需管理员权限的 SSH 隧道守护（反向 + 本地转发）**

[![Release](https://img.shields.io/github/v/release/Pinksheepa/tunkeep?style=flat-square&label=release)](https://github.com/Pinksheepa/tunkeep/releases)
[![Release workflow](https://img.shields.io/github/actions/workflow/status/Pinksheepa/tunkeep/release.yml?style=flat-square&label=release%20workflow)](https://github.com/Pinksheepa/tunkeep/actions/workflows/release.yml)
[![Go 1.27+](https://img.shields.io/badge/Go-1.27%2B-00ADD8?style=flat-square&logo=go&logoColor=white)](https://go.dev)
[![Platform](https://img.shields.io/badge/platform-Windows%20%7C%20Linux%20%7C%20macOS-475569?style=flat-square)](#平台支持)
[![License](https://img.shields.io/badge/license-MIT-16a34a?style=flat-square)](LICENSE)

<sub><a href="README.en.md">English</a></sub>

[为什么](#为什么) · [特性](#特性) · [安装](#安装) · [快速开始](#快速开始) · [命令参考](#命令参考) · [工作原理](#工作原理) · [对比](#与现成工具对比) · [平台支持](#平台支持) · [安全说明](#安全说明)

</div>

---

## 为什么

要把一台没有公网入口、也没有 root 的远端主机（实验室 GPU 服务器、共享云 VM）上的某个本地端口，通过 SSH 反向隧道映射回自己本机上的服务（例如本机 Clash 的 `127.0.0.1:9974`）。

现成工具各有短板：

| 方案 | 短板 |
|---|---|
| `autossh` | 没有原生 Windows 版（必须 WSL / MSYS2 / Cygwin）；做成服务要再包 NSSM/winsw；**不清理远端僵死 sshd 会话** |
| `frp` / `rathole` / `chisel` | 功能完备，但每台远端都要常驻服务端进程；无 root 的共享机不适合 |
| 手写 `ssh -N -R` + 计划任务 | 断网后远端半开会话占着转发端口，之后每次重连都 `remote port forwarding failed` 死循环；watchdog 探活进程还会在 Windows 上挂死 |

> tunkeep 只做一件事：**托管 `ssh -N -R/-L` 进程的生命周期**。反向转发退出后自动修复“占着端口的僵死 sshd 会话”；本地转发则通过拨号本机监听端口探活，让零远端安装的隧道在 Windows 上也能无人值守运行。

## 特性

- **Windows 原生单二进制**（Go）：无 WSL / Cygwin 依赖，直接驱动系统 OpenSSH
- **零远端安装**：只复用远端已有的 sshd，不装任何东西、不需要 root
- **多主机 + 多端口转发**：一份 TOML 配置管理所有主机，支持反向转发（如 `10974→9974`）和本地转发（如 `local_forwards = ["22043:22"]`，把本机 `127.0.0.1:22043` 映射到远端 `127.0.0.1:22`）
- **自愈**：反向转发退出后，在远端清理自己用户名下的裸 `sshd: <user>` 僵死转发会话，再重连
- **探活**：反向转发定时检查远端监听端口，本地转发定时拨号本机监听端口（硬超时，防 Windows OpenSSH 挂死）；连续失败自动重启隧道
- **单实例保证**：同一 state 目录只允许一个 supervisor 运行；OS 文件锁在进程退出或系统重启后由系统自动释放
- **无管理员自启**：Windows 计划任务（当前用户登录触发）+ VBS 隐藏启动；Linux/macOS 提供 `systemd --user` / `crontab` 片段
- **启动失败可查**（Windows）：隐藏启动时 `tunkeep up` 的致命错误写入 `_supervisor.err.log`；VBS 启动器每 60 秒重试一次，最多 3 次
- **诊断**：`doctor` 一键检查 ssh 客户端、连通性、远端端口状态、本机目标端口、自启注册状态
- **日志与状态**：按大小轮转日志（5 MB × 3），`tunkeep status` 输出各主机状态表

## 安装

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

## 快速开始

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
> 注册自启前先跑一次 `tunkeep doctor` 体检：ssh 客户端、连通性、远端端口、本机目标端口、自启状态一次看清。

## 命令参考

| 命令 | 作用 | 常用参数 |
|---|---|---|
| `tunkeep up` | 前台运行 supervisor | `--host NAME`（可重复）、`--config`、`--state-dir`、`--ssh-bin` |
| `tunkeep status` | 各主机状态表（含 HEAL KILLED / PROBE 列） | `--json`、`--state-dir` |
| `tunkeep doctor` | 8 项体检，存在 FAIL/warn 时退出码 4 | `--host NAME`、`--config`、`--state-dir`、`--ssh-bin` |
| `tunkeep install` | 注册登录自启（Windows 计划任务 + VBS 隐藏启动；Linux/macOS 写 `systemd --user` 单元） | `--config`、`--state-dir`、`--apply`（Linux/macOS 追加 `@reboot` crontab） |
| `tunkeep uninstall` | 删除自启注册与生成文件 | `--state-dir` |
| `tunkeep logs` | 查看 / 跟踪日志 | `--host NAME`、`-n N`、`-f` |
| `tunkeep version` | 版本信息 | - |

> [!NOTE]
> Windows 下 VBS 启动器会在 `tunkeep up` 异常退出后每 60 秒重试一次，最多 3 次；隐藏启动期间的致命错误（配置错误、找不到 ssh、单实例锁冲突等）记录在 `logs/_supervisor.err.log`（默认位于 `%LOCALAPPDATA%\tunkeep`）。

## 工作原理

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

每个主机一个 ssh 子进程 + 一个状态机：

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

## 与现成工具对比

| | autossh | frp / rathole | **tunkeep** |
|---|:---:|:---:|:---:|
| Windows 原生（无 WSL） | ✗ | ✓ | ✓ |
| 远端零安装、免 root | 需远端有 sshd | ✗ 需常驻服务端 | ✓ |
| 清理远端僵死转发会话 | ✗ | （协议上无此问题） | ✓ |
| 无管理员自启 | 需 WSL / NSSM 包一层 | 需额外包装 | ✓ 计划任务 + VBS |
| 多主机一份配置 | 需手写脚本 | ✓ | ✓ |

## 平台支持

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

## 安全说明

- 不保存任何密码/密钥：鉴权完全交给 OpenSSH 和你的 `~/.ssh/config`（`BatchMode=yes` 禁止交互输入）
- 自愈动作是保守的：只处理**与登录用户同名**、**无 `@pts/@notty` 后缀**（`ssh -N` 会话特征）、**存活 ≥ `min_age`** 的 sshd 会话，不碰他人会话
- 转发端口只绑定 `127.0.0.1`（反向转发绑定在远端，本地转发绑定在本机）

## License

[MIT](LICENSE)
