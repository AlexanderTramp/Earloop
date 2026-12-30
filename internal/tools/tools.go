// Package tools finds and installs the helper programs and models the app
// relies on: yt-dlp for YouTube, ffmpeg for audio and subtitle extraction,
// and CrispASR with Whisper models for transcription. Nothing has to be
// installed by hand: a missing tool is downloaded into the data directory on
// first use, verified against a pinned or published SHA-256 checksum.
package tools

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"time"

	"github.com/bodgit/sevenzip"
	"golang.org/x/sys/cpu"

	"earloop/internal/netx"
	"earloop/internal/subprocess"
)

// Archive is how a downloaded asset is packed.
type Archive int

const (
	Plain Archive = iota
	Zip
	TarGz
	TarBz2
	SevenZip
)

// Asset describes one downloadable tool or model.
type Asset struct {
	// URLs are fallback sources; model downloads rank them by a short probe.
	URLs []string
	// SHA256 pins the download. When empty, ChecksumURL (or ChecksumURLs) names
	// a file of "<sha256>  <file>" lines and ChecksumFile is the line to use.
	SHA256       string
	ChecksumURL  string
	ChecksumURLs []string
	ChecksumFile string
	Archive      Archive
	// Dir is the install directory under the manager's directory.
	Dir string
	// Entry is the file to run (or the model file) inside Dir.
	Entry string
	// Check is the argument list that proves an executable starts.
	Check []string
	// Size is a rough download size in bytes, for progress text only.
	Size int64
	// Whole unpacks every file of a zip, for a program that needs the libraries
	// beside it; otherwise only Entry is taken out.
	Whole bool
	// Required lists files or directories that must exist beside Entry for an
	// installed archive to be complete.
	Required []string
	// Executable marks programs; models are plain data files.
	Executable bool
	// System lists program names to look for on the machine first.
	System []string
}

// Progress reports a download. A negative done reports a stage in label.
type Progress func(label string, done, total int64)

// Manager locates and installs assets under Dir.
type Manager struct {
	Dir    string
	HTTP   *http.Client
	Assets map[string]Asset
	// SearchDirs are checked after PATH, because a macOS app starts with a
	// minimal PATH that lacks Homebrew.
	SearchDirs []string
	// legacyCrispASR remembers that the standard Windows CrispASR failed on
	// this CPU, so later lookups use the compatible build without changing
	// Assets while other jobs may read it.
	legacyCrispASR atomic.Bool
}

// NewManager returns a manager with the built-in assets for this machine.
func NewManager(dir string) *Manager {
	return &Manager{Dir: dir, HTTP: netx.NewClient(), Assets: DefaultAssets(runtime.GOOS, runtime.GOARCH), SearchDirs: []string{"/opt/homebrew/bin", "/usr/local/bin", "/opt/local/bin"}}
}

// Names of the built-in assets.
const (
	YtDlp    = "yt-dlp"
	FFmpeg   = "ffmpeg"
	CrispASR = "crispasr"
	// Bun runs the JavaScript that YouTube asks yt-dlp to solve before it lists
	// the formats of a video. The app has to bring its own: one launched from
	// the Finder has no shell PATH, so a bun the learner installed is not found.
	Bun = "bun"
	// TranslationModel is Qwen3.5-2B for offline subtitle translation, word
	// context notes, and sentence analysis. It is too large to ship in the
	// installer, so it is downloaded the first time it is wanted.
	TranslationModel = "model:qwen3.5-2b"
	// KokoroModel is the local INT8 quantized Kokoro multi-language voice model
	// for reading documents aloud. Its archive holds model.int8.onnx with its
	// voices, tokens, espeak data and lexicons beside it.
	KokoroModel = "model:kokoro"
	// PronunciationModel is the INT8-quantized Charsiu Wav2Vec2 10 ms English
	// phoneme frame-classification ONNX model (MIT) for offline forced alignment
	// and Goodness-of-Pronunciation (GOP) scoring.
	PronunciationModel = "model:en-w2v2-fc-10ms"
	// ExtDict is the optional extended ECDICT dictionary pack, downloaded from
	// the settings when the core dictionary does not have a word.
	ExtDict = "dict:ecdict-ext"
	// SherpaRuntime is the sherpa-onnx runtime used as a development fallback.
	// Its release parameters are filled in separately.
	SherpaRuntime = "runtime:sherpa-onnx"
	// RapidOCR is the cross-platform ONNX OCR binary and PP-OCRv4 models for
	// extracting burned-in subtitles from short videos (e.g. Douyin).
	RapidOCR     = "rapidocr"
	RapidOCRDet  = "ocr:det"
	RapidOCRRec  = "ocr:rec"
	RapidOCRCls  = "ocr:cls"
	RapidOCRKeys = "ocr:keys"
)

// githubMirrorURLs returns direct followed by GitHub download mirrors when
// direct points at github.com.
func githubMirrorURLs(direct string) []string {
	if !strings.HasPrefix(direct, "https://github.com/") {
		return []string{direct}
	}
	return []string{direct, "https://gh-proxy.com/" + direct, "https://ghproxy.net/" + direct}
}

