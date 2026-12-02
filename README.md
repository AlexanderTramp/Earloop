# Earloop

用自己想看的视频、想听的播客练英语。听到没跟上的一句，点字幕就能回去听，不必在进度条上来回拖。

[下载 macOS / Windows 版](https://github.com/AlexanderTramp/Earloop/releases) · [使用与开发说明](docs/details.md)

## 看视频，按字幕回听

右侧字幕列表里，点哪一句就能从哪里开始听。比如想再听一遍 *canopy* 的发音，点「This is called a canopy.」，不用拖动进度条。

![播放页：右侧选中 This is called a canopy.，视频下方显示这句英文和译文](docs/screenshots/playback.png)

## 听写时，缩写也算对

在「专注练习」里切到「听写练习」，先听原声，再写下听到的句子。下图的原句是 *Now we are waiting in a queue.*，答案写成了 *Now we're waiting in a queue.*，两种写法都算对。点「通过了，听下一句」就能继续。

![听写练习：答案用了 we're，原句用了 we are，文本匹配率为 100%](docs/screenshots/dictation.png)

## 带自己的素材来

点侧栏的「＋」，粘贴视频或播客链接，或者直接拖入本地文件。支持 YouTube、BBC Learning English、小宇宙、Apple Podcasts、RSS 和音频直链；已有播客订阅也可以用 OPML 导入。

![添加素材：搜索节目、粘贴链接或选择本地文件](docs/screenshots/import.png)

有字幕时优先用原字幕。没有字幕时，可以让本机的 Whisper 转写：第一批字幕出来就能开始听，剩下的在后台继续处理。首次使用会下载工具和模型，没下完的项目可以在「设置 → 转写与工具」重试。

## 把值得回听的内容留下

- **记词，也记住原句。** 点字幕里的词查离线释义。把 _bittersweet_ 加入生词本，之后不只看得到词义，还能回听当初遇见它的那一句。
- **拆开长句。** 配置 AI 服务后，可以看逐句翻译、语境词义和语法分析。分析过的句子集中保存在「语法」里，点「播放原句」会跳到原素材的播放页，从这条字幕开始播放，到句末暂停。
- **下次接着听。** 收藏想再练的句子，或直接关掉应用。学习记录保存在本机，下次从首页点「继续上次练习」，不用再找集数和时间。

![生词本：词义、双语原句和回听按钮](docs/screenshots/vocabulary.png)

![语法分析：原句结构、词组解释和播放原句按钮](docs/screenshots/grammar.png)

## 平台

支持 macOS（Apple 芯片和 Intel）及 Windows 10/11（x64）。录音跟读目前仅限 macOS。听写和跟读默认无需积分解锁；翻译、语境查词和语法分析所用的服务商可在「设置 → AI 服务」中配置。

## 开发

项目使用 [MyGo](https://github.com/egoist/mygo)，需要 Go 1.27.3 或以上版本。

```sh
go tool mygo dev
go test ./... -count=1
```

打包与发布见 [使用与开发说明](docs/details.md)。

## 参考项目与致谢

[Echo-Loop](https://github.com/echo-loop/Echo-Loop)、[SubCast](https://github.com/echo-loop/SubCast)、[Trancy](https://www.trancy.org/)、[VidBee](https://github.com/nexmoe/VidBee)、[magpie](https://github.com/yetone/magpie) 和 [Read Frog](https://github.com/mengxi-ream/read-frog) 提供了产品和交互参考。

离线词典、图标、媒体处理与转写使用 [ECDICT](https://github.com/skywind3000/ECDICT)、[Lobe Icons](https://github.com/lobehub/lobe-icons)、[yt-dlp](https://github.com/yt-dlp/yt-dlp)、[FFmpeg](https://github.com/FFmpeg/FFmpeg)、[CrispASR](https://github.com/CrispStrobe/CrispASR) 和 [whisper.cpp](https://github.com/ggml-org/whisper.cpp)。图标来源及许可见 [图标来源记录](docs/project-icons/SOURCES.md) 和 [使用与开发说明](docs/details.md#许可)。

## 许可

Earloop 采用 [MIT License](LICENSE)，第三方组件遵循各自的许可。

听写时的按键声录音取自 [Battuta](https://github.com/wormforce/battuta)（MIT License），其源头是 Thomas Lai 的 [kbsim](https://github.com/tplai/kbsim)（MIT License）。许可全文见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。
