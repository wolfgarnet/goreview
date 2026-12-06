package codeview

import (
	"unicode"
	"unicode/utf8"

	"github.com/wolfgarnet/goreview/diff"
	"github.com/wolfgarnet/goreview/review"
)

// ByteRange is bytes [Start, End) of a line.
type ByteRange struct {
	Start int
	End   int
}

const (
	// maximumWordTokens caps the tokens compared per line; longer lines,
	// such as minified code, get no word highlights.
	maximumWordTokens = 400
	// maximumChangedShare is the most of a line that may differ for its
	// words to be highlighted. Past it the lines are simply different, and
	// marking nearly everything would only be noise.
	maximumChangedShare = 0.75
	// wordBudget caps the token comparisons per file, so a huge rewrite
	// shows at once; lines past it get no word highlights.
	wordBudget = 20_000_000
)

// WordChanges finds the words that changed in each replaced line. Within
// each change, the k-th removed line pairs with the k-th added line, as the
// split layout shows them. The result holds, per line of the file, the byte
// ranges that are not in the other line of its pair; nil for lines with no
// pair, for pairs too different to be worth marking, and past wordBudget.
func WordChanges(lines []diff.Line, changes []review.Change) [][]ByteRange {
	result := make([][]ByteRange, len(lines))
	budget := wordBudget
	for _, change := range changes {
		var removed, added []int
		for index := change.First; index <= change.Last; index++ {
			if lines[index].Kind == diff.Removed {
				removed = append(removed, index)
			} else if lines[index].Kind == diff.Added {
				added = append(added, index)
			}
		}
		for pair := 0; pair < min(len(removed), len(added)); pair++ {
			oldRanges, newRanges, cost := wordDiff(lines[removed[pair]].Text, lines[added[pair]].Text, budget)
			budget -= cost
			if budget <= 0 {
				return result
			}
			result[removed[pair]] = oldRanges
			result[added[pair]] = newRanges
		}
	}
	return result
}

// wordDiff compares two lines token by token and returns the ranges of each
// that the other lacks, or nil for both when they differ too much. cost is
// the comparisons it took; with fewer than that left in budget it makes none
// and returns the cost alone.
func wordDiff(oldText string, newText string, budget int) ([]ByteRange, []ByteRange, int) {
	oldTokens, newTokens := tokenize(oldText), tokenize(newText)
	if len(oldTokens) > maximumWordTokens || len(newTokens) > maximumWordTokens {
		return nil, nil, 0
	}
	cost := len(oldTokens) * len(newTokens)
	if cost > budget {
		return nil, nil, cost
	}
	oldCommon, newCommon := commonTokens(oldText, oldTokens, newText, newTokens)
	oldRanges := changedRanges(oldTokens, oldCommon)
	newRanges := changedRanges(newTokens, newCommon)
	if tooDifferent(oldText, oldRanges) || tooDifferent(newText, newRanges) {
		return nil, nil, cost
	}
	return oldRanges, newRanges, cost
}

// tokenize cuts a line into words (letters, digits and underscores), runs of
// spaces, and single other characters, each as a byte range.
func tokenize(text string) []ByteRange {
	var tokens []ByteRange
	for offset := 0; offset < len(text); {
		character, size := utf8.DecodeRuneInString(text[offset:])
		end := offset + size
		switch {
		case isWordCharacter(character):
			for end < len(text) {
				next, nextSize := utf8.DecodeRuneInString(text[end:])
				if !isWordCharacter(next) {
					break
				}
				end += nextSize
			}
		case unicode.IsSpace(character):
			for end < len(text) {
				next, nextSize := utf8.DecodeRuneInString(text[end:])
				if !unicode.IsSpace(next) {
					break
				}
				end += nextSize
			}
		}
		tokens = append(tokens, ByteRange{Start: offset, End: end})
		offset = end
	}
	return tokens
}

func isWordCharacter(character rune) bool {
	return character == '_' || unicode.IsLetter(character) || unicode.IsDigit(character)
}

// commonTokens marks the tokens of each line that belong to a longest
// common subsequence of the two.
func commonTokens(oldText string, oldTokens []ByteRange, newText string, newTokens []ByteRange) ([]bool, []bool) {
	oldCount, newCount := len(oldTokens), len(newTokens)
	same := func(oldIndex int, newIndex int) bool {
		oldToken, newToken := oldTokens[oldIndex], newTokens[newIndex]
		return oldText[oldToken.Start:oldToken.End] == newText[newToken.Start:newToken.End]
	}
	// lengths[i][j] is the longest common subsequence of the tokens from i
	// and from j onwards.
	lengths := make([][]int, oldCount+1)
	for index := range lengths {
		lengths[index] = make([]int, newCount+1)
	}
	for oldIndex := oldCount - 1; oldIndex >= 0; oldIndex-- {
		for newIndex := newCount - 1; newIndex >= 0; newIndex-- {
			if same(oldIndex, newIndex) {
				lengths[oldIndex][newIndex] = lengths[oldIndex+1][newIndex+1] + 1
			} else {
				lengths[oldIndex][newIndex] = max(lengths[oldIndex+1][newIndex], lengths[oldIndex][newIndex+1])
			}
		}
	}
	oldCommon, newCommon := make([]bool, oldCount), make([]bool, newCount)
	for oldIndex, newIndex := 0, 0; oldIndex < oldCount && newIndex < newCount; {
		switch {
		case same(oldIndex, newIndex):
			oldCommon[oldIndex], newCommon[newIndex] = true, true
			oldIndex++
			newIndex++
		case lengths[oldIndex+1][newIndex] >= lengths[oldIndex][newIndex+1]:
			oldIndex++
		default:
			newIndex++
		}
	}
	return oldCommon, newCommon
}

// changedRanges joins runs of tokens outside the common subsequence into
// ranges.
func changedRanges(tokens []ByteRange, common []bool) []ByteRange {
	var ranges []ByteRange
	for index, token := range tokens {
		if common[index] {
			continue
		}
		if last := len(ranges) - 1; last >= 0 && ranges[last].End == token.Start {
			ranges[last].End = token.End
			continue
		}
		ranges = append(ranges, token)
	}
	return ranges
}

// tooDifferent reports whether ranges cover more of the line's non-space
// text than maximumChangedShare.
func tooDifferent(text string, ranges []ByteRange) bool {
	total, changed := 0, 0
	for _, character := range text {
		if !unicode.IsSpace(character) {
			total++
		}
	}
	for _, changedRange := range ranges {
		for _, character := range text[changedRange.Start:changedRange.End] {
			if !unicode.IsSpace(character) {
				changed++
			}
		}
	}
	return total > 0 && float64(changed) > maximumChangedShare*float64(total)
}