// githubReleaseURLs returns a GitHub release asset followed by mirrors that
// serve the same file. GitHub release downloads often fail on mainland China
// networks, and the pinned SHA-256 verifies whichever source responds.
func githubReleaseURLs(owner, repo, tag, file string) []string {
	return githubMirrorURLs("https://github.com/" + owner + "/" + repo + "/releases/download/" + tag + "/" + file)
}

func modelAsset(file, sha string, size int64) Asset {
	return Asset{
		URLs: r2MirrorURLs(
			"models/whisper/"+file,
			"https://huggingface.co/ggerganov/whisper.cpp/resolve/main/"+file,
			"https://hf-mirror.com/ggerganov/whisper.cpp/resolve/main/"+file,
		),
		SHA256: sha, Dir: "models", Entry: file, Size: size,
	}
}

// bunVersion is the pinned Bun release; the checksums below belong to it.
const bunVersion = "1.4.5"

// crispASRVersion is the pinned CrispASR release; the checksums below belong to it.
const crispASRVersion = "v0.8.54"

// bunAsset is the Bun release for one platform: a zip holding a folder named
// after the platform, with the program inside.
func bunAsset(platform, sha, program string, size int64) Asset {
	file := "bun-" + platform + ".zip"
	return Asset{
		URLs:    r2MirrorURLs("tools/bun/v"+bunVersion+"/"+file, githubReleaseURLs("oven-sh", "bun", "bun-v"+bunVersion, file)...),
		SHA256:  sha,
		Archive: Zip, Dir: "bun-" + bunVersion, Entry: "bun-" + platform + "/" + program, Check: []string{"--version"}, Executable: true, Size: size,
	}
}

func usesLegacyCrispASR(goos, goarch string, avx2, fma bool) bool {
	return goos == "windows" && goarch == "amd64" && (!avx2 || !fma)
}

// DefaultAssets lists what can be installed on the given platform. The
// checksums pin the exact files that were tested.
func DefaultAssets(goos, goarch string) map[string]Asset {
	return defaultAssetsFor(goos, goarch, cpu.X86.HasAVX2, cpu.X86.HasFMA)
}

func defaultAssetsFor(goos, goarch string, avx2, fma bool) map[string]Asset {
	assets := map[string]Asset{
		"model:small":          modelAsset("ggml-small-q5_1.bin", "ae85e4a935d7a567bd102fe55afc16bb595bdb618e11b2fc7591bc08120411bb", 190085487),
		"model:large-v3-turbo": modelAsset("ggml-large-v3-turbo-q5_0.bin", "394221709cd5ad1f40c46e6031ca61bce88931e6e088c188294c6d5a55ffa7e2", 574041195),
		TranslationModel: {
			URLs: r2MirrorURLs(
				"models/translation/Qwen3.5-2B-Q4_K_M.gguf",
				"https://modelscope.cn/models/unsloth/Qwen3.5-2B-GGUF/resolve/master/Qwen3.5-2B-Q4_K_M.gguf",
				"https://hf-mirror.com/unsloth/Qwen3.5-2B-GGUF/resolve/main/Qwen3.5-2B-Q4_K_M.gguf",
				"https://huggingface.co/unsloth/Qwen3.5-2B-GGUF/resolve/main/Qwen3.5-2B-Q4_K_M.gguf",
			),
			SHA256: "aaf42c8b7c3cab2bf3d69c355048d4a0ee9973d48f16c731c0520ee914699223",
			Dir:    "translation", Entry: "Qwen3.5-2B-Q4_K_M.gguf", Size: 1280835840,
		},
		ExtDict: {
			URLs: []string{
				"https://assets.alexgilfoyle.uk/dict/ecdict-ext-v1.json.gz",
				"https://earloop.alexgilfoyle.uk/dict/ecdict-ext-v1.json.gz",
				"https://raw.githubusercontent.com/AlexanderTramp/Earloop/main/site/dict/ecdict-ext-v1.json.gz",
				"https://gh-proxy.com/https://raw.githubusercontent.com/AlexanderTramp/Earloop/main/site/dict/ecdict-ext-v1.json.gz",
				"https://ghproxy.net/https://raw.githubusercontent.com/AlexanderTramp/Earloop/main/site/dict/ecdict-ext-v1.json.gz",
				"https://cdn.jsdelivr.net/gh/AlexanderTramp/Earloop@main/site/dict/ecdict-ext-v1.json.gz",
				"https://fastly.jsdelivr.net/gh/AlexanderTramp/Earloop@main/site/dict/ecdict-ext-v1.json.gz",
			},
			SHA256: "d3df7e6b257b2eaf9c44b2b9bbd572d0044ed11b1aad7eb835218cf559839c69",
			Dir:    "dict", Entry: "ecdict-ext-v1.json.gz", Size: 6882124,
		},
		KokoroModel: {
			URLs:    r2MirrorURLs("models/kokoro/kokoro-int8-multi-lang-v1_0.tar.bz2", githubReleaseURLs("k2-fsa", "sherpa-onnx", "tts-models", "kokoro-int8-multi-lang-v1_0.tar.bz2")...),
			SHA256:  "986f8279096a8feeba7debbb229c9d878cb52caed46ad53279b2a0557bf121d7",
			Archive: TarBz2, Dir: "kokoro",
			Entry: "kokoro-int8-multi-lang-v1_0/model.int8.onnx",
			Required: []string{
				"kokoro-int8-multi-lang-v1_0/voices.bin",
				"kokoro-int8-multi-lang-v1_0/tokens.txt",
				"kokoro-int8-multi-lang-v1_0/espeak-ng-data/phondata",
				"kokoro-int8-multi-lang-v1_0/espeak-ng-data/phontab",
				"kokoro-int8-multi-lang-v1_0/espeak-ng-data/phonindex",
				"kokoro-int8-multi-lang-v1_0/espeak-ng-data/en_dict",
				"kokoro-int8-multi-lang-v1_0/lexicon-us-en.txt",
				"kokoro-int8-multi-lang-v1_0/lexicon-gb-en.txt",
				"kokoro-int8-multi-lang-v1_0/lexicon-zh.txt",
				"kokoro-int8-multi-lang-v1_0/date-zh.fst",
				"kokoro-int8-multi-lang-v1_0/number-zh.fst",
				"kokoro-int8-multi-lang-v1_0/phone-zh.fst",
				"kokoro-int8-multi-lang-v1_0/dict",
			},
			Size: 132371493,
		},
		PronunciationModel: {
			URLs: r2MirrorURLs(
				"models/pronunciation/en_w2v2_fc_10ms-int8.onnx",
				"https://huggingface.co/mnaoizyyy/charsiu-js-models/resolve/main/en_w2v2_fc_10ms/model_quantized.onnx",
				"https://hf-mirror.com/mnaoizyyy/charsiu-js-models/resolve/main/en_w2v2_fc_10ms/model_quantized.onnx",
			),
			SHA256: "53f5b163ea1f9f995ecf38bfc91994411505d8a970b912cf6b5544c8f28e916d",
			Dir:    "pronunciation",
			Entry:  "en_w2v2_fc_10ms-int8.onnx",
			Size:   123010803,
		},
	}
	switch goos {
	case "darwin":
		addMacTools(assets, goarch)
	case "windows":
		if goarch == "amd64" {
			addWindowsTools(assets, usesLegacyCrispASR(goos, goarch, avx2, fma))
		}
	}
	addSherpaRuntime(assets, goos, goarch)
	addRapidOCR(assets, goos, goarch)
	return assets
}

