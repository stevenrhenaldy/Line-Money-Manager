package bot

import (
	"strings"
)

// SplitCommand is a parsed "split a bill" message.
type SplitCommand struct {
	Total  float64
	Note   string
	People []string
}

var (
	splitVerbs = map[string]bool{
		"split": true, "!split": true, "/split": true, "splitbill": true, "patungan": true,
		"分帳": true, "分账": true, "拆帳": true, "平分": true,
	}
	// gluedSplitVerbs may be written against the next word, as in "分帳1200".
	gluedSplitVerbs = []string{"分帳", "分账", "拆帳", "平分"}

	// splitLinkWords come between what the bill was for and the people.
	splitLinkWords = map[string]bool{
		"with": true, "w/": true, "dengan": true, "bareng": true, "跟": true,
	}
	// splitVagueLinkWords also mean "and" ("Alex sama Budi"), so they only count as a link
	// after a clear note.
	splitVagueLinkWords = map[string]bool{"sama": true, "ama": true}

	// splitJoinWords join the last two names.
	splitJoinWords = map[string]bool{
		"and": true, "&": true, "+": true, "dan": true, "sama": true, "ama": true, "和": true, "與": true, "跟": true,
	}
	// splitSelfWords name the user, who always has a share.
	splitSelfWords = map[string]bool{"me": true, "i": true, "myself": true, "saya": true, "aku": true, "gue": true, "我": true}
)

const splitNameSeparators = ",，、;；"

// ParseSplitCommand reads a "split a bill" message such as:
//   - "split 1200 dinner Alex Budi" / "split dinner 1200 Alex, Budi"
//   - "split 1200 karaoke with Alex and Budi"
//   - "patungan 120rb makan dengan Alex Budi" / "分帳 1200 晚餐 小明 小華"
//
// isCategory tells whether a phrase names an expense category. Without a link word such as
// "with", it is the only way to tell what the bill was for from who shared it.
//
// isSplit is true for any split message with an amount. cmd is nil when the rest is unclear:
// money is involved, so the bot asks again instead of guessing.
func ParseSplitCommand(text string, isCategory func(phrase string) bool) (cmd *SplitCommand, isSplit bool) {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" || strings.ContainsAny(trimmed, "\r\n") {
		return nil, false
	}
	words, ok := cutSplitVerb(strings.Fields(trimmed))
	if !ok {
		return nil, false
	}

	words, tags := cutHashtags(words)
	amountAt := -1
	var total float64
	for i, w := range words {
		if amt, _, _, ok := parseAmountToken(w); ok {
			amountAt, total = i, amt
			break
		}
	}
	if amountAt < 0 {
		return nil, false
	}

	note, people := splitNoteAndPeople(words[:amountAt], words[amountAt+1:], isCategory)
	names, ok := parseSplitNames(people)
	if !ok {
		return nil, true
	}
	return &SplitCommand{
		Total:  total,
		Note:   strings.Join(append(append([]string{}, note...), tags...), " "),
		People: names,
	}, true
}

func cutSplitVerb(fields []string) ([]string, bool) {
	if len(fields) == 0 {
		return nil, false
	}
	first := strings.ToLower(fields[0])
	if splitVerbs[first] {
		rest := fields[1:]
		if len(rest) > 0 && strings.EqualFold(rest[0], "bill") {
			rest = rest[1:]
		}
		return rest, true
	}
	for _, verb := range gluedSplitVerbs {
		if rest, found := strings.CutPrefix(first, verb); found {
			return append([]string{rest}, fields[1:]...), true
		}
	}
	return nil, false
}

func cutHashtags(words []string) (rest, tags []string) {
	for _, w := range words {
		if strings.HasPrefix(w, "#") && len(w) > 1 {
			tags = append(tags, w)
		} else {
			rest = append(rest, w)
		}
	}
	return rest, tags
}

// splitNoteAndPeople decides which words are the note and which are the people. before and after
// are the words around the amount. It returns no people when that is unclear.
func splitNoteAndPeople(before, after []string, isCategory func(string) bool) (note, people []string) {
	if n, p, ok := cutAtLinkWord(after, before, isCategory); ok {
		return append(append([]string{}, before...), n...), p
	}
	if n, p, ok := cutAtLinkWord(before, nil, isCategory); ok {
		return append(n, after...), p
	}

	if len(before) > 0 && len(after) > 0 {
		switch {
		case isCategory(strings.Join(before, " ")):
			return before, after
		case isCategory(strings.Join(after, " ")):
			return after, before
		default:
			return nil, nil
		}
	}

	words := append(append([]string{}, before...), after...)
	for n := len(words) - 1; n >= 1; n-- {
		if isCategory(strings.Join(words[:n], " ")) {
			return words[:n], words[n:]
		}
	}
	return nil, nil
}

// cutAtLinkWord splits words at the first link word. noteStart is the part of the note that was
// written elsewhere in the message.
func cutAtLinkWord(words, noteStart []string, isCategory func(string) bool) (note, people []string, ok bool) {
	for i, w := range words {
		lower := strings.ToLower(w)
		// "跟小明" is written without a space.
		if name, found := strings.CutPrefix(w, "跟"); found && name != "" {
			return words[:i], append([]string{name}, words[i+1:]...), true
		}
		if splitLinkWords[lower] {
			return words[:i], words[i+1:], true
		}
		if splitVagueLinkWords[lower] {
			phrase := append(append([]string{}, noteStart...), words[:i]...)
			if len(phrase) <= 1 || isCategory(strings.Join(phrase, " ")) {
				return words[:i], words[i+1:], true
			}
			return nil, nil, false
		}
	}
	return nil, nil, false
}

// parseSplitNames reads the names. With commas a name can have spaces ("Alex Tan, Budi");
// without them every word is a name. It fails when no name is left, or on a number, which means
// unequal shares that the bot cannot split.
func parseSplitNames(words []string) ([]string, bool) {
	joined := strings.Join(words, " ")
	hasSeparator := strings.ContainsAny(joined, splitNameSeparators)
	for _, r := range splitNameSeparators {
		joined = strings.ReplaceAll(joined, string(r), " , ")
	}

	// Every place where a name ends becomes a "".
	var tokens []string
	for _, word := range strings.Fields(joined) {
		if word == "," || splitJoinWords[strings.ToLower(word)] {
			word = ""
		}
		tokens = append(tokens, word)
		if !hasSeparator {
			tokens = append(tokens, "")
		}
	}

	names := make([]string, 0, len(words))
	var current []string
	for _, token := range append(tokens, "") {
		if token != "" {
			if _, _, _, isAmount := parseAmountToken(token); isAmount {
				return nil, false
			}
			current = append(current, token)
			continue
		}
		name := strings.TrimPrefix(strings.Join(current, " "), "@")
		current = nil
		if name != "" && !splitSelfWords[strings.ToLower(name)] {
			names = append(names, name)
		}
	}
	return names, len(names) > 0
}
