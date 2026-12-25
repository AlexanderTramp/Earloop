<div align="center" style="text-align: center;">
  <p align="center" style="text-align: center;">
    <img src="assets/logo/earloop-icon-512.png" width="96" height="96" alt="Earloop 图标">
  </p>
  <h1 align="center" style="text-align: center;">Earloop</h1>
  <p align="center" style="text-align: center;"><strong>用真实音视频练英语听说。</strong></p>
  <p align="center" style="text-align: center;">订阅抖音、YouTube、B站、播客与文档，逐句聆听、跟读、听写与复习。免费开源，数据保存在本机。</p>
  <p align="center" style="text-align: center;">听力上不去，往往不是听得不够多，而是听的材料大半听不懂。Earloop 让每句话都可理解、可回看、可复习——把无效背景音，变成可回收的刻意练习。</p>
  <p align="center" style="text-align: center;">
    <strong><a href="https://github.com/AlexanderTramp/Earloop/releases">下载 macOS / Windows 版</a></strong>
    &nbsp;·&nbsp; <a href="#抖音博主变成你的英语听力库">抖音精听</a>
    &nbsp;·&nbsp; <a href="#由易到难练透每一句">练习方式</a>
    &nbsp;·&nbsp; <a href="#安装与开发">安装与开发</a>
    &nbsp;·&nbsp; <a href="#交流与反馈">交流群</a>
    &nbsp;·&nbsp; <a href="docs/details.md">详细手册</a>
  </p>
  <p align="center" style="text-align: center;">
    <a href="https://github.com/AlexanderTramp/Earloop/stargazers"><img src="https://img.shields.io/github/stars/AlexanderTramp/Earloop?style=flat&label=Stars" alt="GitHub Stars"></a>
    <a href="https://github.com/AlexanderTramp/Earloop/releases/latest"><img src="https://img.shields.io/github/v/release/AlexanderTramp/Earloop?style=flat&label=%E6%9C%80%E6%96%B0%E7%89%88%E6%9C%AC" alt="最新版本"></a>
  </p>
  <p align="center" style="text-align: center;">
    <img src="docs/screenshots/study-workbench.png" width="900" alt="双栏学习工作台，左侧播放课程，右侧逐词听写并检查答案">
  </p>
</div>

> 界面截图由 Earloop 桌面端在无窗口测试中生成，素材与学习进度均为示例。

## 抖音博主变成你的英语听力库

- **单条链接，顺手订阅**：粘贴一条抖音视频链接，直接勾选「同时订阅该博主」，一步归入订阅并开始练习，不重复导入。
- **点哪条，下哪条**：博主主页采用 3∶4 作品网格，封面左下角直接显示学习进度，不预占硬盘。
- **画面双语字幕与重点词自动提取**：自动识别视频底部的双语硬字幕与博主标亮的重点表达（macOS / Windows 通用），无字幕时自动回退本地语音转写。

<table>
  <tr>
    <th width="50%">粘贴单条链接 · 顺手订阅博主</th>
    <th width="50%">抖音博主主页 · 封面直看学习进度</th>
  </tr>
  <tr>
    <td><a href="docs/screenshots/douyin-import.png"><img src="docs/screenshots/douyin-import.png" width="100%" alt="粘贴抖音单条视频链接并一键同时订阅博主"></a></td>
    <td><a href="docs/screenshots/douyin-profile.png"><img src="docs/screenshots/douyin-profile.png" width="100%" alt="抖音博主主页 3:4 作品网格与学习进度"></a></td>
  </tr>
</table>

## 拿来就能练的素材来源

- **视频与播客订阅**：抖音、YouTube、哔哩哔哩、BBC Learning English（自带官方练习题）、小宇宙、Apple Podcasts、RSS 与 OPML。首次启动提供国内 / 国外推荐节目。
- **内置教材**：《新概念英语》全四册 276 篇课文，美音朗读、逐句双语字幕与随句插图。
- **本地音视频与文档**：导入本地音视频（自动匹配同名字幕）或 TXT、DOCX、文字型 PDF，支持本机离线朗读、自定义分组与封面。

<p align="center">
  <img src="docs/screenshots/home.png" width="900" alt="学习大厅中的本轮进度、今日复习和最近学习">
</p>

## 由易到难练透每一句

先听清，再听懂：听写练习打磨耳朵，观看聆听建立理解，口语跟读练输出。点击右侧任意一句字幕即可跳转播放，配合单句循环、AB 区间循环与倍速反复精听。

| 模式 | 练习方式 |
| --- | --- |
| **观看聆听** | 带字幕听 → 关键词盲听 → 完全盲听（保留视频画面） |
| **口语跟读** | 逐句跟读 / 连续跟读，录音回放对比原声 |
| **听写练习** | 听音选词 → 听音填空 → 整句听写（自动标出漏词与错词） |
| **定期复习** | 听写错句与收藏生词按计划到期复习（每轮 5 句 / 10 词） |

![左右双栏学习工作台，右侧展示逐词听写输入框](docs/screenshots/study-workbench.png)