func rapidOCRModelAsset(hfPath, file, sha string, size int64) Asset {
	return Asset{
		URLs: r2MirrorURLs(
			"models/rapidocr/"+hfPath,
			"https://huggingface.co/SWHL/RapidOCR/resolve/main/"+hfPath,
			"https://hf-mirror.com/SWHL/RapidOCR/resolve/main/"+hfPath,
		),
		SHA256: sha,
		Dir:    "rapidocr-models",
		Entry:  file,
		Size:   size,
	}
}

func addRapidOCR(assets map[string]Asset, goos, goarch string) {
	const version = "1.2.2"
	switch {
	case goos == "darwin":
		assets[RapidOCR] = Asset{
			URLs:       r2MirrorURLs("tools/rapidocr/"+version+"/macos-bin.7z", githubReleaseURLs("RapidAI", "RapidOcrOnnx", version, "macos-bin.7z")...),
			SHA256:     "c382c54e1b4dbcc8b2a5e5174691e37ce7881c6a214b1857efd8ea86541a5b97",
			Archive:    SevenZip,
			Dir:        "rapidocr-" + version,
			Entry:      "macos-bin/Darwin-BIN-CPU/RapidOcrOnnx",
			Check:      []string{"--version"},
			Executable: true,
			Size:       12632302,
		}
	case goos == "windows" && goarch == "amd64":
		assets[RapidOCR] = Asset{
			URLs:       r2MirrorURLs("tools/rapidocr/"+version+"/windows-bin.7z", githubReleaseURLs("RapidAI", "RapidOcrOnnx", version, "windows-bin.7z")...),
			SHA256:     "827c6415a6856b72f1989c882f0651a32610427987d73afc32be1dc0ade80045",
			Archive:    SevenZip,
			Dir:        "rapidocr-" + version,
			Entry:      "windows-bin/win-BIN-CPU-x64/RapidOcrOnnx.exe",
			Check:      []string{"--version"},
			Executable: true,
			Size:       9394334,
		}
	default:
		return
	}
	assets[RapidOCRDet] = rapidOCRModelAsset("PP-OCRv4/ch_PP-OCRv4_det_infer.onnx", "ch_PP-OCRv4_det_infer.onnx", "d2a7720d45a54257208b1e13e36a8479894cb74155a5efe29462512d42f49da9", 4745517)
	assets[RapidOCRRec] = rapidOCRModelAsset("PP-OCRv4/ch_PP-OCRv4_rec_infer.onnx", "ch_PP-OCRv4_rec_infer.onnx", "48fc40f24f6d2a207a2b1091d3437eb3cc3eb6b676dc3ef9c37384005483683b", 10857958)
	assets[RapidOCRCls] = rapidOCRModelAsset("PP-OCRv3/ch_ppocr_mobile_v2.0_cls_train.onnx", "ch_ppocr_mobile_v2.0_cls_infer.onnx", "70581b300b83babd9e0dd1d7d74c5b006869e8796da277a70c2e405bf9d77c82", 581639)
	assets[RapidOCRKeys] = Asset{
		URLs: r2MirrorURLs(
			"models/rapidocr/ppocr_keys_v1.txt",
			"https://raw.githubusercontent.com/RapidAI/RapidOcrOnnx/main/models/ppocr_keys_v1.txt",
			"https://gh-proxy.com/https://raw.githubusercontent.com/RapidAI/RapidOcrOnnx/main/models/ppocr_keys_v1.txt",
			"https://ghproxy.net/https://raw.githubusercontent.com/RapidAI/RapidOcrOnnx/main/models/ppocr_keys_v1.txt",
		),
		SHA256: "28b2362ad4ab2dc38769aa72feb535e3a9ddb3fd2a7585a05920e6393b1dc7f7",
		Dir:    "rapidocr-models",
		Entry:  "ppocr_keys_v1.txt",
		Size:   26249,
	}
}

