// Package grammar reads and validates a model's analysis of an English sentence.
package grammar

import (
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Annotation is one marked span of the sentence.
type Annotation struct {
	// Text is the span, copied from the sentence.
	Text string `json:"text"`
	// Type is the span's role in its clause: subject, predicate, object,
	// complement, attributive, adverbial, appositive or connector.
	Type string `json:"type"`
	// Form is set for a clause or a non-finite phrase: clause, infinitive,
	// gerund, present-participle or past-participle.
	Form string `json:"form,omitempty"`
	// Sense is the meaning of an adverbial clause or phrase: time, cause, ...
	Sense string `json:"sense,omitempty"`
	// Head is the word an attributive or appositive modifies, or the word a
	// clause attaches to or completes.
	Head string `json:"head,omitempty"`
	// HeadOccurrence says which appearance of Head is meant, from 1.
	HeadOccurrence int `json:"head_occurrence,omitempty"`
	// Antecedent is the word a pronoun refers to.
	Antecedent string `json:"antecedent,omitempty"`
	// AntecedentOccurrence says which appearance of Antecedent is meant, from 1.
	AntecedentOccurrence int `json:"antecedent_occurrence,omitempty"`
	// Obstacle names what makes the span hard to read: inversion, ellipsis...
	Obstacle string `json:"obstacle,omitempty"`
	// Restore is the span in plain word order, with missing words put back.
	Restore string `json:"restore,omitempty"`
	// Note is a few words of explanation.
	Note string `json:"note,omitempty"`
	// Occurrence says which appearance of Text is meant, from 1.
	Occurrence int `json:"occurrence,omitempty"`

	// Start and End are the span's place in the sentence, in runes.
	Start, End int `json:"-"`
	// TargetStart and TargetEnd are the place of the word this span modifies
	// (Head) or refers to (Antecedent), in runes.
	TargetStart, TargetEnd int `json:"-"`
	// Relation says how TargetStart..TargetEnd is related to this span.
	Relation Relation `json:"-"`
	// Depth is how many other annotations contain this one.
	Depth int `json:"-"`
}

// Relation is the link between a span and the word it points to.
type Relation uint8

const (
	// RelationNone means the span has no verified target.
	RelationNone Relation = iota
	// RelationHead means a clause or phrase modifies or completes its Head.
	RelationHead
	// RelationAntecedent means a pronoun refers to its Antecedent.
	RelationAntecedent
)

// HasTarget reports whether the span has a verified word target.
func (a Annotation) HasTarget() bool {
	return a.Relation != RelationNone && a.TargetEnd > a.TargetStart && a.TargetStart >= 0
}

// TargetRange returns the target's rune range.
func (a Annotation) TargetRange() (start, end int, ok bool) {
	return a.TargetStart, a.TargetEnd, a.HasTarget()
}

// TargetText returns the target as it appears in sentence, or "".
func (a Annotation) TargetText(sentence string) string {
	s, e, ok := a.TargetRange()
	runes := []rune(sentence)
	if !ok || s < 0 || e > len(runes) || s >= e {
		return ""
	}
	return string(runes[s:e])
}

// Clause reports whether the span is a whole clause.
func (a Annotation) Clause() bool { return a.Form == "clause" }

var types = map[string]bool{"subject": true, "predicate": true, "object": true, "complement": true, "attributive": true, "adverbial": true, "appositive": true, "connector": true}

// ErrNone means the answer held no usable analysis for the sentence.
var ErrNone = errors.New("没有可用的标注")

type Expression struct {
	Text      string `json:"text"`
	Meaning   string `json:"meaning"`
	Usage     string `json:"usage"`
	Example   string `json:"example"`
	ExampleZH string `json:"example_zh"`
}

type Analysis struct {
	Translation string       `json:"translation"`
	Annotations []Annotation `json:"annotations"`
	Expressions []Expression `json:"expressions"`
	Legacy      bool         `json:"-"`
}

// ParseAnalysis reads both the current analysis and saved annotation arrays.
func ParseAnalysis(sentence, answer string) (Analysis, error) {
	start := strings.IndexAny(answer, "{[")
	if start >= 0 && answer[start] == '[' {
		marks, err := Parse(sentence, answer)
		return Analysis{Annotations: marks, Legacy: true}, err
	}
	var analysis Analysis
	if start < 0 || json.NewDecoder(strings.NewReader(answer[start:])).Decode(&analysis) != nil || analysis.Annotations == nil || analysis.Expressions == nil {
		return Analysis{}, errors.New("模型没有按要求返回句子分析")
	}
	analysis.Annotations = checkedAnnotations(sentence, analysis.Annotations)
	analysis.Expressions = checkedExpressions(sentence, analysis.Expressions)
	analysis.Translation = strings.TrimSpace(analysis.Translation)
	if len(analysis.Annotations) == 0 && len(analysis.Expressions) == 0 && analysis.Translation == "" {
		return Analysis{}, ErrNone
	}
	return analysis, nil
}

// expressionMinWords and expressionMaxWords keep the list to chunks a learner
// can reuse. The model is told this; the bound is the guard for the times it
// pads the list with a clause or a whole line anyway.
const (
	expressionMinWords = 2
	expressionMaxWords = 5
)

// reusableExpression reports whether text looks like a short expression rather
// than a clause, a whole subtitle line, or a name. A word after the first that
// starts with a capital letter is taken as a proper name ("saying Jingling
// Road Pier"), except the pronoun I.
func reusableExpression(text string) bool {
	fields := strings.Fields(text)
	if len(fields) < expressionMinWords || len(fields) > expressionMaxWords {
		return false
	}
	if strings.HasSuffix(text, ".") || strings.HasSuffix(text, "。") {
		return false
	}
	for _, field := range fields[1:] {
		r := []rune(strings.Trim(field, `.,!?;:"'“”‘’()[]…`))
		if len(r) == 0 || !unicode.IsUpper(r[0]) {
			continue
		}
		if r[0] == 'I' && (len(r) == 1 || r[1] == '\'') {
			continue // I, I'm, I've, I'd, I'll
		}
		return false
	}
	return true
}

func checkedExpressions(sentence string, raw []Expression) []Expression {
	var expressions []Expression
	seen := map[string]bool{}
	for _, expr := range raw {
		expr.Text = strings.TrimSpace(expr.Text)
		expr.Meaning = strings.TrimSpace(expr.Meaning)
		expr.Usage = strings.TrimSpace(expr.Usage)
		key := strings.ToLower(expr.Text)
		if expr.Text == "" || !reusableExpression(expr.Text) || !strings.Contains(sentence, expr.Text) || expr.Meaning == "" || seen[key] {
			continue
		}
		expr.Example, expr.ExampleZH = strings.TrimSpace(expr.Example), strings.TrimSpace(expr.ExampleZH)
		if expr.Example == "" || expr.ExampleZH == "" {
			expr.Example, expr.ExampleZH = "", ""
		}
		seen[key] = true
		expressions = append(expressions, expr)
		if len(expressions) == 3 {
			break
		}
	}
	return expressions
}

// Parse reads the model's answer for sentence. Annotations whose text is not
// in the sentence, whose type is unknown, or that cross another annotation
// are left out. They come back in the order they start, the longer first.
func Parse(sentence, answer string) ([]Annotation, error) {
	answer = strings.TrimSpace(answer)
	start, end := strings.Index(answer, "["), strings.LastIndex(answer, "]")
	if start < 0 || end <= start {
		return nil, errors.New("模型没有按要求返回 JSON 数组")
	}
	var raw []Annotation
	if err := json.Unmarshal([]byte(answer[start:end+1]), &raw); err != nil {
		return nil, errors.New("模型没有按要求返回 JSON 数组")
	}
	kept := checkedAnnotations(sentence, raw)
	if len(kept) == 0 {
		return nil, ErrNone
	}
	return kept, nil
}

func checkedAnnotations(sentence string, raw []Annotation) []Annotation {
	var found []Annotation
	for _, a := range raw {
		a.Text = strings.TrimSpace(a.Text)
		if !types[a.Type] || a.Text == "" {
			continue
		}
		pronoun := a.Antecedent != "" && !a.Clause()
		var from int
		var ok, pronounSure bool
		if pronoun {
			from, _, ok = locateWord(sentence, a.Text, a.Occurrence)
			if ok {
				pronounSure = true
			} else if a.Occurrence <= 0 {
				// A repeated pronoun without an occurrence cannot be tied to a
				// specific word; keep its first whole-word span without a link.
				from, _, ok = locateWord(sentence, a.Text, 1)
			}
		} else {
			from, ok = locate(sentence, a.Text, max(a.Occurrence, 1))
		}
		if !ok {
			continue
		}
		a.Start, a.End = from, from+utf8.RuneCountInString(a.Text)
		a.TargetStart, a.TargetEnd, a.Relation = 0, 0, RelationNone
		if pronoun && pronounSure {
			if ts, te, ok := locateWord(sentence, strings.TrimSpace(a.Antecedent), a.AntecedentOccurrence); ok && !overlaps(ts, te, a.Start, a.End) {
				a.TargetStart, a.TargetEnd, a.Relation = ts, te, RelationAntecedent
			}
		}
		if a.Relation == RelationNone && a.Head != "" {
			if ts, te, ok := locateWord(sentence, strings.TrimSpace(a.Head), a.HeadOccurrence); ok && !overlaps(ts, te, a.Start, a.End) {
				a.TargetStart, a.TargetEnd, a.Relation = ts, te, RelationHead
			}
		}
		found = append(found, a)
	}
	sort.SliceStable(found, func(i, j int) bool {
		if found[i].Start != found[j].Start {
			return found[i].Start < found[j].Start
		}
		return found[i].End > found[j].End
	})
	var kept []Annotation
	for _, a := range found {
		crossing := false
		for _, k := range kept {
			if a.Start < k.End && a.End > k.End {
				crossing = true
				break
			}
		}
		if crossing {
			continue
		}
		for _, k := range kept {
			if k.Start <= a.Start && a.End <= k.End {
				a.Depth++
			}
		}
		kept = append(kept, a)
	}
	return kept
}

// overlaps reports whether two rune ranges share a position.
func overlaps(aStart, aEnd, bStart, bEnd int) bool {
	return aStart < bEnd && aEnd > bStart
}

// locateWord finds the nth whole-word appearance of text in sentence, in runes.
// Without an occurrence, it returns a target only when the word appears once.
func locateWord(sentence, text string, nth int) (start, end int, ok bool) {
	if text == "" {
		return 0, 0, false
	}
	targetRunes := utf8.RuneCountInString(text)
	var matches [][2]int
	offset := 0
	for offset <= len(sentence) {
		i := strings.Index(sentence[offset:], text)
		if i < 0 {
			break
		}
		byteStart := offset + i
		byteEnd := byteStart + len(text)
		rStart := utf8.RuneCountInString(sentence[:byteStart])
		rEnd := rStart + targetRunes
		if wordBoundary(sentence, byteStart, byteEnd) {
			matches = append(matches, [2]int{rStart, rEnd})
		}
		offset = byteEnd
	}
	if len(matches) == 0 {
		return 0, 0, false
	}
	if nth > 0 {
		if nth > len(matches) {
			return 0, 0, false
		}
		m := matches[nth-1]
		return m[0], m[1], true
	}
	if len(matches) != 1 {
		return 0, 0, false
	}
	return matches[0][0], matches[0][1], true
}

// wordBoundary reports whether the bytes from..to in s are a whole word.
func wordBoundary(s string, from, to int) bool {
	before, _ := utf8.DecodeLastRuneInString(s[:from])
	after, _ := utf8.DecodeRuneInString(s[to:])
	return !wordRune(before) && !wordRune(after)
}

func wordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '\'' || r == '’' || r == '-'
}

