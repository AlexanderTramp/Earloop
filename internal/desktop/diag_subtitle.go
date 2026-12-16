package desktop

// diagSubtitleEvidence explains the preset subtitle classification codes.
// Values are derived from the code when a card is built and never come from
// raw errors, paths, URLs, titles or device identifiers.
const diagSubtitleCPUStage = "识别引擎不支持当前 CPU"

var diagSubtitleEvidence = map[string]diagEvidence{
	diagHookCodeSubCPU: {
		Stage:     diagSubtitleCPUStage,
		Technical: "transcribe.crisp · cpu · unsupported",
		Hint:      "CPU 不兼容，可为本地音视频导入同名 SRT 或 VTT 字幕",
	},
}
