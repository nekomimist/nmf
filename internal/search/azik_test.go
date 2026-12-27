package search

import (
	"strings"
	"testing"

	"github.com/koron/gomigemo/conv"
)

func TestAZIKConversion(t *testing.T) {
	table := compileAZIKTable(azikRules())
	c := conv.New()
	if _, err := c.Load(strings.NewReader(table.text), "azik"); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct{ input, want string }{
		{"kzji", "かんじ"}, {"nihlgo", "にほんご"}, {"nihoqgo", "にほんご"},
		{"nihonngo", "にほんご"}, {"nihongo", "にほにょ"}, {"ngznyz", "にゃんにゃん"},
		{"kgpkyp", "きょうきょう"}, {"kk", "きん"},
		{"xaca", "しゃちゃ"}, {"shch", "すうちゅう"}, {"ga;kp", "がっこう"},
		{"ko:hi:", "こーひー"}, {"ko'hi'", "こーひー"}, {"xxa", "ぁ"},
		{"xxixxuxxexxo", "ぃぅぇぉ"}, {"xyaxyuxyo", "ゃゅょ"},
		{"xki", "しんい"}, {"xka", "か"}, {"xkbuq", "しんぶん"},
		{"xk", "しん"}, {"xk漢字", "しん漢字"},
		{"xwa", "ゎ"}, {"xtu", "っ"}, {"xtsu", "っ"}, {"xtseki", "しゅつせき"},
		{"dy:", "でぃー"}, {"dya", "ぢゃ"}, {"tgi", "てぃ"},
		{"gamma", "がんま"}, {"xxxk", "っ↑"},
		{"ryk", "りょく"}, {"mnds", "ものです"},
		{"xxhxxjxxkxxl", "←↓↑→"}, {"x;", ";"},
	} {
		got, err := c.Convert(table.prepare(tt.input))
		if err != nil || got != tt.want {
			t.Errorf("Convert(%q) = %q, %v, want %q", tt.input, got, err, tt.want)
		}
	}
}

func TestAZIKRules(t *testing.T) {
	rules := azikRules()
	table := compileAZIKTable(rules)
	c := conv.New()
	if _, err := c.Load(strings.NewReader(table.text), "azik"); err != nil {
		t.Fatal(err)
	}
	for key, rule := range rules {
		want, remain, pending := strings.Cut(rule, "\t")
		if want == "" || strings.Contains(want, "-") {
			t.Errorf("invalid AZIK output %q for %q", want, key)
		}
		if pending {
			if len(remain) >= len(key) || !strings.HasSuffix(key, remain) {
				t.Errorf("invalid remaining input %q for %q", remain, key)
			}
			continue
		}
		found := false
		for output := range c.Inflate(table.prepare(key)) {
			if output == want {
				found = true
			}
		}
		if !found {
			t.Errorf("unreachable AZIK rule %q -> %q", key, want)
		}
	}
}

func TestAZIKMatcher(t *testing.T) {
	p := NewAZIKProvider(nil)
	for _, tt := range []struct{ query, candidate string }{
		{"kzji", "漢字.txt"},
		{"kzj", "漢字.txt"},
		{"kg", "京都"},
		{"ng", "にゃん"},
		{"xk", "新聞"},
		{"xx", "ぁ"},
		{"xxa", "ァ"},
		{"ga;kp", "学校"},
		{"ko:hi:", "コーヒー"},
		{"kA", "ヵ"}, {"kE", "ヶ"}, {"wA", "ゎ"},
		{"skA", "しんあ"},
		{"SkA", "しんあ"},
		{"KzjiNihlgo", "漢字日本語.txt"},
		{"XKBJ", "新聞"},
		{"KzjiBba", "漢字っば"},
		{"KzjiMma", "漢字んま"},
		{"XkBj", "しんぶん"},
		{"kzji   TMP", "/tmp/漢字.txt"},
		{"kzji", "my-KZJI.txt"},
		{"C:", "c:/files"},
		{";;", "*.go ;; code"},
	} {
		if !p.Build(tt.query).Match(tt.candidate) {
			t.Errorf("AZIK query %q did not match %q", tt.query, tt.candidate)
		}
	}
	if p.Build("kzji tmp").Match("/work/漢字.txt") {
		t.Error("AZIK matcher ignored a required token")
	}
	if p.Build("xk").Match("漢字") || p.Build("ng").Match("ん") {
		t.Error("AZIK matched a different reading of an overlapping key")
	}
}

func TestRomajiTablesStayIndependent(t *testing.T) {
	standard, azik := NewProvider(nil), NewAZIKProvider(nil)
	for _, tt := range []struct{ query, standard, azik string }{
		{"xa", "ぁ", "しゃ"},
		{"ca", "か", "ちゃ"},
		{"nihongo", "日本語", "にほにょ"},
	} {
		s, a := standard.Build(tt.query), azik.Build(tt.query)
		if !s.Match(tt.standard) || s.Match(tt.azik) {
			t.Errorf("standard query %q should only match %q", tt.query, tt.standard)
		}
		if !a.Match(tt.azik) || a.Match(tt.standard) {
			t.Errorf("AZIK query %q should only match %q", tt.query, tt.azik)
		}
	}
}
