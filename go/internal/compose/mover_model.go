package compose

import (
	"errors"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/settingsreg"
)

var errModelNotWritten = errors.New("the model was not written")

func applyEndModel(q db.Q, home, agent, model, by string) ([]sessionstate.EndModelChange, string, error) {
	why := ""
	changes, err := team.ModelChanges(q, agent, func() (err error) {
		why, err = settingsreg.WriteField(team.NewRosterOn(q, home), q, agent, agent, "model", model, by, time.Now().Unix())
		if err == nil && why != "" {
			return errModelNotWritten
		}
		return err
	})
	if errors.Is(err, errModelNotWritten) {
		return nil, why, nil
	}
	return changes, "", err
}