// addSherpaRuntime adds the sherpa-onnx C API runtime for the platforms whose
// release archives are pinned. It is the development fallback for local
// speech synthesis.
func addSherpaRuntime(assets map[string]Asset, goos, goarch string) {
	const version = "v1.13.8"
	add := func(platform, sha string, size int64, entry string, required ...string) {
		root := "sherpa-onnx-" + version + "-" + platform
		paths := make([]string, len(required))
		for i, name := range required {
			paths[i] = root + "/" + name
		}
		file := root + ".tar.bz2"
		assets[SherpaRuntime] = Asset{
			URLs:     r2MirrorURLs("tools/sherpa-onnx/"+version+"/"+file, githubReleaseURLs("k2-fsa", "sherpa-onnx", version, file)...),
			SHA256:   sha,
			Archive:  TarBz2,
			Dir:      "sherpa-onnx-" + version,
			Entry:    root + "/" + entry,
			Required: paths,
			Size:     size,
		}
	}
	switch {
	case goos == "darwin" && goarch == "arm64":
		add("osx-arm64-shared-lib", "ae77050cdae565496059d96f5ab33d77b397a0864282a4e4a26e3b3b3effb948", 8773198, "lib/libsherpa-onnx-c-api.dylib", "lib/libonnxruntime.dylib")
	case goos == "darwin" && goarch == "amd64":
		add("osx-x64-shared-lib", "0f88371565a06372889c76266e253abd1b415fcc6f98232cabd968933efb0711", 10014197, "lib/libsherpa-onnx-c-api.dylib", "lib/libonnxruntime.dylib")
	case goos == "windows" && goarch == "amd64":
		add("win-x64-shared-MT-Release-lib", "b8eedf41bd6d3779218887b48367bb7a3ece5aaa7667f01f69ee823a12b0a9e7", 8032957, "lib/sherpa-onnx-c-api.dll", "lib/onnxruntime.dll", "lib/onnxruntime_providers_shared.dll")
	}
}

// addMacTools adds the helper programs for macOS. yt-dlp is the folder build
// (a program with its libraries beside it), for both processors: the
// single-file build unpacks itself into a fresh temporary folder at every
// start, and macOS then checks each of those files again, which kept every
// call waiting about eleven seconds before it did anything.
func addMacTools(assets map[string]Asset, goarch string) {
	assets[YtDlp] = Asset{
		URLs:         r2MirrorURLs("tools/yt-dlp/latest/yt-dlp_macos.zip", githubMirrorURLs("https://github.com/yt-dlp/yt-dlp/releases/latest/download/yt-dlp_macos.zip")...),
		ChecksumURL:  "https://github.com/yt-dlp/yt-dlp/releases/latest/download/SHA2-256SUMS",
		ChecksumURLs: r2MirrorURLs("tools/yt-dlp/latest/SHA2-256SUMS", githubMirrorURLs("https://github.com/yt-dlp/yt-dlp/releases/latest/download/SHA2-256SUMS")...),
		ChecksumFile: "yt-dlp_macos.zip",
		Archive:      Zip, Whole: true,
		Dir: "yt-dlp", Entry: "yt-dlp_macos", Check: []string{"--version"}, Executable: true, Size: 54175412,
		System: []string{"yt-dlp"},
	}
	switch goarch {
	case "arm64":
		assets[Bun] = bunAsset("darwin-aarch64", "b5d6bc2e13caf14e57c89661e89efd073ff16165b41bfe43882616410609cd10", "bun", 39827261)
		assets[FFmpeg] = Asset{
			URLs:    r2MirrorURLs("tools/ffmpeg/9.1/ffmpeg-macos-arm64.zip", "https://ffmpeg.martin-riedl.de/download/macos/arm64/1795207104_9.1/ffmpeg.zip"),
			SHA256:  "1f66e9a690a7f1c9e60b012379f8869c11818d1797f45b21dbb2f2564ba61ae1",
			Archive: Zip, Dir: "ffmpeg-9.1", Entry: "ffmpeg", Check: []string{"-version"}, Executable: true, Size: 28623086,
			System: []string{"ffmpeg"},
		}
		assets[CrispASR] = Asset{
			URLs:    r2MirrorURLs("tools/crispasr/"+crispASRVersion+"/crispasr-macos-arm64.tar.gz", githubReleaseURLs("CrispStrobe", "CrispASR", crispASRVersion, "crispasr-macos-arm64.tar.gz")...),
			SHA256:  "7b04a0ad344293f360636985e26a02efb8ef7f84fa2def991eaa3f4237f105dc",
			Archive: TarGz, Dir: "crispasr-" + crispASRVersion, Entry: "crispasr-macos-arm64/crispasr", Check: []string{"--version"}, Executable: true, Size: 18679584,
		}
	case "amd64":
		assets[Bun] = bunAsset("darwin-x64", "a4972e778cce4b6a194d7d289f326aa61576d71d80b7a53e9da2f3739566e5fd", "bun", 43473769)
		assets[FFmpeg] = Asset{
			URLs:    r2MirrorURLs("tools/ffmpeg/9.1/ffmpeg-macos-amd64.zip", "https://ffmpeg.martin-riedl.de/download/macos/amd64/1795212433_9.1/ffmpeg.zip"),
			SHA256:  "35b3d82cccc2c1d644d49d15f5e57eb913a08ef68f798042c90eecec62c51f1e",
			Archive: Zip, Dir: "ffmpeg-9.1", Entry: "ffmpeg", Check: []string{"-version"}, Executable: true, Size: 34064287,
			System: []string{"ffmpeg"},
		}
		assets[CrispASR] = Asset{
			URLs:    r2MirrorURLs("tools/crispasr/"+crispASRVersion+"/crispasr-macos-x86_64.tar.gz", githubReleaseURLs("CrispStrobe", "CrispASR", crispASRVersion, "crispasr-macos-x86_64.tar.gz")...),
			SHA256:  "b1f263696566de64f1a8d36ae4014acf8dcb2c6376431d0cb30a011d7bd7c5c6",
			Archive: TarGz, Dir: "crispasr-" + crispASRVersion, Entry: "crispasr-macos-x86_64/crispasr", Check: []string{"--version"}, Executable: true, Size: 19275032,
		}
	}
}

