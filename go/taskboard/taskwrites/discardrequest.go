package taskwrites

import (
	"database/sql"
	"errors"
	"fmt"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/protocol/rpc"
)

func confirmRequestWork(p map[string]any) (bool, error) {
	value, exists := p["confirm_request_work"]
	if !exists {
		return false, nil
	}
	confirmed, ok := value.(bool)
	if !ok {
		return false, rpc.BadParam("confirm_request_work is a boolean", "confirm_request_work")
	}
	return confirmed, nil
}

// expandDiscardRequests takes its snapshot inside the write transaction. Descendants
// go first so discarding the request does not move its still-open work elsewhere.
func expandDiscardRequests(tx *sql.Tx, selected []int64, by string, confirmed bool, reasons map[int64]string) ([]int64, error) {
	workByRequest := make(map[int64][]int64)
	inSelectedRequest := make(map[int64]bool)
	for _, id := range selected {
		isRequest, err := (db.Story{Q: tx}).IsRoot(id)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		if !isRequest {
			continue
		}
		work, err := requestWorkForDiscard(tx, id, by, confirmed)
		if err != nil {
			return nil, err
		}
		workByRequest[id] = work
		for _, child := range work {
			inSelectedRequest[child] = true
			if reason, ok := reasons[id]; ok {
				if _, hasReason := reasons[child]; !hasReason {
					reasons[child] = reason
				}
			}
		}
	}
	seen := make(map[int64]bool)
	var result []int64
	for _, id := range selected {
		if inSelectedRequest[id] {
			continue
		}
		for _, child := range workByRequest[id] {
			if !seen[child] {
				result = append(result, child)
				seen[child] = true
			}
		}
		if !seen[id] {
			result = append(result, id)
			seen[id] = true
		}
	}
	return result, nil
}

func requestWorkForDiscard(tx *sql.Tx, request int64, by string, confirmed bool) ([]int64, error) {
	work, err := (db.Story{Q: tx}).OpenWork(request)
	if err != nil {
		return nil, err
	}
	if len(work) > 0 && !actor.IsPerson(by) {
		return nil, refusal(fmt.Sprintf("request T%d has open work (%s) - deal with it first", request, taskList(work)))
	}
	if len(work) > 0 && !confirmed {
		return nil, refusal(fmt.Sprintf("request T%d has open work (%s) - confirm discarding the work too", request, taskList(work)))
	}
	return work, nil
}
