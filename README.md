<div align="center" style="text-align: center;">
  <p align="center" style="text-align: center;">
    <img src="assets/logo/earloop-icon-512.png" width="96" height="96" alt="Earloop 图标">
  </p>
  <h1 align="center" style="text-align: center;">Earloop</h1>
  <p align="center" style="text-align: center;"><strong>基于真实音视频的分级英语听说训练。</strong></p>
  <p align="center" style="text-align: center;">支持素材订阅、难度评估、逐句聆听、口语跟读、听写和定期复习。点击字幕即可跳转并播放对应句子。</p>
  <p align="center" style="text-align: center;">
    <strong><a href="https://github.com/AlexanderTramp/Earloop/releases">下载 macOS / Windows 版</a></strong>
    &nbsp;·&nbsp; <a href="#快速开始">快速开始</a>
    &nbsp;·&nbsp; <a href="#由简到难">由简到难</a>
    &nbsp;·&nbsp; <a href="#降低学习成本">降低学习成本</a>
    &nbsp;·&nbsp; <a href="docs/details.md">使用与开发说明</a>
  </p>
  <p align="center" style="text-align: center;">
    <a href="https://github.com/AlexanderTramp/Earloop/stargazers"><img src="https://img.shields.io/github/stars/AlexanderTramp/Earloop?style=flat&label=Stars" alt="GitHub Stars"></a>
    <a href="https://github.com/AlexanderTramp/Earloop/releases/latest"><img src="https://img.shields.io/github/v/release/AlexanderTramp/Earloop?style=flat&label=%E6%9C%80%E6%96%B0%E7%89%88%E6%9C%AC" alt="最新版本"></a>
  </p>
  <p align="center" style="text-align: center;">
    <img src="docs/screenshots/playback.png" width="900" alt="视频播放页，右侧为可定位的双语字幕">
  </p>
</div>

本文和官网的界面图均来自 Figma 设计稿，素材与学习进度为示例。

## 产品定位

Earloop 将素材准备、字幕处理和英语练习整合到一个桌面应用中，并通过素材难度评估与分级练习降低学习门槛。

- **降低学习成本。** 首次启动订阅推荐节目，单集由用户自行选择下载。聆听、跟读、听写和查词在同一应用内完成，素材与学习记录保存在本机。
- **分级练习。** 评估素材难度，提供不同难度的聆听和听写方式，并根据练习表现建议调整难度。所有调整均经用户确认后生效。

## 快速开始

