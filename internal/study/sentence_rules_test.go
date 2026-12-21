package study

import "testing"

func TestHasReliablePunctuation(t *testing.T) {
	cases := []struct {
		name string
		segs []Segment
		want bool
	}{
		{
			name: "well punctuated non-BBC captions",
			segs: []Segment{
				{Text: "Today we are talking about"},
				{Text: "how English speakers connect,"},
				{Text: "and pause between clauses."},
				{Text: "When you listen closely,"},
				{Text: "the rhythm becomes very clear."},
			},
			want: true,
		},
		{
			name: "unpunctuated auto captions",
			segs: []Segment{
				{Text: "we work the streets are covered"},
				{Text: "in Christmas lights so that does"},
				{Text: "help but also we're practicing Christmas"},
				{Text: "music in choir as well so"},
				{Text: "we have a Christmas concert and"},
				{Text: "also we do some Christmas caroling"},
			},
			want: false,
		},
		{
			name: "too few cues stays conservative",
			segs: []Segment{
				{Text: "We need to"},
				{Text: "finish this sentence."},
				{Text: "Another sentence stays separate."},
			},
			want: false,
		},
		{
			name: "non-latin text rejected",
			segs: []Segment{
				{Text: "今天我们聊一聊"},
				{Text: "英语断句的规则。"},
				{Text: "标点非常重要，"},
				{Text: "没有标点就很难分。"},
			},
			want: false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := HasReliablePunctuation(tc.segs); got != tc.want {
				t.Fatalf("HasReliablePunctuation() = %v, want %v", got, tc.want)
			}
		})
	}
}
