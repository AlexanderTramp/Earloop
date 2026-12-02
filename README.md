<div align="center">
  <p align="center">
    <img src="assets/logo/earloop-icon-512.png" width="96" height="96" alt="Earloop 图标">
  </p>
  <h1 align="center">Earloop</h1>
  <p align="center"><strong>用喜欢的视频和播客，逐句练英语。</strong></p>
  <p align="center">哪句没听清，就点字幕回到原声。跟读、听写，下一次复习再听那些漏掉的词。</p>
  <p align="center">
    <strong><a href="https://github.com/AlexanderTramp/Earloop/releases">下载 macOS / Windows 版</a></strong>
    &nbsp;·&nbsp; <a href="#快速开始">快速开始</a>
    &nbsp;·&nbsp; <a href="#功能">功能</a>
    &nbsp;·&nbsp; <a href="docs/details.md">使用与开发说明</a>
  </p>
  <p align="center">
    <img src="docs/screenshots/playback.png" width="900" alt="Earloop 播放页，左侧是节目订阅，中间播放视频，右侧是可点击定位的双语字幕">
  </p>
</div>

## Earloop 适合哪些练习？

- **想用手头的素材练英语。** 导入本地音视频、YouTube 视频或播客。有字幕就直接用，没有字幕可以在本机转写。

## 快速开始

