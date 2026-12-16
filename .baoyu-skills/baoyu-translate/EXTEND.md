# Earloop 英文字幕翻译评测偏好
# 依据上游 baoyu-translate v1.117.3（commit bf1ff076e25f8da4a339eb1c8cf03361fea5ea4c）
# 的 EXTEND.md schema 编写。本文件用于开发阶段制作与复核评测参考稿，
# 不代表 Earloop 运行时安装或调用该 Skill。

target_language: zh-CN
default_mode: refined
audience: "中文母语的英语学习者"
style: "按素材体裁分派：生活对话与教学播客使用对话口语体（conversational），保留停顿、语气和口语节奏；新闻财经与主题演讲使用正式体（formal），准确保留归因、不确定性、数字、单位和论证顺序。字幕逐行对应，表达自然简洁，不合并、不拆分、不追加解释。"
chunk_threshold: 4000
chunk_max_words: 5000

# 小型术语表：仅覆盖评测与字幕中反复出现的固定术语。
# 普通多义词（如 buy、run、bite）按语境处理，不进入术语表。
glossary:
  - from: "basis point"
    to: "基点"
    note: "财经语境；保留数字与单位对应，例如 25 basis points → 25 个基点"
  - from: "inflation"
    to: "通胀"
    note: "财经字幕中的简洁说法；需要完整术语时可用“通货膨胀”"
  - from: "interest rate"
    to: "利率"
    note: "财经语境"
  - from: "central bank"
    to: "央行"
    note: "泛指机构时；具名机构使用其正式译名"
  - from: "Federal Reserve"
    to: "美联储"
    note: "专名"
  - from: "supply chain"
    to: "供应链"
    note: "商业与财经语境"
  - from: "quarterly profit"
    to: "季度利润"
    note: "财经语境"
  - from: "chief executive"
    to: "首席执行官"
    note: "首次出现可用全称，后续可用“该公司首席执行官”"
  - from: "merger"
    to: "合并案"
    note: "财经语境；视句子可作“合并”"
  - from: "regulator"
    to: "监管机构"
    note: "财经与政策语境"
  - from: "emergency room"
    to: "急诊室"
    note: "医疗语境"
  - from: "marathon"
    to: "马拉松"
    note: "赛事名称"