// addWindowsTools adds the helper programs for Windows on x86-64.
func addWindowsTools(assets map[string]Asset, legacyCrispASR bool) {
	assets[YtDlp] = Asset{
		URLs:         r2MirrorURLs("tools/yt-dlp/latest/yt-dlp.exe", githubMirrorURLs("https://github.com/yt-dlp/yt-dlp/releases/latest/download/yt-dlp.exe")...),
		ChecksumURL:  "https://github.com/yt-dlp/yt-dlp/releases/latest/download/SHA2-256SUMS",
		ChecksumURLs: r2MirrorURLs("tools/yt-dlp/latest/SHA2-256SUMS", githubMirrorURLs("https://github.com/yt-dlp/yt-dlp/releases/latest/download/SHA2-256SUMS")...),
		ChecksumFile: "yt-dlp.exe",
		Dir:          "yt-dlp", Entry: "yt-dlp.exe", Check: []string{"--version"}, Executable: true, Size: 18000000,
		System: []string{"yt-dlp"},
	}
	assets[Bun] = bunAsset("windows-x64", "815ab45ec7f549abf87e6869584b506eab088e24225683957b7e150b47d6de30", "bun.exe", 54437990)
	assets[FFmpeg] = Asset{
		URLs:    r2MirrorURLs("tools/ffmpeg/7.1.1/ffmpeg-7.1.1-essentials_build.zip", githubReleaseURLs("GyanD", "codexffmpeg", "7.1.1", "ffmpeg-7.1.1-essentials_build.zip")...),
		SHA256:  "04861d3339c5ebe38b56c19a15cf2c0cc97f5de4fa8910e4d47e5e6404e4a2d4",
		Archive: Zip, Dir: "ffmpeg-7.1.1", Entry: "ffmpeg-7.1.1-essentials_build/bin/ffmpeg.exe", Check: []string{"-version"}, Executable: true, Size: 92234348,
		System: []string{"ffmpeg"},
	}
	assets[CrispASR] = crispASRWindowsAsset(legacyCrispASR)
}

func crispASRWindowsAsset(legacy bool) Asset {
	if legacy {
		file := "crispasr-windows-x86_64-cpu-legacy.zip"
		return Asset{
			URLs:    r2MirrorURLs("tools/crispasr/"+crispASRVersion+"/"+file, githubReleaseURLs("CrispStrobe", "CrispASR", crispASRVersion, file)...),
			SHA256:  "0c2c7968e0a35d5919707933dfed2e334d94f371dd451556f74ee3ee1e29234d",
			Archive: Zip, Whole: true, Dir: "crispasr-" + crispASRVersion + "-cpu-legacy", Entry: "crispasr-windows-x86_64-cpu-legacy/crispasr.exe", Check: []string{"--version"}, Executable: true, Size: 8899393,
		}
	}
	file := "crispasr-windows-x86_64-cpu.zip"
	return Asset{
		URLs:    r2MirrorURLs("tools/crispasr/"+crispASRVersion+"/"+file, githubReleaseURLs("CrispStrobe", "CrispASR", crispASRVersion, file)...),
		SHA256:  "7bfb1f91babc278032235b9210c2b867f6968152b70a9eccc615db488a8a6c1e",
		Archive: Zip, Whole: true, Dir: "crispasr-" + crispASRVersion, Entry: "crispasr-windows-x86_64-cpu/crispasr.exe", Check: []string{"--version"}, Executable: true, Size: 9480964,
	}
}

// isDefaultStandardWindowsCrispASR reports whether a is the default Windows
// amd64 standard build, the only asset the runtime fallback may replace.
func isDefaultStandardWindowsCrispASR(a Asset) bool {
	standard := crispASRWindowsAsset(false)
	return a.Dir == standard.Dir && a.Entry == standard.Entry &&
		a.Archive == standard.Archive && a.Whole == standard.Whole
}

