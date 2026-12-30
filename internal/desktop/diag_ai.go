package desktop

import (
	"context"
	"errors"
	"net"
	"strings"

	"earloop/internal/assistant"
)

// AI diagnosis: episode summaries, sentence grammar notes, word explanations,
// blurbs, speaking feedback, single-sentence translations and model-list
// fetches each record one operation with preset sources and classification
// codes. Prompts, replies, API keys, URLs and raw error text never enter the
// diagnostic journal; redacted error details go to logs/errors.jsonl.

const (
	diagAISourceSummary   = "AI 总结"
	diagAISourceGrammar   = "语法分析"
	diagAISourceLookup    = "词义解释"
	diagAISourceBlurb     = "简介概括"
	diagAISourceFeedback  = "口语点评"
	diagAISourceModels    = "模型列表"
	diagAISourceTranslate = "单句翻译"

	diagHookDepAI = "AI 服务"

	diagAIStageStreamBreak = "流式中断"
	diagAIStageEmpty       = "内容为空"

	diagAICodeStreamJSON  = "AI-STREAM-JSON"
	diagAICodeStreamEOF   = "AI-STREAM-EOF"
	diagAICodeStreamLimit = "AI-STREAM-LIMIT"
	diagAICodeHTTP        = "AI-HTTP"
	diagAICodeAuth        = "AI-AUTH"
	diagAICodeRate        = "AI-RATE"
	diagAICodeTimeout     = "AI-TIMEOUT"
	diagAICodeNet         = "AI-NET"
	diagAICodeLength      = "AI-LENGTH"
	diagAICodeFinish      = "AI-FINISH"
	diagAICodeEmpty       = "AI-EMPTY"
	diagAICodeParse       = "AI-PARSE"
	diagAICodeConfig      = "AI-CONFIG"
	diagAICodeFail        = "AI-FAIL"
)

// diagAISources lists the fixed source names that belong to AI features.
var diagAISources = map[string]bool{
	diagAISourceSummary:   true,
	diagAISourceGrammar:   true,
	diagAISourceLookup:    true,
	diagAISourceBlurb:     true,
	diagAISourceFeedback:  true,
	diagAISourceModels:    true,
	diagAISourceTranslate: true,
}

func diagAIOp(op diagOp) bool {
	return diagAISources[op.Source]
}

// diagAIEvidence is the fixed explanation attached to each AI classification
// code, merged into the store's whitelist at start-up.
var diagAIEvidence = map[string]diagEvidence{
	diagAICodeStreamJSON: {
		Stage:     diagAIStageStreamBreak,
		Technical: "assistant.stream · sse · json",
		Hint:      "重试一次；若仍失败，打开「报错日志」查看流式响应元数据（状态码、类型、帧数、是否多行 data）",
	},
	diagAICodeStreamEOF: {
		Stage:     diagAIStageStreamBreak,
		Technical: "assistant.stream · sse · eof",
		Hint:      "检查网络或代理稳定性后重试；若反复中断，打开「报错日志」查看已读字节与耗时",
	},
	diagAICodeStreamLimit: {
		Stage:     diagAIStageStreamBreak,
		Technical: "assistant.stream · sse · limit",
		Hint:      "流式响应超过大小上限，请重试或更换模型",
	},
	diagAICodeHTTP: {
		Stage:     "请求中",
		Technical: "assistant.http · status · error",
		Hint:      "检查「设置 → AI 与模型」中的服务地址、模型名称与服务状态",
	},
	diagAICodeAuth: {
		Stage:     "连接失败",
		Technical: "assistant.http · auth · denied",
		Hint:      "检查「设置 → AI 与模型」中的 API Key 或账户权限后重试",
	},
	diagAICodeRate: {
		Stage:     "连接等待",
		Technical: "assistant.http · rate · limit",
		Hint:      "稍后重试，或检查 AI 服务商的频率限制与账户额度",
	},
	diagAICodeTimeout: {
		Stage:     "超时",
		Technical: "assistant.http · timeout",
		Hint:      "检查网络或代理后重试，必要时更换响应更快的模型",
	},
	diagAICodeNet: {
		Stage:     "连接失败",
		Technical: "assistant.http · network",
		Hint:      "检查网络、代理或 TLS 证书设置后重试",
	},
	diagAICodeLength: {
		Stage:     "生成失败",
		Technical: "assistant.stream · finish · length",
		Hint:      "模型输出达到长度上限，请重试或更换上下文更长的模型",
	},
	diagAICodeFinish: {
		Stage:     "生成失败",
		Technical: "assistant.stream · finish · other",
		Hint:      "模型未正常完成生成，请重试或更换模型",
	},
	diagAICodeEmpty: {
		Stage:     diagAIStageEmpty,
		Technical: "assistant.stream · content · empty",
		Hint:      "模型未返回正文，请重试或更换模型",
	},
	diagAICodeParse: {
		Stage:     "解析失败",
		Technical: "assistant.parse · json",
		Hint:      "模型返回内容不符合结构要求，请重试或更换模型",
	},
	diagAICodeConfig: {
		Stage:     "准备模型",
		Technical: "assistant.config · invalid",
		Hint:      "检查「设置 → AI 与模型」中的服务地址和模型名称",
	},
	diagAICodeFail: {
		Stage:     "生成失败",
		Technical: "assistant.call · other",
		Hint:      "重试一次，并查看「报错日志」中的详细信息",
	},
}