// locate finds the nth appearance of text in sentence and returns where it
// starts, in runes.
func locate(sentence, text string, nth int) (int, bool) {
	offset := 0
	for ; nth > 0; nth-- {
		i := strings.Index(sentence[offset:], text)
		if i < 0 {
			return 0, false
		}
		offset += i
		if nth > 1 {
			offset += len(text)
		}
	}
	return utf8.RuneCountInString(sentence[:offset]), true
}

// Modifier reports whether the span is an attributive, adverbial or appositive
// that is not a clause: a phrase that can be taken out of the sentence.
func (a Annotation) Modifier() bool {
	if a.Clause() {
		return false
	}
	switch a.Type {
	case "attributive", "adverbial", "appositive":
		return true
	}
	return false
}

// Hard reports whether the span has something that makes it hard to read.
func (a Annotation) Hard() bool { return a.Obstacle != "" }

// Words counts the words of the span.
func (a Annotation) Words() int { return len(strings.Fields(a.Text)) }

// Node is an annotation with the annotations inside it.
type Node struct {
	Annotation
	Kids []*Node
}

// Tree arranges annotations, as Parse returns them, by nesting: the ones that
// sit in no other are the roots.
func Tree(notes []Annotation) []*Node {
	var roots []*Node
	var open []*Node
	for _, a := range notes {
		n := &Node{Annotation: a}
		for len(open) > 0 && open[len(open)-1].End <= a.Start {
			open = open[:len(open)-1]
		}
		if len(open) == 0 {
			roots = append(roots, n)
		} else {
			parent := open[len(open)-1]
			parent.Kids = append(parent.Kids, n)
		}
		open = append(open, n)
	}
	return roots
}