// CanFallbackCrispASR reports whether the configured CrispASR is the default
// Windows standard build that may switch to the compatible build at runtime.
func (m *Manager) CanFallbackCrispASR() bool {
	a, ok := m.Assets[CrispASR]
	return ok && isDefaultStandardWindowsCrispASR(a)
}

// SwitchToLegacyCrispASR records that the default Windows standard CrispASR
// failed on this CPU. It leaves Assets untouched; lookups resolve the
// compatible asset from a local copy instead. It returns false for any other
// asset.
func (m *Manager) SwitchToLegacyCrispASR() bool {
	a, ok := m.Assets[CrispASR]
	if !ok || !isDefaultStandardWindowsCrispASR(a) {
		return false
	}
	m.legacyCrispASR.Store(true)
	return true
}

func (m *Manager) asset(name string) (Asset, bool) {
	a, ok := m.Assets[name]
	if !ok {
		return Asset{}, false
	}
	if name == CrispASR && m.legacyCrispASR.Load() && isDefaultStandardWindowsCrispASR(a) {
		return crispASRWindowsAsset(true), true
	}
	return a, true
}

// ErrUnsupported means the asset cannot be installed on this platform.
var ErrUnsupported = errors.New("当前系统暂不支持自动安装")

func (m *Manager) path(a Asset) string {
	return filepath.Join(m.Dir, a.Dir, filepath.FromSlash(a.Entry))
}

// Find returns the path of an installed asset: a copy already on the machine
// first, then the app's own. The bool is false when neither exists.
func (m *Manager) Find(name string) (string, bool) {
	a, ok := m.asset(name)
	if !ok {
		return "", false
	}
	return m.findAsset(a)
}

func (m *Manager) findAsset(a Asset) (string, bool) {
	for _, program := range a.System {
		if p, err := exec.LookPath(program); err == nil {
			return p, true
		}
		for _, dir := range m.SearchDirs {
			p := filepath.Join(dir, program)
			if info, err := os.Stat(p); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
				return p, true
			}
		}
	}
	if info, err := os.Stat(m.path(a)); err == nil && info.Size() > 0 && verifyRequired(filepath.Join(m.Dir, a.Dir), a) {
		return m.path(a), true
	}
	return "", false
}

// Managed reports whether name resolves to the app's own copy.
func (m *Manager) Managed(name string) bool {
	p, ok := m.Find(name)
	return ok && strings.HasPrefix(p, m.Dir)
}

// Ensure returns the path of name, downloading and verifying it first when it
// is not installed.
func (m *Manager) Ensure(ctx context.Context, name string, progress Progress) (string, error) {
	a, ok := m.asset(name)
	if !ok {
		return "", fmt.Errorf("%s：%w", name, ErrUnsupported)
	}
	if p, ok := m.findAsset(a); ok {
		return p, nil
	}
	if err := m.install(ctx, a, name, progress); err != nil {
		return "", fmt.Errorf("安装 %s 失败：%w", strings.TrimPrefix(name, "model:"), err)
	}
	return m.path(a), nil
}

func (m *Manager) install(ctx context.Context, a Asset, name string, progress Progress) error {
	if err := os.MkdirAll(m.Dir, 0o700); err != nil {
		return err
	}
	want, err := m.expectedSum(ctx, a)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(m.Dir, "download-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	label := strings.TrimPrefix(name, "model:")
	var lastErr error
	if strings.HasPrefix(name, "model:") {
		lastErr = m.fetchModel(ctx, a, want, tmp, progress)
	} else {
		urls := a.URLs
		if len(urls) > 1 {
			sources := m.modelSources(ctx, urls)
			urls = make([]string, len(sources))
			for i, source := range sources {
				urls[i] = source.url
			}
		}
		for _, url := range urls {
			if _, err = tmp.Seek(0, io.SeekStart); err == nil {
				err = tmp.Truncate(0)
			}
			if err != nil {
				return err
			}
			var got string
			if got, lastErr = m.fetch(ctx, url, tmp, label, a.Size, progress); lastErr != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				continue
			}
			if got != want {
				lastErr = fmt.Errorf("校验失败：下载内容的 SHA-256 与预期不符（%s）", url)
				continue
			}
			lastErr = nil
			break
		}
	}
	if lastErr != nil {
		return lastErr
	}
	dir := filepath.Join(m.Dir, a.Dir)
	if a.Archive == TarBz2 {
		if err = ctx.Err(); err != nil {
			return err
		}
		staging, err := os.MkdirTemp(m.Dir, "extract-*")
		if err != nil {
			return err
		}
		defer os.RemoveAll(staging)
		if err = extractTarBz2Context(ctx, tmp.Name(), staging, progress); err != nil {
			return err
		}
		if err = ctx.Err(); err != nil {
			return err
		}
		if !verifyAssetDir(staging, a) {
			return errors.New("压缩包缺少运行所需的文件")
		}
		return replaceDir(staging, dir)
	}
	if err = os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	switch a.Archive {
	case Zip:
		err = extractZip(tmp.Name(), dir, a.Entry, a.Whole)
	case SevenZip:
		err = extractSevenZip(tmp.Name(), dir, a.Entry, a.Whole)
	case TarGz:
		err = extractTarGz(tmp.Name(), dir)
	default:
		// Close before moving on Windows; the source and destination share
		// the tools directory, so a plain file needs no second full copy.
		if err = tmp.Close(); err == nil {
			err = os.Rename(tmp.Name(), m.path(a))
		}
	}
	if err != nil {
		return err
	}
	if a.Executable {
		if err = os.Chmod(m.path(a), 0o755); err != nil {
			return err
		}
		if err = run(ctx, m.path(a), a.Check); err != nil {
			os.Remove(m.path(a))
			return fmt.Errorf("下载的程序无法运行：%w", err)
		}
	}
	return nil
}

