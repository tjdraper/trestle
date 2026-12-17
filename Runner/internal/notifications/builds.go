package notifications

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/tjdraper/trestle/Runner/internal/store"
)

// buildCheckEvery is how often the runner looks for builds about to expire, besides whenever a
// device reports its build.
const buildCheckEvery = time.Hour

// warningDays is which warning a build gets with left before it expires: 14 or 3 days before, or
// none. A build first reported with under 3 days left gets only the last one.
func warningDays(left time.Duration) int {
	switch {
	case left <= 0:
		return 0
	case left <= 3*24*time.Hour:
		return 3
	case left <= 14*24*time.Hour:
		return 14
	}
	return 0
}

// WatchBuilds warns devices before an app build they run expires, while enabled says to, until
// the notifier's context is cancelled.
func (n *Notifier) WatchBuilds(enabled func() bool) {
	n.wg.Go(func() {
		tick := time.NewTicker(buildCheckEvery)
		defer tick.Stop()
		for {
			if enabled() {
				n.checkBuilds(n.ctx)
			}
			select {
			case <-n.ctx.Done():
				return
			case <-tick.C:
			case <-n.buildsChanged:
			}
		}
	})
}

// BuildsChanged has the runner look again for builds about to expire, such as when a device
// reports a new one or the warnings are turned on.
func (n *Notifier) BuildsChanged() {
	select {
	case n.buildsChanged <- struct{}{}:
	default:
	}
}

func (n *Notifier) checkBuilds(ctx context.Context) {
	// A build nobody runs anymore needs no warning, and one that comes back is warned about again.
	if err := n.store.ForgetBuildWarnings(ctx); err != nil {
		n.log.Error("couldn't forget old builds' warnings", "error", err)
		return
	}
	builds, err := n.store.ExpiringBuilds(ctx)
	if err != nil {
		n.log.Error("couldn't list expiring builds", "error", err)
		return
	}
	now := n.now()
	for _, b := range builds {
		left := b.ExpiresAt.Sub(now)
		days := warningDays(left)
		if days == 0 {
			continue
		}
		if warned, err := n.store.BuildWarned(ctx, b.Version, b.Build, days); err != nil || warned {
			if err != nil {
				n.log.Error("couldn't read a build's warnings", "error", err)
			}
			continue
		}
		n.warn(ctx, b, days, left)
	}
}

func (n *Notifier) warn(ctx context.Context, b store.ExpiringBuild, days int, left time.Duration) {
	devices, err := n.store.PushDevices(ctx)
	if err != nil {
		n.log.Error("couldn't list the devices to warn", "error", err)
		return
	}
	var wanting []store.PushDevice
	for _, d := range devices {
		if d.Choices.BuildExpiry {
			wanting = append(wanting, d)
		}
	}
	if len(wanting) == 0 {
		return
	}
	key, err := n.currentKey()
	if err != nil {
		n.log.Error("couldn't read the push key", "error", err)
		return
	}
	if key == nil {
		n.log.Info("didn't warn of a build's expiry, since the runner has no push key", "days", days, "devices", len(wanting))
		return
	}
	// Recording it first means a restart, or a check running alongside, can't send it twice.
	first, err := n.store.WarnBuild(ctx, b.Version, b.Build, days)
	if err != nil {
		n.log.Error("couldn't record a build's warning", "error", err)
		return
	}
	if !first {
		return
	}
	n.log.Info("warning of a build's expiry", "days", days, "devices", len(wanting))
	title := "Trestle expires " + inDays(left)
	for _, d := range wanting {
		ownBuild := d.App != nil && d.App.Version == b.Version && d.App.Build == b.Build
		about := map[string]string{}
		var body string
		if ownBuild {
			about["build"] = b.Build
			body = fmt.Sprintf("This TestFlight build, %s (%s), stops opening then. Install a newer one from TestFlight.", b.Version, b.Build)
		} else {
			body = fmt.Sprintf("The TestFlight build on %s, %s (%s), stops opening then. Install a newer one from TestFlight there.",
				names(b.Devices), b.Version, b.Build)
		}
		n.wg.Go(func() {
			started := time.Now()
			err := n.apple.send(n.ctx, key, d.Push, collapseID("build\n"+b.Version+"\n"+b.Build), n.payload(d.DeviceID, "buildExpiry", title, body, about), true)
			n.sent(d, "buildExpiry", err, time.Since(started))
		})
	}
}

// inDays says how long is left, in whole days rounded up, since a build with 13 and a half days
// left still opens on the 14th day.
func inDays(left time.Duration) string {
	days := int(math.Ceil(left.Hours() / 24))
	if days == 1 {
		return "in 1 day"
	}
	return fmt.Sprintf("in %d days", days)
}

// names lists the devices' names, as "A", "A and B", or "A, B, and C".
func names(devices []store.Device) string {
	list := make([]string, len(devices))
	for i, d := range devices {
		list[i] = d.Name
	}
	switch len(list) {
	case 1:
		return list[0]
	case 2:
		return list[0] + " and " + list[1]
	}
	return strings.Join(list[:len(list)-1], ", ") + ", and " + list[len(list)-1]
}
