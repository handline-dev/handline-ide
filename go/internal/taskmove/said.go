package taskmove

import (
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/taskboard/taskwrites"
)

// The words more than one step of a move fails with.
const (
	SaidNotEnded = "its session didn't end"
	SaidWorking  = "it is still working"
	saidUnknown  = "the move couldn't be finished"
)

func failure(said string, err error) error { return &taskwrites.MoveFailure{Said: said, Err: err} }

// said is what a failed move's action keeps for its person. An error that brings no words of its own, and is not a refusal
// written for a person, is only logged.
func said(err error) string {
	var failed *taskwrites.MoveFailure
	if errors.As(err, &failed) {
		return failed.Said
	}
	var refused *rpc.Error
	if errors.As(err, &refused) && (refused.Code == "refused" || refused.Code == "not_found") {
		// A sentence becomes a clause; a reason with no full stop may start with a device's name, and is kept as it is.
		if clause, sentence := strings.CutSuffix(refused.Message, "."); sentence {
			return lowerFirst(clause)
		}
		return refused.Message
	}
	return saidUnknown
}

func lowerFirst(s string) string {
	first, size := utf8.DecodeRuneInString(s)
	if size == 0 {
		return s
	}
	return string(unicode.ToLower(first)) + s[size:]
}