func (m *Manager) expectedSum(ctx context.Context, a Asset) (string, error) {
	if a.SHA256 != "" {
		return a.SHA256, nil
	}
	urls := a.ChecksumURLs
	if len(urls) == 0 {
		urls = githubMirrorURLs(a.ChecksumURL)
	}
	var lastErr error
	for _, raw := range urls {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		sum, err := m.fetchChecksum(ctx, raw, a.ChecksumFile)
		if err == nil {
			return sum, nil
		}
		lastErr = err
	}
	return "", lastErr
}

func (m *Manager) fetchChecksum(ctx context.Context, raw, file string) (string, error) {
	reqCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, raw, nil)
	if err != nil {
		return "", err
	}
	resp, err := m.HTTP.Do(req)
	if err != nil {
		if ctx.Err() == nil && errors.Is(reqCtx.Err(), context.DeadlineExceeded) {
			return "", errors.New("读取校验文件超时")
		}
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("读取校验文件失败：%s", resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(string(data), "\n") {
		if fields := strings.Fields(line); len(fields) == 2 && fields[1] == file {
			return fields[0], nil
		}
	}
	return "", fmt.Errorf("校验文件中没有 %s", file)
}

func (m *Manager) fetch(ctx context.Context, url string, dst io.Writer, label string, size int64, progress Progress) (string, error) {
	parent := ctx
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	timer := time.AfterFunc(modelStallTimeout, cancel)
	defer timer.Stop()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Earloop/0.1")
	resp, err := m.HTTP.Do(req)
	if err != nil {
		if parent.Err() == nil && ctx.Err() != nil {
			return "", errSourceTimeout
		}
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("服务器返回 %s：%s", resp.Status, url)
	}
	total := resp.ContentLength
	if total <= 0 {
		total = size
	}
	h := sha256.New()
	buf := make([]byte, 64<<10)
	var done int64
	for {
		n, err := resp.Body.Read(buf)
		if n > 0 {
			timer.Reset(modelStallTimeout)
			h.Write(buf[:n])
			if _, werr := dst.Write(buf[:n]); werr != nil {
				return "", werr
			}
			done += int64(n)
			if progress != nil {
				progress(label, done, total)
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			if parent.Err() == nil && ctx.Err() != nil {
				return "", errSourceTimeout
			}
			return "", err
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func run(ctx context.Context, path string, args []string) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	if out, err := subprocess.CommandContext(ctx, path, args...).CombinedOutput(); err != nil {
		return fmt.Errorf("%w：%s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err = os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return err
	}
	part := dst + ".part"
	out, err := os.OpenFile(part, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o700)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(part)
		return err
	}
	return os.Rename(part, dst)
}

// safeJoin refuses archive paths that would leave dir.
func safeJoin(dir, name string) (string, error) {
	p := filepath.Join(dir, filepath.FromSlash(name))
	if rel, err := filepath.Rel(dir, p); err != nil || strings.HasPrefix(rel, "..") {
		return "", fmt.Errorf("压缩包包含不安全的路径：%s", name)
	}
	return p, nil
}

// extractZip unpacks entry from the archive into dir, or, with whole, every
// file of it.
func extractZip(archive, dir, entry string, whole bool) error {
	r, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer r.Close()
	found := false
	for _, f := range r.File {
		if f.FileInfo().IsDir() || strings.HasPrefix(f.Name, "__MACOSX/") || !whole && f.Name != entry {
			continue
		}
		if err = extractZipFile(f, dir); err != nil {
			return err
		}
		found = found || f.Name == entry
	}
	if !found {
		return fmt.Errorf("压缩包中没有 %s", entry)
	}
	return nil
}

func extractSevenZip(archive, dir, entry string, whole bool) error {
	r, err := sevenzip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer r.Close()
	found := false
	for _, f := range r.File {
		name := strings.ReplaceAll(f.Name, "\\", "/")
		if f.FileInfo().IsDir() || !whole && name != entry {
			continue
		}
		dst, err := safeJoin(dir, name)
		if err != nil {
			return err
		}
		if err = os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		tmp := dst + ".src"
		werr := writeFile(tmp, rc)
		rc.Close()
		if werr != nil {
			_ = os.Remove(tmp)
			return werr
		}
		if err = os.Rename(tmp, dst); err != nil {
			_ = os.Remove(tmp)
			return err
		}
		found = found || name == entry
	}
	if !found {
		return fmt.Errorf("压缩包中没有 %s", entry)
	}
	return nil
}

func extractZipFile(f *zip.File, dir string) error {
	dst, err := safeJoin(dir, f.Name)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return err
	}
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	tmp := dst + ".src"
	if err = writeFile(tmp, rc); err != nil {
		return err
	}
	defer os.Remove(tmp)
	return copyFile(tmp, dst)
}

func extractTarGz(archive, dir string) error {
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		dst, err := safeJoin(dir, h.Name)
		if err != nil {
			return err
		}
		switch h.Typeflag {
		case tar.TypeDir:
			err = os.MkdirAll(dst, 0o700)
		case tar.TypeReg:
			if err = os.MkdirAll(filepath.Dir(dst), 0o700); err == nil {
				err = writeFile(dst, tr)
			}
			if err == nil {
				err = os.Chmod(dst, os.FileMode(h.Mode)&0o777|0o600)
			}
		}
		if err != nil {
			return err
		}
	}
}

func writeFile(path string, r io.Reader) error {
	out, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, r)
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	return err
}

// installedSumFile is written beside a folder install and holds the SHA-256 of
// the archive it was unpacked from, so that an update can tell whether the
// published release differs without downloading it.
const installedSumFile = ".sha256"

// UpdateYtDlp updates the app's own yt-dlp. YouTube changes often, so an old
// copy stops working; a copy installed by the user is left alone.
//
// Both the single-file build (Windows) and the folder build (macOS) verify
// against the published SHA-256 (preferring R2) and replace atomically so
// updates do not stall on direct GitHub requests inside yt-dlp -U.
func (m *Manager) UpdateYtDlp(ctx context.Context) error {
	a, ok := m.Assets[YtDlp]
	if !ok || !m.Managed(YtDlp) {
		return nil
	}
	if a.Archive != Plain {
		return m.updateFolderInstall(ctx, a)
	}
	return m.updatePlainInstall(ctx, a)
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err = io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// updatePlainInstall replaces a single-file managed binary with the latest
// verified release when its local SHA-256 differs from the published checksum.
func (m *Manager) updatePlainInstall(ctx context.Context, a Asset) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	fail := func(err error) error { return fmt.Errorf("更新 yt-dlp 失败：%w", err) }
	want, err := m.expectedSum(ctx, a)
	if err != nil {
		return fail(err)
	}
	target := m.path(a)
	if have, err := fileSHA256(target); err == nil && strings.EqualFold(have, want) {
		return os.WriteFile(target+".checked", nil, 0o600)
	}

	staged := a
	staged.Dir, staged.SHA256 = a.Dir+".new", want
	stagedDir := filepath.Join(m.Dir, staged.Dir)
	if err = os.RemoveAll(stagedDir); err != nil {
		return fail(err)
	}
	defer os.RemoveAll(stagedDir)
	if err = m.install(ctx, staged, YtDlp, nil); err != nil {
		return fail(err)
	}
	if err = os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		return fail(err)
	}
	previous := target + ".old"
	_ = os.Remove(previous)
	if err = os.Rename(target, previous); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fail(err)
	}
	if err = os.Rename(m.path(staged), target); err != nil {
		_ = os.Rename(previous, target)
		return fail(err)
	}
	_ = os.Remove(previous)
	return os.WriteFile(target+".checked", nil, 0o600)
}

