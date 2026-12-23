# am — Apple Music in your terminal

A terminal Apple Music client for searching, browsing playlists, and playback.

<p align="center">
  <img src="docs/demo.gif" alt="Searching the catalogue, playing a track, and adding another to the queue without interrupting it" width="880">
</p>

<p align="center">
  <a href="https://github.com/kuzhienterprises/AppleMusicTUI/actions/workflows/ci.yml"><img src="https://github.com/kuzhienterprises/AppleMusicTUI/actions/workflows/ci.yml/badge.svg" alt="ci"></a>
  <a href="https://github.com/kuzhienterprises/AppleMusicTUI/releases"><img src="https://img.shields.io/github/v/release/kuzhienterprises/AppleMusicTUI?sort=semver&color=f0567a" alt="latest release"></a>
  <img src="https://img.shields.io/badge/go-1.26%2B-00ADD8?logo=go&logoColor=white" alt="go 1.26 or newer">
  <img src="https://img.shields.io/badge/platform-windows%20%7C%20macOS%20%7C%20linux-6f6f6f" alt="windows, macOS and linux">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-3da639" alt="MIT licence"></a>
</p>

## 这个 Fork 改了什么

本分支基于 [AppleMusicTUI v0.3.0](https://github.com/kuzhienterprises/AppleMusicTUI/tree/2ea19ef8a74f5abd2d54a21a2c82060a393ceed3)。请按下方步骤从源码构建本分支，页面中的安装脚本和发行包仍指向上游版本。

| 功能 | 变化 |
| --- | --- |
| 实时频谱 | Linux 支持通过 PulseAudio 或 PipeWire 的 PulseAudio 服务采集输出，优先读取播放器音频。Windows 继续使用 WASAPI。采集不到音频时柱条留空，离线演示才使用测试信号。 |
| 频谱显示 | 柱条跟随封面配色，底部与封面对齐，顶部留出曲目信息。目标刷新率为 60 FPS。按 `v` 或 `F8` 显示或隐藏。 |
| 歌词查找 | 优先用 Apple Music 的曲库 ID 获取歌词。查找失败时，先读本地 LRC 或 TXT 文件，再查 LRCLIB。匹配时核对歌名、歌手和已知时长。 |
| 歌词与进度 | 按 `y` 打开歌词。同步歌词每 500 毫秒跟随播放位置更新，未唱部分显示为灰色。无时间戳时用 `[` 和 `]` 翻页。进度条在两次查询之间平滑移动。 |
| 歌单与切歌 | 即使部分歌曲无法载入，只要 MusicKit 已确认初始队列且播放进度持续前进，播放器就能继续播放。限制重复切歌，切歌失败后仍可操作。播放多曲歌单的第一首时按 `p` 从头播放。 |
| 播放控制 | 播放时显示 ⏸，暂停时显示 ▶，图标提示空格键的下一步操作。正常播放中若网页连续 12 秒未收到终端状态查询，会尝试暂停，避免终端意外退出后继续出声。 |

开发期间试验的六种额外频谱样式和节奏小游戏已移除，当前保留实时柱状频谱。

**歌词隐私**　默认模式下，Apple 和本地都未找到歌词时，播放器会把歌名和歌手发送给 LRCLIB。设置 `AMQ_LYRICS=local` 可保留 Apple 和本地文件查询并关闭 LRCLIB。设置 `AMQ_LYRICS=apple` 则只查询 Apple。

**排查问题**　运行 `./bin/am spectrum-demo` 离线预览，播放音乐时用 `./bin/am spectrum-check` 检查输出采集。用 `./bin/am lyrics-check` 检查 Apple 歌词服务，或用 `./bin/am lyrics-check "歌名" "歌手" 257` 检查备用来源，末尾的歌曲时长以秒为单位，可省略。

## Local development

This independent version builds on [KuzhiEnterprises/AppleMusicTUI](https://github.com/kuzhienterprises/AppleMusicTUI) v0.3.0 under its [MIT license](LICENSE). Build the local source for these changes. The installers, badges and release links below belong to upstream.

```sh
go build -o bin/am ./cmd/am
./bin/am spectrum-demo
./bin/am spectrum-check
./bin/am playlists
```

Linux uses `parec` from `pulseaudio-utils` with PulseAudio or PipeWire's PulseAudio server. The player prefers its own marked stream when `pactl` can find it, then falls back to the output mix. Only output monitors are selected. Use `--spectrum-mix` for the full mix or `--no-spectrum` to disable capture. No audio is saved. The offline demo sends a generated test signal through the same Go analyser. Use `n` and `p` to cycle covers, space to pause, and `q` to exit.

The web player can accept a partially loaded initial queue after MusicKit confirms the request and playback advances. A rejected skip keeps the controls usable. Pressing `p` on the first song of a multi-song queue restarts the song. If the terminal disconnects during normal playback, the page attempts to pause after 12 seconds without a status poll.

### Tests

```sh
go test ./...
go vet ./...
node --test internal/player/session.test.cjs
```

The standalone JavaScript tests use Node's built-in test runner and a mock player. Node is optional for the Go build.

## Upstream installation

### The installer

macOS and Linux:

```sh
curl -fsSL https://raw.githubusercontent.com/kuzhienterprises/AppleMusicTUI/main/install.sh | sh
```

Windows, in PowerShell:

```powershell
irm https://raw.githubusercontent.com/kuzhienterprises/AppleMusicTUI/main/install.ps1 | iex
```

Both detect your operating system and CPU, download the matching release, verify it against that release's `checksums.txt`, install it to `~/.local/bin` (macOS and Linux) or `%LOCALAPPDATA%\Programs\am` (Windows), add that directory to your `PATH`, and finish by running `am doctor` to report what is still missing. Neither needs administrator rights, and both are short enough to read before you pipe them.

`-Version v0.1.1` or `--version v0.1.1` pins a release, `--dir` installs elsewhere, and `--uninstall` / `-Uninstall` reverses the install. `-WithMpv` on Windows and `--with-mpv` elsewhere install mpv as well.

### Prebuilt binaries

Or download the latest [release](https://github.com/kuzhienterprises/AppleMusicTUI/releases/latest) yourself: archives are `am_<version>_<os>_<arch>.zip` for Windows and `am_<version>_<os>_<arch>.tar.gz` for macOS and Linux, and every release ships `checksums.txt` so you can verify the archive before extracting it.

### With Go

```sh
go install github.com/kuzhienterprises/AppleMusicTUI/cmd/am@latest
```

Ensure `$(go env GOPATH)/bin` is on `PATH` (on Windows, `%USERPROFILE%\go\bin`).

### From source

```sh
git clone https://github.com/kuzhienterprises/AppleMusicTUI
cd AppleMusicTUI
go build -o bin/am ./cmd/am
```

### Let your agent do it

If you use a coding agent that can run shell commands (Claude Code, Codex, Cursor, ...), paste this in:

> Install `am`, the Apple Music terminal client at https://github.com/kuzhienterprises/AppleMusicTUI. Run the installer that repository ships for my platform: `install.sh` on macOS and Linux, `install.ps1` on Windows. It detects the operating system and CPU, verifies the download against the release's `checksums.txt`, installs `am` and puts it on my `PATH`. If that fails, fall back to `go install github.com/kuzhienterprises/AppleMusicTUI/cmd/am@latest`, or to the archive for my platform from the latest release, verified against `checksums.txt`. Then run `am --version` and `am doctor` and report anything still missing, including a Chromium browser or mpv for previews. Never run `am login` and never handle my Apple credentials — signing in is my job. Ask before installing anything else.

## Requirements and playback

A Chromium browser (Chrome or Edge) is needed for sign-in and full-length playback. Full-length playback drives Apple's own web player over the DevTools protocol in a Chrome or Edge window parked off-screen. Nothing decrypts audio or circumvents DRM. When signed out, playback falls back to Apple's 30-second previews through mpv. An Apple Music subscription is needed for full-length tracks and library access.

The spectrum uses output monitors on Linux and WASAPI loopback on Windows. When capture is unavailable the bars stay silent. Go 1.26+ is needed only to build from source.

`am doctor` checks the local setup:

```text
✓ settings directory is writable — <config directory>
✓ developer token can be obtained — valid until <date>
✓ signed in to Apple Music — storefront <code>
✓ player daemon — running and warm (pid <pid>, port <port>)
✓ mpv is installed — mpv <version>
✓ a Chromium browser is available — <browser path>
✓ interactive terminal detected — full-screen interface will be used
✓ recommendations can ask a model - OpenAI gpt-6-luna
✓ spectrum can read the audio output — WASAPI loopback on the default output device

✓ Everything needed for search and playback is ready.
```

## Quick start

```sh
am doctor
am login
am playlists
am search "instant crush"
am play "instant crush"
am playlist "Late Night"
am status
```

`login` opens a browser for you to sign in. The app commands are `doctor`, `login`, `status`, `search`, `playlists`, `playlist`, `play`, `recommend` and `config`, plus `daemon` for the warm player described below.

Global flags: `--plain` never takes over the terminal, `--engine auto|full|preview` chooses how playback runs, `--headless` runs the playback browser with no window at all instead of parking one off-screen, `--no-daemon` never keeps a player warm between commands, `--radio` keeps the queue going with recommendations when it runs out, `--storefront us` pins a storefront, `--verbose` adds diagnostic detail, and `--json` prints machine-readable output on `search`, `playlists` and `status`.

## The warm player

Starting the browser is the slow part of playing a track. Chrome takes a few seconds to open its debugger, Apple's page takes a few more to load, and the decryption handshake takes a few more after that — and none of that work depends on what you asked to play. So `am` does it once and keeps the result.

After the first command, a small background process keeps the browser alive with the player page loaded. The next command attaches to that page instead of starting from scratch, and the first sound arrives in a couple of seconds rather than twenty. The background player is still Apple's own web player doing Apple's own DRM; nothing about what plays changes, only how long you wait for it.

It stops itself after fifteen minutes of not being used. `am daemon --stop` stops it now, `am daemon` starts it in the foreground if you want it warm before you do anything else, and `--no-daemon` turns it off and starts a fresh browser every time.

The warm player is a shortcut, never a dependency: if the browser behind it has gone away, `am` starts a fresh one rather than failing the command.

```sh
am daemon            # keep a warm player in the foreground
am daemon --stop     # stop the background one
```

`am --verbose` prints where the time went, which is the quickest way to see what is slow on your machine:

```text
browser boot: process 3.8s, page target 100ms, MusicKit 5.4s, queue 2.2s, first sound 20.2s (page: DOM 1.8s, load 2.4s)
```

## Controls

| Key | Action |
| --- | --- |
| `space` | Pause or resume |
| `←` `→` | Seek ∓5s, or 30s with `shift` |
| `↑` `↓` | Volume |
| `n` / `p` | Next or previous track |
| `a` | Toggle queue |
| `/` | Search and add to queue |
| `y` | Show or hide lyrics |
| `v` or `F8` | Toggle spectrum |
| `[` / `]` | Page through untimed lyrics |
| `?` | Show keys |
| `esc` | Close an overlay, then quit |
| `q` | Quit |

## Live spectrum

The bars follow the cover colours and target 60 FPS. Press `v` or `F8` to toggle the display. The bars go silent when no audio is available.

## Lyrics

Synced lyrics follow the playback position reported by the player every 500 ms (2 Hz).

Press `y` to open the lyrics panel. The current line follows the playhead and upcoming lines are grey. The player first requests the song's catalogue lyrics from Apple. If Apple has no lyrics or the request fails, the player checks `$XDG_DATA_HOME/am/lyrics` (default `~/.local/share/am/lyrics`) for `Artist - Title.lrc` or `Artist - Title.txt`. Set `AMQ_LYRICS_DIR` to choose a different directory.

In the default `auto` mode, if no local file matches, the artist and title are sent to [LRCLIB](https://lrclib.net/) with no Apple credentials. Track length is checked locally. Set `AMQ_LYRICS=local` to disable LRCLIB or `AMQ_LYRICS=apple` to disable both fallbacks. Use `am lyrics-check` to check the Apple hosts or `am lyrics-check "title" "artist" 257` to check the fallback for a recording. Duration in seconds is optional.

## Recommendations

`am recommend` reads your recently played history from Apple Music, gathers real tracks from the catalogue around it, has an OpenAI model rank them, and plays what it picks.

The shape is the one the streaming services use, in three steps:

1. **Retrieve.** The catalogue supplies the candidates, not the model: the popular songs of the artists you play, plus the storefront chart. Only playable recordings that exist are considered, and anything you have just played, anything already queued, and covers and karaoke versions are dropped.
2. **Rank.** The model sees your recent plays, the scenes they fall into (Tamil, Bollywood, pop, hip-hop, R&B), the artists you play most, and a numbered shortlist of about sixty tracks. It picks by number and gives a reason. It cannot name a track that is not on the list, so a plausible-sounding song that does not exist cannot reach the queue.
3. **Re-rank.** Go enforces what a model is bad at counting: one track per artist, at most half the batch from any one scene, and a shortlist that is balanced across scenes before the model ever sees it. That is what stops the scene you play most from becoming the whole queue.

The history is Apple's rather than this terminal's: it is the same list your phone and your laptop contribute to, so the first run already has something to work with. The names of your playlists go with it, because "Late Night" and "Gym" say more per word than another row of track titles. That summary is all the model sees, and it sees it only when you give it a key.

```sh
am config env                    # create the env file, then put OPENAI_API_KEY=sk-... in it
am recommend                     # gather, rank, play
am recommend --count 5 --print   # just the list, with a reason for each
```

A key can live in three places, and the first one that is set wins: `OPENAI_API_KEY` in the environment, the env file `am config env` creates, and the saved settings (`am config set openaiKey`). The env file is a plain `KEY=VALUE` file, owner-only, read before every command, and never sent anywhere except to the model it names. The key goes on its own line, not after the `#` the example uses.

`--model` picks another model, `--window` sets how much history to read (up to 90 plays), and `--json` prints the resolved tracks for a script.

It does not stop when the batch does. As the last track starts, `am recommend` asks for five more, and keeps asking: the queue runs until you quit. `--once` plays a single batch instead. The same extension works anywhere, so `am play "instant crush" --radio` and `am playlist "Late Night" --radio` turn any queue into one that keeps going, and `Ctrl-C` is still the way out.

The key is the only part that costs money, and the default model is the cheapest one that is good at this: a shortlist and a history in, ten numbers out, well under a cent. A radio session pays that once per five tracks.

## Interface

```
╭────────────────────────────────────────────────────────────╮
│  ♫ Apple Music                      1/2   ◖━━━━━━━━○ 100%  │
│                                                            │
│  ▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀    Varnajaalam                       │
│  ▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀    Vishnu Vijay +3                   │
│  ▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀    Bethlehem Kudumba Unit (OST)      │
│  ▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀                                      │
│  ▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀    ▂▄▅▆▇█▇▆▅▄▃▂   ▃▅▇█▆▄▂            │
│  ▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀    ▆██████▇▅▄▃▂▁   ▅███▇▅▃▂          │
│  ▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀                                      │
│  ▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀                                      │
│                                                            │
│  ⏸  00:23  ━━━━━━●───────────────────────────────── 03:23  │
│                                                            │
│  Up next  ›  Track 2 — Artist                              │
│                                                            │
│  Playing...                                                │
│                                                            │
│  space play   ←→ seek   ↑↓ vol   n/p track                 │
│  a queue   / search   y lyrics   v viz   ? help   q quit   │
╰────────────────────────────────────────────────────────────╯
```

## Troubleshooting

| Issue | What to check |
| --- | --- |
| `am doctor` reports no Chromium browser | Install Chrome or Edge; needed for sign-in and full-length playback. |
| `am doctor` reports no mpv | Install mpv for 30-second preview playback; `am doctor` names the command for your system. |
| `am: command not found` after installing | Open a new terminal so the `PATH` change takes effect. |
| macOS refuses to run `am` | Only archives unzipped through a browser carry the quarantine flag: `xattr -d com.apple.quarantine ~/.local/bin/am`. |
| Full-length playback falls back to previews | Sign in with `am login`; full-length playback requires an active session. |
| Spectrum unavailable | On Linux install pulseaudio-utils, then run `am spectrum-check` while audio is playing. |
| `am recommend` says there is no OpenAI key | Set `OPENAI_API_KEY`, or run `am config set openaiKey <key>`. |

## How it works

A Chromium page is started off-screen and never shown; `--headless` skips the window entirely. `am` talks to it over the DevTools protocol, and MusicKit in that page does the catalogue queries and plays full-length tracks through Apple's own player; the terminal is the remote control. A background daemon keeps that page loaded between commands, so the browser is started once rather than once per song. Signed out, previews are played by mpv over an IPC socket, with no browser at all. The spectrum reads output samples through WASAPI on Windows or PulseAudio-compatible monitors on Linux.

## Legal

For personal use; not affiliated with or endorsed by Apple. Full-length playback uses Apple's own web player; nothing here decrypts audio or circumvents DRM. Recommendations send a summary of your listening history to OpenAI, and only when you configure a key for them.

## License

[MIT](LICENSE) © 2026 KuzhiEnterprises
