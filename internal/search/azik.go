package search

import (
	"maps"
	"slices"
	"strings"

	"github.com/koron/gomigemo/embedict"
	"github.com/koron/gomigemo/migemo"
)

// NewAZIKProvider keeps the embedded dictionaries and replaces only the
// romaji converter. As with NewProvider, loading waits for the first query.
func NewAZIKProvider(debugPrint func(string, ...interface{})) *Provider {
	return newProvider(debugPrint, loadAZIKDict)
}

func loadAZIKDict() (migemo.Dict, error) {
	table := compileAZIKTable(azikRules())
	dict, err := migemo.LoadAssets(azikAssets{table.text})
	if err != nil {
		return nil, err
	}
	// Only DDSKK's shifted vowels take precedence over clause boundaries.
	// Resolve overlapping keys after MultiClauses splits and lowercases
	// each clause, so XKBJ and xkbj both use the xk (しん) rule.
	clauses := migemo.MultiClauses(azikDict{dict, table.prepare})
	return azikDict{clauses, table.shiftedVowels}, nil
}

type azikDict struct {
	migemo.Dict
	prepare func(string) string
}

func (d azikDict) Matcher(s string) (migemo.Matcher, error) {
	return d.Dict.Matcher(d.prepare(s))
}

type azikAssets struct{ table string }

func (a azikAssets) Get(name string, proc migemo.AssetProc) error {
	if name == "roma2hira.txt" {
		return proc(strings.NewReader(a.table))
	}
	f, err := embedict.DictFS.Open(name)
	if err != nil {
		return err
	}
	defer f.Close()
	return proc(f)
}