- **点词即查**：内置离线词典，点击字幕中的单词或高亮表达直接看释义并收藏。可在「设置 → 学习与生词 → 查词」按需下载约 6.9 MB 的 ECDICT 扩展词库包，补充人名、专名和生词；查不到的词会给出下载入口。
- **AI 能力可选**：未配置 AI 时，离线转写、离线翻译、离线朗读与查词均可正常使用；配置 AI 后可使用句子语法分析与整集精听。
- **整集精听**：按重点词汇、难点词汇、专业词汇、长难句、固定搭配/惯用表达、口语/非正式表达、听音难点七类整理整集；点击条目跳回原句回放，词条与搭配可单独发音；听写中写错的词标出「听错过」并排在前面，条目可收藏。
- **本地优先**：所有素材、字幕、录音与学习记录均保存在本机。

## 安装与开发

| 平台 | 安装包 | 说明 |
| --- | --- | --- |
| macOS · Apple 芯片 | `-macos-arm64.dmg` | 拖入「应用程序」；首次打开若被拦截，在「系统设置 → 隐私与安全性」点「仍要打开」。 |
| macOS · Intel | `-macos-x86_64.dmg` | 同上。 |
| Windows 10/11 · 64 位 | `-windows-x86_64-setup.exe` | 运行安装程序即可。 |

从源码运行（需要 Go 1.27.3+）：

```sh
go tool mygo dev
go test ./... -count=1
```

## 可选：本机 WhisperX 转写

Earloop 优先使用本机安装的 WhisperX 3.8.6 转写音频；只有未安装 WhisperX 时才使用内置的 CrispASR 兼容引擎。应用不会自动安装 WhisperX 或 Python，安装后会自动发现，也可通过环境变量指定。

### 安装与发现

需要 Python 3.12 与 [uv](https://docs.astral.sh/uv/)。macOS 和 Windows 使用同一条安装命令：

```sh
uv tool install "whisperx==3.8.6" --python 3.12
```

应用按以下顺序查找 WhisperX 使用的 Python：

1. 环境变量 `EARLOOP_WHISPERX_PYTHON`：指向绝对路径，例如 `~/.local/share/uv/tools/whisperx/bin/python`。
2. `UV_TOOL_DIR` 指定的 uv 工具目录下的 `whisperx/bin/python`（Windows 为 `whisperx\Scripts\python.exe`）。
3. uv 默认工具目录：macOS / Linux 为 `$XDG_DATA_HOME/uv/tools`（默认 `~/.local/share/uv/tools`），Windows 为 `%APPDATA%\uv\data\tools`。可用 `uv tool dir` 查看实际目录。

安装后重启 Earloop，在「设置 → 转写与工具 → 自动转写」的「识别引擎」会显示当前使用的引擎。若 WhisperX 已安装但运行失败，应用会明确报错，不会悄悄切换到 CrispASR。音频由应用管理的 FFmpeg 在本机解码，WhisperX 以 CPU int8 运行。

首次使用 WhisperX 转写或词级对齐时，所选 Whisper 模型和对齐模型会从 Hugging Face 下载，无需账号或登录；应用会先在现有组件确认框中说明大小并等待确认，提前准备全部组件时除外。官方字幕的后台词级对齐只在对应模型已经确认下载后运行；若本机模型缓存已缺失，运行时仍会重新下载所需模型。

更多说明（CEFR 分级表、复习机制、快捷键、打包与发版）见 [详细手册](docs/details.md)。macOS 读取浏览器 Cookie 仅涉及「文件与文件夹」中的其他 App 数据访问（不是自动化控制 Chrome）；使用 Developer ID 稳定签名有助于减少升级后的重复授权，但不能保证系统永不重新询问。

## 交流与反馈

- **QQ 交流群**：`795249199`
- **问题反馈**：[GitHub Issues](https://github.com/AlexanderTramp/Earloop/issues)

<img src="assets/qq-group-qr.jpg" width="220" alt="Earloop QQ 交流群二维码（群号 795249199）">

## Star 增长

<a href="https://star-history.com/#AlexanderTramp/Earloop&Date">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=AlexanderTramp/Earloop&type=Date&theme=dark">
    <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/svg?repos=AlexanderTramp/Earloop&type=Date">
    <img alt="Earloop 的 GitHub Star 增长曲线" src="https://api.star-history.com/svg?repos=AlexanderTramp/Earloop&type=Date" width="720">
  </picture>
</a>

## 致谢与许可

- 产品与交互参考：[Echo-Loop](https://github.com/echo-loop/Echo-Loop)、[SubCast](https://github.com/echo-loop/SubCast)、[Trancy](https://www.trancy.org/)、[VidBee](https://github.com/nexmoe/VidBee)、[magpie](https://github.com/yetone/magpie)、[Read Frog](https://github.com/mengxi-ream/read-frog)。
- 核心组件与资源：[MyGo](https://github.com/egoist/mygo)、[yt-dlp](https://github.com/yt-dlp/yt-dlp)、[FFmpeg](https://github.com/FFmpeg/FFmpeg)、[CrispASR](https://github.com/CrispStrobe/CrispASR)、[WhisperX](https://github.com/m-bain/whisperX)、[whisper.cpp](https://github.com/ggml-org/whisper.cpp)、[RapidOcrOnnx](https://github.com/RapidAI/RapidOcrOnnx)、[open-learner-dict](https://github.com/greypapl/open-learner-dict)、[ECDICT](https://github.com/skywind3000/ECDICT)、[iChochy/NCE](https://github.com/iChochy/NCE)、[xiao2shiqi/visual-nce](https://github.com/xiao2shiqi/visual-nce)。
- 本项目采用 [MIT License](LICENSE)，第三方许可详见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。
