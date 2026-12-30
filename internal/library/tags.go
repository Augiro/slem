package library

import (
	"strconv"
	"strings"
	"unicode"

	"github.com/Augiro/slem/internal/game"
)

// makeTags gives each track the words of its name that no other track has,
// as SLAM does. Words are compared ignoring case because console aliases do.
func makeTags(tracks []Track, g game.Game) {
	split := func(r rune) bool { return r == ' ' || r == '.' || r == '-' || r == '_' }
	owner := map[string]int{}
	count := map[string]int{}
	var order []string
	word := map[string]string{}
	for i, t := range tracks {
		for _, w := range strings.FieldsFunc(t.Name, split) {
			key := strings.ToLower(w)
			if !usableTag(w) || g.IsReserved(key) {
				continue
			}
			if count[key] == 0 {
				order = append(order, key)
				word[key], owner[key] = w, i
			}
			count[key]++
		}
	}
	for _, key := range order {
		if count[key] == 1 {
			i := owner[key]
			tracks[i].Tags = append(tracks[i].Tags, word[key])
		}
	}
}

// usableTag rejects words that cannot be typed as a console alias.
func usableTag(w string) bool {
	if len(w) >= 32 {
		return false
	}
	if _, err := strconv.ParseFloat(w, 64); err == nil {
		return false
	}
	return !strings.ContainsFunc(w, func(r rune) bool {
		return strings.ContainsRune(`"';{}()[]:/\+`, r) || !unicode.IsPrint(r)
	})
}