// Build the vowel, nasal and double-vowel combinations by row. The sets
// of enabled strokes and extra abbreviations follow DDSKK's skk-azik.el.
// https://github.com/skk-dev/ddskk/blob/master/skk-azik.el
func azikRules() map[string]string {
	const full = "znkjdlqhwp"
	const glide = "znjdlqhwp"
	rules := make(map[string]string)
	for _, row := range []struct{ prefix, vowels, extensions string }{
		{"", "あ い う え お", ""},
		{"k", "か き く け こ", full},
		{"s", "さ し す せ そ", full},
		{"t", "た ち つ て と", full},
		{"n", "な に ぬ ね の", "zkjdlqhwp"},
		{"h", "は ひ ふ へ ほ", full},
		{"m", "ま み む め も", "zkjdlqhwp"},
		{"y", "や ゐ ゆ いぇ よ", "znjlqhp"},
		{"r", "ら り る れ ろ", full},
		{"w", "わ うぃ う うぇ を", "znkdq"},
		{"g", "が ぎ ぐ げ ご", full},
		{"z", "ざ じ ず ぜ ぞ", full},
		{"d", "だ ぢ づ で ど", full},
		{"b", "ば び ぶ べ ぼ", full},
		{"p", "ぱ ぴ ぷ ぺ ぽ", full},
		{"c", "ちゃ ち ちゅ ちぇ ちょ", full},
		{"x", "しゃ し しゅ しぇ しょ", full},
		{"j", "じゃ じ じゅ じぇ じょ", full},
		{"f", "ふぁ ふぃ ふ ふぇ ふぉ", "znkjdlqhw"},
		{"v", "ヴぁ ヴぃ ヴ ヴぇ ヴぉ", "znkdlqw"},
		{"ky", "きゃ きぃ きゅ きぇ きょ", glide},
		{"kg", "きゃ - きゅ きぇ きょ", "zndlqhwp"},
		{"sy", "しゃ しぃ しゅ しぇ しょ", "zjdlqhwp"},
		{"ty", "ちゃ ちぃ ちゅ ちぇ ちょ", glide},
		{"cy", "ちゃ ちぃ ちゅ ちぇ ちょ", ""},
		{"ny", "にゃ にぃ にゅ にぇ にょ", glide},
		{"ng", "にゃ - にゅ にぇ にょ", glide},
		{"hy", "ひゃ ひぃ ひゅ ひぇ ひょ", "zdlqhwp"},
		{"hg", "ひゃ - ひゅ ひぇ ひょ", glide},
		{"my", "みゃ みぃ みゅ みぇ みょ", glide},
		{"mg", "みゃ - みゅ みぇ みょ", glide},
		{"ry", "りゃ りぃ りゅ りぇ りょ", glide},
		{"gy", "ぎゃ ぎぃ ぎゅ ぎぇ ぎょ", glide},
		{"zy", "じゃ じぃ じゅ じぇ じょ", glide},
		{"jy", "じゃ じぃ じゅ じぇ じょ", ""},
		{"dy", "ぢゃ ぢぃ ぢゅ ぢぇ ぢょ", ""},
		{"by", "びゃ びぃ びゅ びぇ びょ", glide},
		{"py", "ぴゃ ぴぃ ぴゅ ぴぇ ぴょ", glide},
		{"pg", "ぴゃ - ぴゅ ぴぇ ぴょ", glide},
		{"fy", "ふゃ ふぃ ふゅ ふぇ ふょ", ""},
		{"vy", "ヴゃ - ヴゅ ヴぇ ヴょ", ""},
		{"wh", "うぁ うぃ う うぇ うぉ", ""},
		{"ts", "つぁ つぃ つ つぇ つぉ", ""},
		{"xx", "ぁ ぃ ぅ ぇ ぉ", ""},
	} {
		kana := strings.Fields(row.vowels)
		for i, key := range "aiueo" {
			if kana[i] != "-" {
				rules[row.prefix+string(key)] = kana[i]
			}
		}
		extensions := map[rune]string{
			'z': kana[0] + "ん", 'n': kana[0] + "ん", 'k': kana[1] + "ん",
			'j': kana[2] + "ん", 'd': kana[3] + "ん", 'l': kana[4] + "ん",
			'q': kana[0] + "い", 'h': kana[2] + "う", 'w': kana[3] + "い", 'p': kana[4] + "う",
		}
		for _, key := range row.extensions {
			rules[row.prefix+string(key)] = extensions[key]
		}
	}

	for key, kana := range map[string]string{
		"q": "ん", "n": "ん", "nn": "ん", "n'": "ん", ";": "っ", "-": "ー", ":": "ー", "'": "ー",
		"x;": ";", "x'": "'", "xya": "ゃ", "xyu": "ゅ", "xyo": "ょ",
		"xka": "か", "xke": "け", "xwa": "ゎ", "xwi": "ゐ", "xwe": "ゑ", "xtu": "っ", "xtsu": "っ",
		"xxh": "←", "xxj": "↓", "xxk": "↑", "xxl": "→", "y<": "←", "y>": "→", "y^": "↑",
		"br": "ばら", "bt": "びと", "bx": "べい",
		"cc": "ちゃ", "cf": "ちぇ", "cv": "ちゃい", "cx": "ちぇい",
		"dch": "でゅー", "dci": "でぃ", "dck": "でぃん", "dcp": "どぅー", "dcu": "でゅ",
		"df": "で", "dg": "だが", "dm": "でも", "dr": "である", "ds": "です", "dt": "だち", "dv": "でん", "dy": "でぃ",
		"fm": "ふむ", "fp": "ふぉー", "fr": "ふる", "fs": "ふぁい",
		"gr": "がら", "gt": "ごと", "hf": "ふ", "ht": "ひと", "jf": "じゅ", "jv": "じゅう",
		"kf": "き", "km": "かも", "kr": "から", "kt": "こと", "kv": "きん",
		"mf": "む", "mn": "もの", "mr": "まる", "ms": "ます", "mt": "また", "mv": "むん",
		"nb": "ねば", "nf": "ぬ", "nr": "なる", "nt": "にち", "nv": "ぬん",
		"pf": "ぽん", "pv": "ぽう", "rr": "られ", "ryk": "りょく",
		"sf": "さい", "sm": "しも", "sr": "する", "ss": "せい", "st": "した", "sv": "さい",
		"tb": "たび", "tm": "ため", "tr": "たら", "tt": "たち",
		"tgh": "てゅー", "tgi": "てぃ", "tgk": "てぃん", "tgp": "とぅー", "tgu": "てゅ",
		"vp": "ヴぉー", "wf": "わい", "wl": "うぉん", "wp": "うぉー", "wr": "われ", "wso": "うぉ", "wt": "わた",
		"xc": "しゃ", "xf": "しぇい", "xt": "しゅつ", "xv": "しゃい", "yf": "ゆ", "yr": "よる", "yv": "ゆう",
		"zc": "ざ", "zf": "ぜ", "zr": "ざる", "zv": "ざい", "zx": "ぜい",
	} {
		rules[key] = kana
	}

	for _, c := range "bfgvwxy" {
		key := string(c)
		rules[key+key] = "っ\t" + key
	}
	rules["mm"] = "ん\tm"
	return rules
}

