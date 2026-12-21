package term

import "strings"

// CommandWord reads a literal command word, as used in Handline's launch lines
// and hooks. Compound commands and shell expansions are not command words.
func CommandWord(word string) (string, bool) {
	if len(word) >= 2 && word[0] == '\'' && word[len(word)-1] == '\'' {
		const escapedQuote = `'\''`
		const doubleQuotedQuote = `'"'"'`
		quoted := word[1 : len(word)-1]
		replacements := strings.NewReplacer(escapedQuote, "", doubleQuotedQuote, "")
		if strings.ContainsRune(replacements.Replace(quoted), '\'') {
			return "", false
		}
		return strings.NewReplacer(escapedQuote, "'", doubleQuotedQuote, "'").Replace(quoted), true
	}
	if word == "" {
		return "", false
	}
	for _, char := range word {
		letterOrDigit := char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' || char >= '0' && char <= '9'
		if !letterOrDigit && !strings.ContainsRune("_@%+=:,./-", char) {
			return "", false
		}
	}
	return word, true
}
