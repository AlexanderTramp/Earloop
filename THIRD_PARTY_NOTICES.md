# Third-party notices

## 新概念英语

侧栏的「新概念英语」使用 [iChochy/NCE](https://github.com/iChochy/NCE) 整理并托管的课文音频和
中英对照 LRC 字幕。Earloop 只内置课文目录（`internal/source/nce.json`），音频和字幕在用户点开
课文时从 `nce.mleo.site` 下载，不随安装包分发。

- iChochy/NCE — Copyright (c) 2025 iChochy, MIT License（许可文本与下文相同）
- 美音音频来自 [tangx/New-Concept-English](https://github.com/tangx/New-Concept-English)
- 中文字幕由原项目用 Gemini AI 生成，可能有少量错误

每课的封面和插图（吉卜力风格，AI 绘制）来自 [xiao2shiqi/visual-nce](https://github.com/xiao2shiqi/visual-nce)
（MIT License，许可文本与下文相同）。Earloop 只内置每课用到哪些图、从第几秒起切换的清单
（`internal/source/nce_scenes.json`），图片在打开课文时经 jsDelivr 下载，固定到提交
`d8b980b604a8ff453dda3f980c3ffd04e63ff218`，不随安装包分发。

按原项目的说明，这些内容来自互联网，仅供个人学习研究、非商业用途，Earloop 不拥有其版权。
请支持正版教材与音频；如有侵权，请联系原项目（qim.dev@icloud.com）处理。

## 字幕翻译规则

在线字幕翻译的上下文提示词参考 [JimLiu/baoyu-skills](https://github.com/JimLiu/baoyu-skills) 中的
baoyu-translate（固定到提交 `bf1ff076e25f8da4a339eb1c8cf03361fea5ea4c`），按其 MIT License 使用和改编。
Earloop 只在使用在线翻译模型并显式开启 `EARLOOP_TRANSLATE_CONTEXT=1` 时发送相邻字幕和本集术语；
不随应用分发该 Skill 的代码，也不要求用户安装 Node.js 或 Bun。

- JimLiu/baoyu-skills — Copyright (c) 2026 Jim Liu, MIT License

MIT License

Copyright (c) 2026 Jim Liu

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.

## 离线词典

点词查词用的词典数据（`internal/dict/en.json.gz`）由两个来源生成，见 `internal/dict/NOTICE.md`：

- [open-learner-dict](https://github.com/greypapl/open-learner-dict) v1.1.0（greypapl / open-learner-dict
  contributors，CC BY-SA 4.0）：释义（按常用度排序）、美音音标、CEFR 等级和中英例句。释义和例句由大语言模型
  写作并审校。Earloop 只保留需要的词条，并截短释义和例句，没有改写内容。
- [ECDICT](https://github.com/skywind3000/ECDICT)（Copyright (c) 2025 Linwei，MIT License）：词条选择、词形变化、
  考试词表、词频，以及 open-learner-dict 没有的词条的释义。

按 CC BY-SA 4.0 的相同方式共享条款，`en.json.gz` 作为改编后的数据仍以 CC BY-SA 4.0 发布，
许可说明见 `internal/dict/LICENSE.open-learner-dict`；Earloop 的源代码仍为 MIT License。

## 听写按键声

听写时的按键声（`internal/desktop/keysounds`）取自 [Battuta](https://github.com/wormforce/battuta)
内置的 13 套键盘录音，共 78 个 MP3（每套 5 个字母键按下声和 1 个空格键按下声，
`mxblue` 没有空格键录音）。这些录音原本来自 Thomas Lai 的
[kbsim](https://github.com/tplai/kbsim)，Battuta 依 MIT License 再分发，
Earloop 原样收录，没有改动。

- Battuta — Copyright (c) 2026 Battuta contributors, MIT License
- kbsim — Copyright (c) Thomas Lai, MIT License

## 离线朗读

朗读文档使用的语音合成由 [sherpa-onnx](https://github.com/k2-fsa/sherpa-onnx) 和
[ONNX Runtime](https://github.com/microsoft/onnxruntime) 提供。Earloop 随安装包分发
`sherpa-onnx` v1.13.8 的 C API 动态库（macOS 为 `libsherpa-onnx-c-api.dylib`、
`libonnxruntime.dylib`；Windows 为 `sherpa-onnx-c-api.dll`、`onnxruntime.dll`、
`onnxruntime_providers_shared.dll`），放在应用资源的 `offline-speech/` 目录中。

- sherpa-onnx — Copyright (c) k2-fsa contributors, Apache License 2.0
  （许可文本见 https://github.com/k2-fsa/sherpa-onnx/blob/master/LICENSE）
- ONNX Runtime — Copyright (c) Microsoft Corporation, MIT License（许可文本与下文相同）

朗读模型 `kokoro-multi-lang-v1_0` 不随安装包分发，由应用初始化时自动下载（约 334 MB，
349886476 字节，支持断点续传）到用户数据目录。模型包内包含：

- Kokoro-82M 权重与 voices：Copyright (c) hexgrad，Apache License 2.0
  （https://huggingface.co/hexgrad/Kokoro-82M，许可说明见模型包的 `LICENSE`）；该 ONNX
  模型导出自 [taylorchu/kokoro-onnx](https://github.com/taylorchu/kokoro-onnx) v0.2.0。
  Kokoro 训练数据包含 CC BY 3.0 的 Koniwa 数据与 CC BY 4.0 的 SIWIS 数据。
- `espeak-ng-data` 音素与词典数据来自 [eSpeak NG](https://github.com/espeak-ng/espeak-ng)，
  Copyright (c) eSpeak NG contributors，GNU General Public License version 3 or later
  （许可文本见 https://github.com/espeak-ng/espeak-ng/blob/master/COPYING；对应源码见
  https://github.com/espeak-ng/espeak-ng）。
- 随模型分发的中文分词词典来自 [jieba](https://github.com/fxsjy/jieba)，MIT License
  （许可文本与下文相同）。

MIT License

Permission is hereby granted, free of charge, to any person obtaining a copy of
this software and associated documentation files (the "Software"), to deal in
the Software without restriction, including without limitation the rights to
use, copy, modify, merge, publish, distribute, sublicense, and/or sell copies of
the Software, and to permit persons to whom the Software is furnished to do so,
subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.

## PDF 文本提取

[ledongthuc/pdf](https://github.com/ledongthuc/pdf) 用于提取文档的文字层。

Copyright (c) 2009 The Go Authors. All rights reserved.

Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions are
met:

   * Redistributions of source code must retain the above copyright
notice, this list of conditions and the following disclaimer.
   * Redistributions in binary form must reproduce the above
copyright notice, this list of conditions and the following disclaimer
in the documentation and/or other materials provided with the
distribution.
   * Neither the name of Google Inc. nor the names of its
contributors may be used to endorse or promote products derived from
this software without specific prior written permission.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS
"AS IS" AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT
LIMITED TO, THE IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR
A PARTICULAR PURPOSE ARE DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT
OWNER OR CONTRIBUTORS BE LIABLE FOR ANY DIRECT, INDIRECT, INCIDENTAL,
SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES (INCLUDING, BUT NOT
LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES; LOSS OF USE,
DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND ON ANY
THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT
(INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE
OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