type azikTable struct {
	text     string
	rules    map[string]string
	prefixes map[string]bool
}

// DDSKK waits for a longer rule, but gomigemo commits the first matching
// prefix. Give ambiguous keys a terminator so xk (しん) and xka (か) can
// coexist. A space cannot occur inside a token passed to the dictionary.
func compileAZIKTable(rules map[string]string) azikTable {
	prefixes := make(map[string]bool)
	for key := range rules {
		for i := 1; i < len(key); i++ {
			prefixes[key[:i]] = true
		}
	}
	var table strings.Builder
	for _, key := range slices.Sorted(maps.Keys(rules)) {
		table.WriteString(key)
		if prefixes[key] {
			table.WriteByte(' ')
		}
		table.WriteString("\t" + rules[key] + "\n")
	}
	return azikTable{table.String(), rules, prefixes}
}

// Recognize shifted vowels only at syllable boundaries. In skA, for
// example, sk already consumed the k and A starts the next clause.
func (t azikTable) shiftedVowels(s string) string {
	if !strings.Contains(s, "kA") && !strings.Contains(s, "kE") && !strings.Contains(s, "wA") {
		return s
	}
	shifted := map[string]string{"kA": "ヵ", "kE": "ヶ", "wA": "ゎ"}
	var out strings.Builder
	for len(s) >= 2 {
		if kana := shifted[s[:2]]; kana != "" {
			out.WriteString(kana)
			s = s[2:]
			continue
		}
		key := t.longestPrefix(s)
		_, remain, _ := strings.Cut(t.rules[key], "\t")
		n := len(key) - len(remain)
		out.WriteString(s[:n])
		s = s[n:]
	}
	out.WriteString(s)
	return out.String()
}

// Resolve overlaps within one clause, leaving incomplete strokes for
// gomigemo's prefix expansion.
func (t azikTable) prepare(s string) string {
	var out strings.Builder
	out.Grow(len(s))
	for len(s) > 0 {
		key := t.longestPrefix(s)
		if len(key) == len(s) && (t.rules[key] == "" || key == "n" || key == "xx") {
			// ng and xx, for example, should still predict ngz and xxa.
			out.WriteString(s)
			break
		}
		// If xts is followed by e instead of u, retry as xt + se.
		for len(key) > 1 && t.rules[key] == "" {
			key = key[:len(key)-1]
		}
		// Doubled consonants leave the second stroke for the next key.
		if emit, remain, ok := strings.Cut(t.rules[key], "\t"); ok {
			out.WriteString(emit)
			s = s[len(key)-len(remain):]
			continue
		}
		out.WriteString(s[:len(key)])
		if t.prefixes[key] && t.rules[key] != "" {
			out.WriteByte(' ')
		}
		s = s[len(key):]
	}
	return out.String()
}

func (t azikTable) longestPrefix(s string) string {
	key := s[:1]
	if key[0] >= 'A' && key[0] <= 'Z' {
		key = strings.ToLower(key)
	}
	for t.prefixes[key] && len(key) < len(s) {
		next := key + s[len(key):len(key)+1]
		if !t.prefixes[next] && t.rules[next] == "" {
			break
		}
		key = next
	}
	return key
}