1. **安装。** 从 [GitHub Releases](https://github.com/AlexanderTramp/Earloop/releases) 下载对应平台的安装包，参见[安装与更新](#安装与更新)。
2. **选择默认订阅。** 首次启动时，点击「选择国内」或「选择国外」。Earloop 会订阅所选地区的 10 个节目。单集由用户在节目页按需下载。
3. **开始练习。** 从首页选择难度标为「简单」或「合适」的素材。点击右侧任意一句字幕，音视频将跳转至该句的起始位置并播放。在右上角选择观看聆听、口语跟读或听写练习。听写和盲听按完整句练习，整集练完后可重听一遍或复习错句。

使用自定义素材时，点击侧栏「＋」添加链接或本地文件。

<p align="center">
  <img src="docs/screenshots/home.png" width="900" alt="工作台中的本轮进度、今日复习、最近学习和订阅更新">
</p>

首页采用融合工作台。素材库为空时，首页提供新概念英语第一课。

### 默认订阅

首次设置后，可在侧栏「推荐订阅」中切换「国内」和「国外」浏览节目。切换筛选条件不会更改已有订阅。点击节目卡片上的「订阅」即可添加该节目。

#### CEFR 听力分级与选材说明

欧洲委员会制定的《欧洲语言共同参考框架》（CEFR）用 A1 至 C2 六个等级描述语言能力。下表概括各级听力能力，并列出适合练习的素材。

| 等级 | 听力能力概述 | 选材示例 |
| --- | --- | --- |
| **A1** | 能从缓慢、清晰的讲话中辨认熟悉的词和短语。 | 自我介绍、家庭成员称谓 |
| **A2** | 能听懂日常高频表达和简短通知的要点。 | Real Easy English 的日常对话 |
| **B1** | 能听懂发音清晰、话题熟悉的谈话或广播的主旨。 | 6 Minute English 的双人讨论 |
| **B2** | 能听懂较长的讲话，跟上熟悉话题中的复杂论证。 | TED Talks Daily 的主题演讲 |
| **C1** | 即使结构不明显，也能听懂长篇讲话并推断隐含的联系。 | The Intelligence 的时政分析 |
| **C2** | 适应口音后，能轻松听懂几乎各类自然快速的口语。 | 多位嘉宾即兴交谈的圆桌讨论 |

Earloop 根据节目常见的语速、词汇难度、话题和信息密度，估算不看字幕听懂主旨所需的听力水平。默认订阅和推荐订阅目前覆盖 A2 至 C1。等级由 Earloop 评估，仅供选材参考，单集难度可能不同。

在「推荐订阅」、订阅总览或节目详情页查看等级和选材建议。可先关闭字幕试听一段，尝试复述要点。如果只能听出零散词语，可换用低一级的素材。

参考资料　© Council of Europe · [CEFR 官方分级图](https://www.coe.int/en/web/common-european-framework-reference-languages/level-descriptions) · [语言能力自评表（听力栏）](https://www.coe.int/en/web/common-european-framework-reference-languages/table-2-cefr-3.3-common-reference-levels-self-assessment-grid)

#### 国内与国外默认节目

侧栏和订阅总览按相同顺序展示各组节目。国内的实时播客和 BBC Learning English 节目通过小宇宙订阅，视频频道来自哔哩哔哩。国外的视频频道来自 YouTube。

<table>
  <thead>
    <tr><th align="left">分组</th><th align="left">国内</th><th align="left">国外</th></tr>
  </thead>
  <tbody>
    <tr>
      <td valign="top">实时新闻</td>
      <td valign="top">
        <p><a href="https://podcasts.apple.com/us/podcast/headline-news/id1483020181"><img src="docs/show-covers/cgtn-headline-news.jpg" width="36" height="36" align="bottom" alt="">&nbsp;&nbsp;CGTN Headline News</a> · B1</p>
        <p><a href="https://www.ximalaya.com/album/3987311"><img src="docs/show-covers/cd-voice.jpg" width="36" height="36" align="bottom" alt="">&nbsp;&nbsp;CD Voice</a> · B1</p>
      </td>
      <td valign="top">
        <p><a href="https://www.ft.com/ft-news-briefing"><img src="docs/show-covers/ft-news-briefing.jpg" width="36" height="36" align="bottom" alt="">&nbsp;&nbsp;FT News Briefing</a> · B2</p>
      </td>
    </tr>
    <tr>
      <td valign="top">实时播客</td>
      <td valign="top">
        <p><a href="https://www.xiaoyuzhoufm.com/podcast/5e2946c5418a84a0463972a4"><img src="docs/show-covers/all-ears-english-podcast.jpg" width="36" height="36" align="bottom" alt="">&nbsp;&nbsp;All Ears English</a> · B2</p>
        <p><a href="https://www.xiaoyuzhoufm.com/podcast/5e32801c418a84a046120206"><img src="docs/show-covers/luke-english-podcast.jpg" width="36" height="36" align="bottom" alt="">&nbsp;&nbsp;Luke's English Podcast</a> · B2</p>
        <p><a href="https://www.xiaoyuzhoufm.com/podcast/5e4b9067418a84a046e35aef"><img src="docs/show-covers/ted-talks-daily.jpg" width="36" height="36" align="bottom" alt="">&nbsp;&nbsp;TED Talks Daily</a> · B2</p>
      </td>
      <td valign="top">
        <p><a href="https://shows.acast.com/theintelligencepodcast"><img src="docs/show-covers/the-intelligence.jpg" width="36" height="36" align="bottom" alt="">&nbsp;&nbsp;The Intelligence</a> · C1</p>
      </td>
    </tr>
    <tr>
      <td valign="top">BBC Learning English</td>
      <td valign="top">
        <p><a href="https://www.xiaoyuzhoufm.com/podcast/5e4b906a418a84a046e36af6"><img src="docs/show-covers/6-minute-english.jpg" width="36" height="36" align="bottom" alt="">&nbsp;&nbsp;6 Minute English</a> · B1</p>
        <p><a href="https://www.xiaoyuzhoufm.com/podcast/5e650e6d418a84a0461c403b"><img src="docs/show-covers/learning-english-conversations.jpg" width="36" height="36" align="bottom" alt="">&nbsp;&nbsp;Learning English Conversations</a> · B1</p>
      </td>
      <td valign="top">
        <p><a href="https://www.bbc.co.uk/learningenglish/english/features/6-minute-english"><img src="docs/show-covers/6-minute-english.jpg" width="36" height="36" align="bottom" alt="">&nbsp;&nbsp;6 Minute English</a> · B1</p>
        <p><a href="https://www.bbc.co.uk/learningenglish/english/features/real-easy-english"><img src="docs/show-covers/real-easy-english.jpg" width="36" height="36" align="bottom" alt="">&nbsp;&nbsp;Real Easy English</a> · A2</p>
        <p><a href="https://www.bbc.co.uk/learningenglish/english/features/the-english-we-speak"><img src="docs/show-covers/the-english-we-speak.jpg" width="36" height="36" align="bottom" alt="">&nbsp;&nbsp;The English We Speak</a> · B1</p>
        <p><a href="https://www.bbc.co.uk/learningenglish/english/features/learning-english-from-the-news_2026"><img src="docs/show-covers/learning-english-from-the-news.jpg" width="36" height="36" align="bottom" alt="">&nbsp;&nbsp;Learning English from the News</a> · B1</p>
      </td>
    </tr>
    <tr>
      <td valign="top">视频频道</td>
      <td valign="top">
        <p><strong>哔哩哔哩</strong></p>
        <p><a href="https://space.bilibili.com/3747575628827676/video"><img src="docs/show-covers/bilibili-evie.png" width="36" height="36" align="bottom" alt="">&nbsp;&nbsp;EnglishWithEvie</a> · B1</p>
        <p><a href="https://space.bilibili.com/3546896268266167/video"><img src="docs/show-covers/bilibili-volka.jpg" width="36" height="36" align="bottom" alt="">&nbsp;&nbsp;VolkaEnglish</a> · B1</p>
        <p><a href="https://space.bilibili.com/385979916/video"><img src="docs/show-covers/bilibili-lucy.jpg" width="36" height="36" align="bottom" alt="">&nbsp;&nbsp;跟着Lucy学英语</a> · B1</p>
      </td>
      <td valign="top">
        <p><strong>YouTube</strong></p>
        <p><a href="https://www.youtube.com/channel/UCajKaiBJSwYcDFbfMICpSpA"><img src="docs/show-covers/all-ears-english.jpg" width="36" height="36" align="bottom" alt="">&nbsp;&nbsp;All Ears English</a> · B2</p>
        <p><a href="https://www.youtube.com/channel/UC0y5KsJPqgkH-yeuJBJQOKg"><img src="docs/show-covers/english-with-evie.jpg" width="36" height="36" align="bottom" alt="">&nbsp;&nbsp;English with Evie</a> · B1</p>
        <p><a href="https://www.youtube.com/channel/UCXtj403nEjWU073xESSMi9w"><img src="docs/show-covers/english-by-jay.jpg" width="36" height="36" align="bottom" alt="">&nbsp;&nbsp;English by Jay</a> · B1</p>
        <p><a href="https://www.youtube.com/channel/UCcvjK35lDPZTlkIrrwxpepg"><img src="docs/show-covers/volka-english.jpg" width="36" height="36" align="bottom" alt="">&nbsp;&nbsp;Volka English</a> · B1</p>
      </td>
    </tr>
  </tbody>
</table>

国内的三个视频频道各有侧重。EnglishWithEvie 以生活场景展示英式英语，VolkaEnglish 介绍日常口语表达，跟着Lucy学英语提供英式发音和跟读练习。

#### 教材

教材入口内置于应用，国内与国外地区均可访问，不属于可取消的节目订阅。

| 教材 | 内容 |
| --- | --- |
| **新概念英语** | 路易·亚历山大《新概念英语》全四册，共 276 篇课文。美音朗读，逐句中英对照字幕，每课配有封面和随句子切换的插图。 |

## 由简到难

### 默认节目与教材

首次启动时，应用根据所选地区订阅推荐节目，不自动下载单集。侧栏的「新概念英语」提供四册共 276 篇课文，可按册筛选。打开课文后下载美音朗读和中英对照字幕，无需转写。每课提供封面，学习页的插图随当前句子切换。

<p align="center">
  <img src="docs/screenshots/nce-list.png" width="900" alt="新概念英语的分册与课文列表">
</p>

<p align="center">
  <img src="docs/screenshots/nce-study.png" width="900" alt="新概念英语第一课的插图与双语字幕">
</p>

### 素材难度评估与手动标记

英语素材根据语速、平均句长、生僻词占比和是否包含视频画面，评估为「简单 / 合适 / 难」。难度显示在「已下载」的素材卡片和整集页，悬停可查看评估依据。评估未考虑话题熟悉度等因素，仅供参考；可通过整集页的「难度」菜单手动设置，手动设置优先于自动评估。

同一节目有多集被手动标记为同一难度时，应用会建议为整个节目设置该难度。连续多集的手动标记高于或低于自动评估时，应用会建议相应调整词汇水平设置。

### 分级聆听与听写

同一素材支持以下练习方式，按难度由低到高排列：

| 练习 | 由易到难 |
| --- | --- |
| 聆听 | 带字幕听 → 关键词盲听 → 完全盲听 |
| 听写 | 听音选词 → 听音填空 → 整句听写 |

通过控制栏中的菜单切换练习方式。完全盲听隐藏字幕，但保留视频画面；点击「查看原句」可显示字幕。

<p align="center">
  <img src="docs/screenshots/practice-methods.png" width="900" alt="聆听方式菜单中的带字幕听、关键词盲听和完全盲听">
</p>

### 根据练习表现提供调整建议

Earloop 根据练习表现，在页面右下角提供难度调整建议。建议经确认后生效，不会自动切换练习方式：

- 连续 5 句听写达到通过标准时，建议提高练习难度。
- 连续 3 句听写未达到通过标准时，建议降低练习难度；当前已使用最低难度时，建议将该集标记为「难」。
- 不带字幕聆听时，若连续 3 句均使用「查看原句」，建议降低聆听难度。

可通过建议卡片中的「不再提示」或「设置 → 学习与生词 → 练习建议」关闭提示。

<p align="center">
  <img src="docs/screenshots/difficulty.png" width="900" alt="播放页右下角的练习难度调整建议">
</p>

## 降低学习成本

### 节目订阅与自定义素材导入

在「添加素材」中粘贴哔哩哔哩 UP 主空间、合集或系列链接即可订阅，也可以粘贴单个视频链接。订阅时仅读取公开列表。下载视频前需登录哔哩哔哩，可在下载时按提示登录，或提前前往「设置 → 转写与工具 → 哔哩哔哩登录状态」登录。

还可以订阅 YouTube 频道和播客，也可以直接添加一集节目或导入本地音视频。支持 BBC Learning English、小宇宙、Apple Podcasts、RSS 和音频直链。已经在别处订阅的节目，可以通过 OPML 一次导入。

本地音视频会自动匹配同名的 SRT 或 VTT 字幕文件。没有可用字幕时，Earloop 使用本机 Whisper 转写；首批字幕生成后即可开始练习。

<p align="center">
  <img src="docs/screenshots/import.png" width="900" alt="添加素材页的在线链接、本地文件和文档导入入口">
</p>

还可以导入 TXT、DOCX 和文字型 PDF 文档。正文相同的多份文件会列出对比，可选定主文本或分别保留；导入前可修改标题、课程序号、PDF 页码范围、分组和封面图片，确认后才创建素材。素材库支持按来源或自定义分组查看，可新建、重命名、排序和删除分组，搜索、筛选并批量移动、删除素材；侧边栏「资料」下显示各分组和数量，点击分组直接筛选素材库。本地音视频和文档可在导入时或素材库卡片上设置、更换封面图片。

![导入文档时核对文件、标题、分组和封面](docs/screenshots/import_txt_pdf_docx.png)

<p align="center">
  <img src="docs/screenshots/group_all.png" width="900" alt="素材库的封面、来源和学习进度">
</p>

<p align="center">
  <img src="docs/screenshots/sort_by_group.png" width="900" alt="素材库的分组管理与素材列表">
</p>

### 文档阅读与离线朗读

TXT、DOCX 和文字型 PDF 导入后可在阅读页逐句阅读，阅读位置保存在本机。文档可生成合成朗读，按句生成并在播放页进行观看聆听、跟读和听写练习；取消后再次生成会复用已完成的句子。

<p align="center">
  <img src="docs/screenshots/reader.png" width="900" alt="文档阅读页中高亮的当前句和生成朗读入口">
</p>

应用初始化时自动下载约 334 MB 的离线朗读模型，支持断点续传。默认使用美式女声 Heart，可在「设置 → 转写与工具」更换为美式或英式男女声。合成朗读默认以 0.75 倍速播放，可在播放页调整。单词、短语、例句和文档共用 Kokoro 离线朗读音色。单词发音按音色缓存在本机，生词复习会提前准备当前单词的发音。

<p align="center">
  <img src="docs/screenshots/generate_audio.png" width="900" alt="为文档生成朗读时确认音色">
</p>

### BBC 官方练习，在应用里直接做

BBC Learning English 每期都附有一份练习 PDF。Earloop 打开 6 Minute English、Learning English from the News 或 Real Easy English 的一集时，会自动读取这份练习，放进字幕面板的「练习」页签，不用另外打开 PDF、对答案。

- **6 Minute English** 先看本期要回答的问题，点「从头听」听开头；再逐个学词汇（先想一想，点开才显示释义，可以朗读、加入生词本），最后做小测。
- **Learning English from the News** 同样是词汇加小测，选项和答案都来自官方 PDF。
- **Real Easy English** 把问题和回答配对，再看图补全单词，最后是「口头回答」：对着问题打字或录音作答，配置了 AI 服务时还能请它打分、指出哪里该改。常用词一键加入生词本。录音在本机用 Whisper 转成文字，不会上传。
- 小测答对后，如果答案正好是本期词汇，点「听原句」就能回到节目里那句话。
- 页签上显示完成进度，答案和进度保存在本机，关掉再打开还在；点「重做」可以从头来。随时可以「下载原 PDF」，PDF 读不出来时也会保留这个入口。
- 完全盲听、听音填空这类需要藏答案的练习进行时，「练习」页签会先收起来，免得提前看到词汇。

![字幕面板中的练习题与词汇](docs/screenshots/worksheet.png)

### 点击字幕，播放对应句子

在右侧字幕列表中点击任意一句，音视频将跳转至该句的起始位置并播放，无需手动拖动进度条。可配合单句循环和倍速播放重复练习，也可选择关键词盲听或完全盲听，并按需显示原文。

字幕存在不合理断句时，可使用「纠正断句」。Whisper 在本机识别实际停顿，并结合句末标点生成合并或拆分建议。处理结果支持预览，也可使用手动修正功能。

### 内容总结与收藏

在字幕面板的视图菜单中选择「内容总结」，点击「生成」，即可使用已配置的 AI 模型分析整集字幕。结果按单词、表达、语法、难点、重点和概要分类。点击时间或带有时间的卡片可定位到对应字幕。

单词、表达、语法和难点可保存到左侧「收藏」页面。该页面也汇总生词本和已分析的句子。拖动播放区与字幕面板之间的分隔线可调整面板宽度，双击分隔线可恢复默认宽度。

### 逐句聆听、口语跟读与听写

收起音频页的字幕列表后，播放控制和波形位于封面右侧。下方整栏显示双语字幕、跟读内容或听写输入区。点击英文单词可查词。

- **口语跟读** 在 macOS 和 Windows 上，选择「连续跟读」可边听原声边录音，选择「逐句跟读」可先听后读。练习结束后可对比播放录音与原声，并查看准确度、流利度和完整度反馈。
- **听写** 检查答案时会标出漏写和多写的词，并识别 `we're` 和 `we are` 这类等价写法。

<p align="center">
  <img src="docs/screenshots/play_local_file.png" width="900" alt="音频聆听页上方展示封面、波形和播放控制，下方通栏显示英文原句与译文">
</p>

| 口语跟读 | 整句听写 |
| --- | --- |
| ![音频跟读的原句和录音波形](docs/screenshots/audio-shadow.png) | ![音频听写的逐词下划线和检查答案按钮](docs/screenshots/audio-dictation.png) |

视频素材在[口语跟读](docs/screenshots/shadow.png)和[听写练习](docs/screenshots/dictation.png)时保留画面。

### 错句与生词复习

侧边栏的「复习清单」汇总听写错句、生词和从语法分析加入的句子。清单显示当前到期任务、下一次复习时间，以及今日到期、等待复测、难句和已掌握的数量，并支持按状态筛选。

<p align="center">
  <img src="docs/screenshots/review.png" width="900" alt="今日复习的原声、逐词听写与检查答案操作">
</p>

**句子复习规则**

- **收录方式：** 自动收录听写结果存在差异的句子；也可在练习或语法分析页面点击「加入复习」手动收录。
- **每轮 5 句：** 句子收录后于次日到期，每轮最多 5 句。仍有到期内容时可继续下一轮。播放原声后逐词输入听写答案，提交后显示与原句及上次错误的对照结果。
- **独立作答要求：** 当天首次未查看原句的提交计入复习进度。正确作答后标记为已掌握；作答错误或提前查看原句时，安排次日复测。查看原句后的重复练习、「提前听」和「重听原句」不计入进度。
- **难句：** 同一句在 3 个不同复习日未能独立正确作答时，转入「难句」。可通过字幕、上下文和低速播放辅助练习，再隐藏字幕完成听写，也可手动安排次日复测。复测未通过时继续保留在难句列表中。
- **以前的错句：** 自动收录的句子超过 14 天未复习时，移入「以前的错句」，不再计入每日复习任务。点击「重新加入」可恢复复习。手动加入的句子不会自动归档。
- **复习结果：** 每轮结束后显示已掌握、次日复测和转入难句的数量。

**生词复习规则**

生词保存后于次日开始复习：根据释义和隐藏目标词的原句，输入对应单词。正确作答后，后续复习间隔依次为 3、7、14、30 天；连续 5 次正确作答后标记为已掌握。作答错误或点击「不记得」时，重置进度并安排次日复习。每轮最多 10 个词；点击「跳过」不记录结果，该词当天仍处于到期状态。

**复习规则依据**

- **主动回忆：** 复习通过听写或填词检验记忆，而非重复阅读答案。Roediger 和 Karpicke 在 2006 年对重读与自测的比较实验中发现，一周后的自测组保留了更多内容。Earloop 因此沿用听写作为句子复习方式。
- **间隔练习：** 遗忘曲线描述记忆保持程度随时间下降的趋势。Cepeda 等人 2006 年的综述发现间隔练习优于集中练习；其 2008 年的实验进一步表明，目标保持时间与适宜的复习间隔有关。Earloop 在正确作答后延长间隔，错误作答后安排次日复习。
- **经验间隔：** 1、3、7、14、30 天是逐步延长的固定复习间隔，类似 Leitner 卡片盒的安排。该间隔未通过 Earloop 用户数据拟合，也不根据个人表现动态计算。
- **单轮数量限制：** 每轮最多复习 5 个句子或 10 个生词，以控制单次任务量。「难句」和「以前的错句」独立管理，避免反复错误或长期未复习的内容持续占用每日任务。
- **独立作答判定：** 查看答案后的作答不能反映独立回忆能力，因此不计入掌握进度。

上述规则仅控制复习任务的时间安排，不修改字幕、草稿或既有学习记录。

### 单词查询、原句播放与语法分析

点击字幕中的单词可查看离线释义，并保存单词及其所在句子。复习生词时可播放对应原句，查看该词的实际用法。中文字幕可由「设置 → AI 服务」中选择的翻译模型生成。没有配置翻译模型服务时，使用离线模型：应用启动后在后台下载一次（约 1.1 GB），本机已有就不再下载，安装包本身只有几十 MB。配置 AI 服务后可使用语境词义与长句分析。

#### 离线翻译的打包方式

`scripts/package-windows.sh`、`scripts/package-macos.sh` 和 CI 会下载并校验对应平台的 llama.cpp 运行时和腾讯 Hy-MT2 的许可文件，装进安装包；约 1.1 GB 的模型 Hy-MT2-1.8B Q4_K_M 不打包，由应用首次启动后下载到数据目录，多个下载源按速度择优，支持断点续传并校验 SHA-256。本地重复构建会复用 `build/translation-assets`，GitHub Actions 也会在后续运行中恢复这些下载。

| 变量 | 值 |
| --- | --- |
| `EARLOOP_TRANSLATION_LICENSE` | 可选，自备的模型许可文件 |
| `EARLOOP_TRANSLATION_RUNTIME` | 可选，自备对应目标架构的 llama.cpp 运行时目录，包含 `llama-server`（Windows 为 `llama-server.exe`）、所需动态库和许可声明 |

<table>
  <tr>
    <th width="50%">生词本</th>
    <th width="50%">语法分析</th>
  </tr>
  <tr>
    <td><a href="docs/screenshots/vocabulary.png"><img src="docs/screenshots/vocabulary.png" width="100%" alt="收藏中的生词、释义与例句"></a></td>
    <td><a href="docs/screenshots/grammar.png"><img src="docs/screenshots/grammar.png" width="100%" alt="收藏语法分析中的原声、主谓宾标注与习惯用法"></a></td>
  </tr>
</table>

## 安装与更新

| 平台 | 安装包 | 安装方式 |
| --- | --- | --- |
| macOS · Apple 芯片 | `-macos-arm64.dmg` | 打开磁盘映像，把 Earloop 拖进「应用程序」。 |
| macOS · Intel | `-macos-x86_64.dmg` | 打开磁盘映像，把 Earloop 拖进「应用程序」。 |
| Windows 10/11 · 64 位 | `-windows-x86_64-setup.exe` | 运行安装程序。 |

发布页提供 `SHA256SUMS` 校验文件。

未签名的 macOS 安装包首次打开时会被系统拦截。进入「系统设置 → 隐私与安全性」，在页面下方点击「仍要打开」，输入本机密码后即可使用。项目暂未购买 Apple Developer 账号进行签名和公证，应用是开源的。

在「设置 → 关于」点「检查更新」，发现新版本后点「立即更新」，应用下载已签名的更新并替换自身，再点「重启并更新」即可，学习记录保存在独立的数据目录中，更新后保留。0.8.0 及更早的版本没有这个功能，需要手动安装一次，之后就能在应用里更新。无法原地更新时（例如装在没有写权限的位置），点「打开下载页」手动安装新版。

未配置 Developer ID 的 macOS 安装包为 ad hoc 签名，且未公证。ad hoc 的指定要求绑定当次构建的 cdhash，覆盖安装或应用内更新后，系统将其视为另一个程序。「文件与文件夹」中读取其他应用数据的授权需要重新授予。该授权不是自动化控制 Chrome。用同一 Developer ID Application 签名正式包和更新包后，签名身份保持稳定，但不能保证更新后仍保留该授权。配置见[使用与开发说明](docs/details.md#开发与发布)。

## 开发

项目使用 [MyGo](https://github.com/egoist/mygo)，需要 Go 1.27.3 或以上版本。

```sh
go tool mygo dev
go test ./... -count=1
```

开发模式默认不含离线翻译引擎，设置页不显示「离线翻译模型」。运行 `scripts/dev-translation.sh` 可把当前平台的 llama.cpp 运行时放入 `resources/<平台>/offline-translation`（已被 `.gitignore` 忽略），重启 `go tool mygo dev` 后生效。打包脚本会暂存并恢复该目录。

开发版可在不使用系统钥匙串的情况下保存 AI 服务密钥。运行 `scripts/dev-local-keys.sh` 会设置 `EARLOOP_DEV_FILE_KEYS=1` 并启动 `go tool mygo dev`，其余参数原样转发。仅当 `mygo.IsDev()` 为真且该环境变量为 `1` 时启用，密钥以明文保存在 `os.UserConfigDir()` 下的 `Earloop Dev/secrets.json`（macOS 为 `~/Library/Application Support/Earloop Dev/secrets.json`），目录权限 0700，文件权限 0600，仅支持 macOS 及可强制执行 POSIX 权限的平台。该文件独立于学习数据，不会从系统钥匙串读取或迁移密钥，首次启用后需要在「设置 → AI 服务」中重新填写；存放明文密钥，请仅用于本地开发。不设置该环境变量或使用 `go tool mygo build` 的正式版始终使用系统钥匙串。

推送 `main` 会运行 CI。发版前将 `mygo.json` 和 `internal/desktop/version.go` 改为相同的版本号，在 [CHANGELOG.md](CHANGELOG.md) 的 `## v版本号` 标题下填写本版中文更新说明，再推送对应的标签。Release 校验版本后，在打包的同时等待同一提交的 CI 结果。检查和打包均通过后才会发布。详见[使用与开发说明](docs/details.md#开发与发布)。

## Star 增长

<a href="https://star-history.com/#AlexanderTramp/Earloop&Date">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=AlexanderTramp/Earloop&type=Date&theme=dark">
    <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/svg?repos=AlexanderTramp/Earloop&type=Date">
    <img alt="Earloop 的 GitHub Star 增长曲线" src="https://api.star-history.com/svg?repos=AlexanderTramp/Earloop&type=Date" width="720">
  </picture>
</a>

如果 Earloop 对你有帮助，欢迎点一个 [Star](https://github.com/AlexanderTramp/Earloop/stargazers)。曲线由 [Star History](https://star-history.com) 实时生成。

## 参考项目与致谢

[Echo-Loop](https://github.com/echo-loop/Echo-Loop)、[SubCast](https://github.com/echo-loop/SubCast)、[Trancy](https://www.trancy.org/)、[VidBee](https://github.com/nexmoe/VidBee)、[magpie](https://github.com/yetone/magpie) 和 [Read Frog](https://github.com/mengxi-ream/read-frog) 提供了产品和交互参考。

离线词典、图标、媒体处理与转写使用 [open-learner-dict](https://github.com/greypapl/open-learner-dict)（CC BY-SA 4.0）、[ECDICT](https://github.com/skywind3000/ECDICT)、[Lobe Icons](https://github.com/lobehub/lobe-icons)、[yt-dlp](https://github.com/yt-dlp/yt-dlp)、[FFmpeg](https://github.com/FFmpeg/FFmpeg)、[CrispASR](https://github.com/CrispStrobe/CrispASR) 和 [whisper.cpp](https://github.com/ggml-org/whisper.cpp)。图标来源及许可见 [图标来源记录](docs/project-icons/SOURCES.md) 和 [使用与开发说明](docs/details.md#许可)。

「新概念英语」的课文音频和中英对照 LRC 字幕使用 [iChochy/NCE](https://github.com/iChochy/NCE)（MIT License）整理并托管的资源，Earloop 只内置课文目录，音频和字幕在打开课文时从其站点下载，不随安装包分发。该项目说明内容来自互联网、仅供个人学习研究，中文字幕由 Gemini AI 生成，可能有少量错误，美音音频来自 [tangx/New-Concept-English](https://github.com/tangx/New-Concept-English)。请支持正版教材与音频，如有侵权请联系原项目处理。

每课的封面和课文插图（吉卜力风格，AI 绘制）来自 [xiao2shiqi/visual-nce](https://github.com/xiao2shiqi/visual-nce)（MIT License）。插图同样不随安装包分发，打开课文时才从 jsDelivr 上固定到某个提交的副本下载，并按当前句子的时间切换。

## 许可

Earloop 采用 [MIT License](LICENSE)，第三方组件遵循各自的许可。

听写时的按键声录音取自 [Battuta](https://github.com/wormforce/battuta)（MIT License），其源头是 Thomas Lai 的 [kbsim](https://github.com/tplai/kbsim)（MIT License）。许可全文见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。
