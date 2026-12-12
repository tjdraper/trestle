package pairing

import "errors"

// ErrNobodyConfirmed is returned when the person at the runner's computer didn't confirm.
var ErrNobodyConfirmed = errors.New("pairing: nobody confirmed at the runner's computer")
