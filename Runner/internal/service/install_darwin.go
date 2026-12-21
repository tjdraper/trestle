package service

import (
	"context"
	"errors"
)

// errAppRunsRunner refuses installing on the Mac, where the runner reaches the Keychain and is
// granted privacy approvals only as part of Trestle.app, which registers it with SMAppService.
var errAppRunsRunner = errors.New("on the Mac, Trestle.app runs the runner at login; open it instead")

// Install refuses on the Mac.
func Install(context.Context) error { return errAppRunsRunner }

// Uninstall refuses on the Mac.
func Uninstall(context.Context) error { return errAppRunsRunner }

// LoginProgram is empty on the Mac, where Trestle.app carries the runner and updates it.
func LoginProgram(context.Context) string { return "" }