var roles = map[string]string{"subject": "主语", "predicate": "谓语", "object": "宾语", "complement": "补语", "attributive": "定语", "adverbial": "状语", "appositive": "同位语", "connector": "连接词"}

var clauses = map[string]string{"subject": "主语从句", "object": "宾语从句", "complement": "表语从句", "attributive": "定语从句", "adverbial": "状语从句", "appositive": "同位语从句"}

var adverbialClauses = map[string]string{"time": "时间状从", "place": "地点状从", "cause": "原因状从", "condition": "条件状从", "concession": "让步状从", "purpose": "目的状从", "result": "结果状从", "manner": "方式状从", "comparison": "比较状从"}

var forms = map[string]string{"infinitive": "不定式", "gerund": "动名词", "present-participle": "现在分词", "past-participle": "过去分词"}

var senses = map[string]string{"time": "时间", "place": "地点", "cause": "原因", "condition": "条件", "concession": "让步", "purpose": "目的", "result": "结果", "manner": "方式", "comparison": "比较"}

var obstacles = map[string]string{"inversion": "倒装", "fronting": "前置", "ellipsis": "省略", "passive": "被动", "subjunctive": "虚拟", "parenthesis": "插入", "dummy-it": "形式主语", "postponed-subject": "真主语", "cleft": "强调句", "comparison": "比较", "negation": "否定", "split": "拆分", "idiom": "习语"}

// Label names the span in Chinese: its role, or the kind of clause it is.
func (a Annotation) Label() string {
	if a.Clause() {
		name := clauses[a.Type]
		if a.Type == "adverbial" && adverbialClauses[a.Sense] != "" {
			name = adverbialClauses[a.Sense]
		}
		if name == "" {
			name = "从句"
		}
		return name
	}
	label := roles[a.Type]
	if f := forms[a.Form]; f != "" {
		label += " · " + f
	}
	if s := senses[a.Sense]; s != "" {
		label += " · " + s
	}
	return label
}

// Difficulty names what makes the span hard, or "".
func (a Annotation) Difficulty() string { return obstacles[a.Obstacle] }

// FormLabel names a non-finite form in Chinese, or "".
func FormLabel(form string) string { return forms[form] }

// SenseLabel names the meaning of an adverbial in Chinese, or "".
func SenseLabel(sense string) string { return senses[sense] }