// diagAIErrorCode folds an AI failure into a preset classification code and
// dependency. The raw error never leaves this function.
func diagAIErrorCode(err error) (code, dep string) {
	if err == nil || errors.Is(err, context.Canceled) {
		return "", ""
	}
	var streamErr *assistant.StreamError
	if errors.As(err, &streamErr) {
		switch streamErr.Kind {
		case "json":
			return diagAICodeStreamJSON, diagHookDepAI
		case "limit":
			return diagAICodeStreamLimit, diagHookDepAI
		case "eof", "scanner", "service":
			return diagAICodeStreamEOF, diagHookDepAI
		case "http":
			switch streamErr.Status {
			case 401, 403:
				return diagAICodeAuth, diagHookDepAI
			case 402, 429:
				return diagAICodeRate, diagHookDepAI
			default:
				return diagAICodeHTTP, diagHookDepAI
			}
		case "length":
			return diagAICodeLength, diagHookDepAI
		case "finish":
			return diagAICodeFinish, diagHookDepAI
		case "empty":
			return diagAICodeEmpty, diagHookDepAI
		case "timeout":
			return diagAICodeTimeout, diagHookDepNetwork
		}
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return diagAICodeTimeout, diagHookDepNetwork
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return diagAICodeTimeout, diagHookDepNetwork
	}
	msg := strings.ToLower(err.Error())
	switch {
	case strings.Contains(msg, "ai 设置"):
		return diagAICodeConfig, diagHookDepAI
	case strings.Contains(msg, "流式响应格式无效"):
		return diagAICodeStreamJSON, diagHookDepAI
	case strings.Contains(msg, "提前结束"):
		return diagAICodeStreamEOF, diagHookDepAI
	case strings.Contains(msg, "长度上限"):
		return diagAICodeLength, diagHookDepAI
	case strings.Contains(msg, "未返回正文") || strings.Contains(msg, "空译文"):
		return diagAICodeEmpty, diagHookDepAI
	case strings.Contains(msg, "未正常完成"):
		return diagAICodeFinish, diagHookDepAI
	case strings.Contains(msg, "格式无法识别") || strings.Contains(msg, "旧版语法标注") || strings.Contains(msg, "没有内容"):
		return diagAICodeParse, diagHookDepAI
	case strings.Contains(msg, "http 401") || strings.Contains(msg, "http 403") || strings.Contains(msg, "401") || strings.Contains(msg, "403"):
		return diagAICodeAuth, diagHookDepAI
	case strings.Contains(msg, "http 429") || strings.Contains(msg, "http 402") || strings.Contains(msg, "额度") || strings.Contains(msg, "429"):
		return diagAICodeRate, diagHookDepAI
	case strings.Contains(msg, "http "):
		return diagAICodeHTTP, diagHookDepAI
	case strings.Contains(msg, "timeout") || strings.Contains(msg, "超时") || strings.Contains(msg, "deadline"):
		return diagAICodeTimeout, diagHookDepNetwork
	case strings.Contains(msg, "tls") || strings.Contains(msg, "x509") || strings.Contains(msg, "dial") ||
		strings.Contains(msg, "connection") || strings.Contains(msg, "reset") || strings.Contains(msg, "eof") ||
		strings.Contains(msg, "resolve") || strings.Contains(msg, "network") || strings.Contains(msg, "网络") ||
		strings.Contains(msg, "连接"):
		return diagAICodeNet, diagHookDepNetwork
	}
	return diagAICodeFail, diagHookDepAI
}

func (a *app) diagAIFinish(opID string, err error) {
	if opID == "" {
		return
	}
	if err == nil {
		a.diagHookStep(opID, diagHookStageDone, "ok", "", "", "")
		return
	}
	if errors.Is(err, context.Canceled) {
		a.diagHookStep(opID, diagHookStageCancelled, "cancelled", "", "", "")
		return
	}
	code, dep := diagAIErrorCode(err)
	stage := "生成失败"
	if ev, ok := diagAIEvidence[code]; ok {
		stage = ev.Stage
	}
	a.diagHookStep(opID, stage, "failed", code, dep, "")
}

// formatAIErrorForLog appends safe streaming metadata for logs/errors.jsonl
// while keeping err.Error() concise for the UI.
func formatAIErrorForLog(err error) string {
	if err == nil {
		return ""
	}
	var streamErr *assistant.StreamError
	if errors.As(err, &streamErr) {
		return streamErr.LogMessage()
	}
	return err.Error()
}

// reportAIError shows a concise error in the UI and writes detailed safe
// metadata to logs/errors.jsonl.
func (a *app) reportAIError(prefix string, err error) {
	a.err = prefix + err.Error()
	recordError(a.dataDir, prefix+formatAIErrorForLog(err))
}
