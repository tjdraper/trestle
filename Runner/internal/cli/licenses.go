package cli

import "github.com/tjdraper/trestle/Runner/internal/licenses"

func runLicenses(inv *invocation, args []string) error {
	if _, err := inv.parse(inv.flags(false), args, 0, 0); err != nil {
		return err
	}
	inv.printf("%s", licenses.Notices)
	return nil
}