1. **安装。** 从 [GitHub Releases](https://github.com/AlexanderTramp/Earloop/releases) 下载对应平台的安装包，参见[安装与更新](#安装与更新)。
2. **选择地区，等默认素材就绪。** 首次启动时选择「国内」或「国外」。组件准备好后，Earloop 会订阅对应的推荐节目并下载各节目的最新一集。
3. **开始练。** 从首页打开已准备好的素材，点右侧字幕定位。右上角切到「专注」，选择观看聆听、口语跟读或听写练习。

想练自己的素材，可以随时点侧栏「＋」添加链接或本地文件。

### 默认节目示例

#### 国内

| 学习类 | 实时类 |
| --- | --- |
| ![6 Minute English 封面](docs/show-covers/6-minute-english.jpg) [6 Minute English](https://www.xiaoyuzhoufm.com/podcast/5e4b906a418a84a046e36af6) | ![CGTN Headline News 封面](docs/show-covers/cgtn-headline-news.jpg) [CGTN Headline News](https://podcasts.apple.com/us/podcast/headline-news/id1483020181) |
| ![Luke's English Podcast 封面](docs/show-covers/luke-english-podcast.jpg) [Luke's English Podcast](https://www.xiaoyuzhoufm.com/podcast/5e32801c418a84a046120206) | ![CD Voice 封面](docs/show-covers/cd-voice.jpg) [CD Voice](https://www.ximalaya.com/album/3987311) |
| | ![TED Talks Daily 封面](docs/show-covers/ted-talks-daily.jpg) [TED Talks Daily](https://www.xiaoyuzhoufm.com/podcast/5e4b9067418a84a046e35aef) |

#### 国外

| 学习类 · BBC | 学习类 · YouTube | 实时类 |
| --- | --- | --- |
| ![6 Minute English 封面](docs/show-covers/6-minute-english.jpg) [6 Minute English](https://www.bbc.co.uk/learningenglish/english/features/6-minute-english) | ![All Ears English 封面](docs/show-covers/all-ears-english.jpg) [All Ears English](https://www.youtube.com/channel/UCajKaiBJSwYcDFbfMICpSpA) | ![FT News Briefing 封面](docs/show-covers/ft-news-briefing.jpg) [FT News Briefing](https://www.ft.com/ft-news-briefing) |
| ![Real Easy English 封面](docs/show-covers/real-easy-english.jpg) [Real Easy English](https://www.bbc.co.uk/learningenglish/english/features/real-easy-english) | ![English with Evie 封面](docs/show-covers/english-with-evie.jpg) [English with Evie](https://www.youtube.com/channel/UC0y5KsJPqgkH-yeuJBJQOKg) | ![The Intelligence 封面](docs/show-covers/the-intelligence.jpg) [The Intelligence](https://shows.acast.com/theintelligencepodcast) |
| ![The English We Speak 封面](docs/show-covers/the-english-we-speak.jpg) [The English We Speak](https://www.bbc.co.uk/learningenglish/english/features/the-english-we-speak) | ![English by Jay 封面](docs/show-covers/english-by-jay.jpg) [English by Jay](https://www.youtube.com/channel/UCXtj403nEjWU073xESSMi9w) | |
| ![Learning English from the News 封面](docs/show-covers/learning-english-from-the-news.jpg) [Learning English from the News](https://www.bbc.co.uk/learningenglish/english/features/learning-english-from-the-news_2026) | ![Volka English 封面](docs/show-covers/volka-english.jpg) [Volka English](https://www.youtube.com/channel/UCcvjK35lDPZTlkIrrwxpepg) | |

## 功能

### 用你本来就想看的内容练英语

可以订阅 YouTube 频道和播客，也可以直接添加一集节目或导入本地音视频。支持 BBC Learning English、小宇宙、Apple Podcasts、RSS 和音频直链。已经在别处订阅的节目，可以通过 OPML 一次导入。

本地音视频会自动配对同名的 SRT 或 VTT。没有可用字幕时，Earloop 用本机 Whisper 转写，第一批字幕出来就能开始听。

![添加素材页提供节目搜索、链接解析、本地文件和 OPML 导入入口](docs/screenshots/import.png)

### 听不清哪句，就回到哪句

在右侧字幕里点一句，就能从那句开始播放。可以放慢语速、循环本句，只看关键词，或者把字幕全部藏起来，听完再查看原句。

字幕如果断在半句话中间，可以用「语音纠正断句」。Whisper 在本机识别实际停顿，结合句末标点建议合并或拆分。你可以先看预览，也可以手动修正。

### 用同一句原声练跟读和听写

- **跟读** 在 macOS 和 Windows 上都可以录下自己的复述，把录音和原声对比播放，并查看准确度、流利度和完整度。
- **听写** 可以写整句、听音填空或从词库选词。检查答案时会标出漏写和多写的词，并识别 `we're` 和 `we are` 这类等价写法。

![整句听写示例，缩写 we're 与原句的 we are 匹配](docs/screenshots/dictation.png)

### 下次重点练上次漏掉的词

听写有差异的句子会自动进复习清单，也可以手动加入没听清的句子。「今日复习」先播原声，等你写完，再对照上次漏掉的词。练完整集时，也可以直接重听本集错句。

### 生词和语法都能回到原句

点字幕里的词，就能查离线释义并将单词连同原句一起保存。日后复习生词时，可以再听它当时在句子里是怎么读的。中文字幕可以用免费翻译生成，也可以选自己的模型。配置 AI 服务后，还能查看语境词义和长句分析。

| 生词本 | 语法分析 |
| --- | --- |
| [![生词本中的词义、双语原句和回听按钮](docs/screenshots/vocabulary.png)](docs/screenshots/vocabulary.png) | [![语法分析中的原句结构、词组解释和播放原句按钮](docs/screenshots/grammar.png)](docs/screenshots/grammar.png) |

## 安装与更新

| 平台 | 安装包 | 安装方式 |
| --- | --- | --- |
| macOS · Apple 芯片 | `-macos-arm64.dmg` | 打开磁盘映像，把 Earloop 拖进「应用程序」。 |
| macOS · Intel | `-macos-x86_64.dmg` | 打开磁盘映像，把 Earloop 拖进「应用程序」。 |
| Windows 10/11 · 64 位 | `-windows-x86_64-setup.exe` | 运行安装程序。 |

发布页提供 `SHA256SUMS` 校验文件。

升级时先退出 Earloop，再安装新版。学习记录保存在独立的数据目录里。可以在「设置 → 关于」检查版本。如果应用无法读取私有仓库的版本信息，点「打开下载页」，用有访问权限的 GitHub 账号登录后下载。

## 开发

项目使用 [MyGo](https://github.com/egoist/mygo)，需要 Go 1.27.3 或以上版本。

```sh
go tool mygo dev
go test ./... -count=1
```

推送 `main` 会运行 CI。发版前将 `mygo.json` 和 `internal/desktop/settings_view.go` 改为相同的版本号，再推送对应的 `v版本号` 标签，Release 工作流会校验版本并打包发布。打包细节见 [使用与开发说明](docs/details.md#开发与发布)。

## 参考项目与致谢

[Echo-Loop](https://github.com/echo-loop/Echo-Loop)、[SubCast](https://github.com/echo-loop/SubCast)、[Trancy](https://www.trancy.org/)、[VidBee](https://github.com/nexmoe/VidBee)、[magpie](https://github.com/yetone/magpie) 和 [Read Frog](https://github.com/mengxi-ream/read-frog) 提供了产品和交互参考。

离线词典、图标、媒体处理与转写使用 [ECDICT](https://github.com/skywind3000/ECDICT)、[Lobe Icons](https://github.com/lobehub/lobe-icons)、[yt-dlp](https://github.com/yt-dlp/yt-dlp)、[FFmpeg](https://github.com/FFmpeg/FFmpeg)、[CrispASR](https://github.com/CrispStrobe/CrispASR) 和 [whisper.cpp](https://github.com/ggml-org/whisper.cpp)。图标来源及许可见 [图标来源记录](docs/project-icons/SOURCES.md) 和 [使用与开发说明](docs/details.md#许可)。

## 许可

Earloop 采用 [MIT License](LICENSE)，第三方组件遵循各自的许可。

听写时的按键声录音取自 [Battuta](https://github.com/wormforce/battuta)（MIT License），其源头是 Thomas Lai 的 [kbsim](https://github.com/tplai/kbsim)（MIT License）。许可全文见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。