// updateFolderInstall replaces the install folder of a with the latest
// release, unless the folder already came from that release. The release is
// unpacked beside the old folder and swapped in only after it starts, so a
// failed update leaves the working copy untouched.
func (m *Manager) updateFolderInstall(ctx context.Context, a Asset) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	fail := func(err error) error { return fmt.Errorf("更新 yt-dlp 失败：%w", err) }
	want, err := m.expectedSum(ctx, a)
	if err != nil {
		return fail(err)
	}
	dir := filepath.Join(m.Dir, a.Dir)
	if have, _ := os.ReadFile(filepath.Join(dir, installedSumFile)); string(have) == want {
		return os.WriteFile(m.path(a)+".checked", nil, 0o600)
	}

	staged := a
	staged.Dir, staged.SHA256 = a.Dir+".new", want
	stagedDir := filepath.Join(m.Dir, staged.Dir)
	if err = os.RemoveAll(stagedDir); err != nil {
		return fail(err)
	}
	defer os.RemoveAll(stagedDir)
	if err = m.install(ctx, staged, YtDlp, nil); err != nil {
		return fail(err)
	}
	for name, content := range map[string]string{installedSumFile: want, filepath.Base(m.path(a)) + ".checked": ""} {
		if err = os.WriteFile(filepath.Join(stagedDir, name), []byte(content), 0o600); err != nil {
			return fail(err)
		}
	}

	previous := dir + ".old"
	if err = os.RemoveAll(previous); err != nil {
		return fail(err)
	}
	if err = os.Rename(dir, previous); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fail(err)
	}
	if err = os.Rename(stagedDir, dir); err != nil {
		_ = os.Rename(previous, dir)
		return fail(err)
	}
	return os.RemoveAll(previous)
}

// YtDlpUpdateDue reports whether the app's yt-dlp was last updated over a week ago.
func (m *Manager) YtDlpUpdateDue() bool {
	a, ok := m.Assets[YtDlp]
	if !ok || !m.Managed(YtDlp) {
		return false
	}
	info, err := os.Stat(m.path(a) + ".checked")
	if err != nil {
		info, err = os.Stat(m.path(a))
	}
	return err == nil && time.Since(info.ModTime()) > 7*24*time.Hour
}
