package pairing

import (
	"context"
	"errors"
)

// AskPerson refuses on Linux until C1 settles how the runner asks for the account password
// (§17 of the plan), so a pairing window there opens only from a paired device's presence key.
func AskPerson(_ context.Context, _ string) error {
	return errors.Join(ErrNobodyConfirmed, errors.New("pairing: asking the person at a Linux computer isn't built yet"))
}
