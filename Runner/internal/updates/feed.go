// Package updates replaces a copy of trestle installed from the runner's tarball with the newest
// release in its feed, checked against the update key (`trestle update`, G6 of the plan).
package updates

import (
	"encoding/xml"
	"fmt"
	"runtime"
	"strconv"
	"strings"
)

// Item is one release in the feed, with the download for one architecture.
type Item struct {
	Version   string
	URL       string
	Length    int64
	Signature string
}

// The feed is in Sparkle's format, as the Mac's is. Each item has one enclosure per architecture,
// told apart by sparkle:os ("linux-x86_64", "linux-aarch64"), as the Linux app's feed is.
type rss struct {
	Items []struct {
		Version    string `xml:"http://www.andymatuschak.org/xml-namespaces/sparkle version"`
		Enclosures []struct {
			URL       string `xml:"url,attr"`
			Length    int64  `xml:"length,attr"`
			OS        string `xml:"http://www.andymatuschak.org/xml-namespaces/sparkle os,attr"`
			Signature string `xml:"http://www.andymatuschak.org/xml-namespaces/sparkle edSignature,attr"`
		} `xml:"enclosure"`
	} `xml:"channel>item"`
}

// ParseFeed reads the items with a download for arch, such as x86_64.
func ParseFeed(data []byte, arch string) ([]Item, error) {
	var feed rss
	if err := xml.Unmarshal(data, &feed); err != nil {
		return nil, fmt.Errorf("reading the update feed: %w", err)
	}
	var items []Item
	for _, item := range feed.Items {
		for _, enclosure := range item.Enclosures {
			if enclosure.OS != "linux-"+arch || item.Version == "" || enclosure.URL == "" {
				continue
			}
			items = append(items, Item{
				Version:   item.Version,
				URL:       enclosure.URL,
				Length:    enclosure.Length,
				Signature: enclosure.Signature,
			})
		}
	}
	return items, nil
}

// Newest is the newest item past current, if there is one.
func Newest(items []Item, current string) (Item, bool) {
	var newest Item
	found := false
	for _, item := range items {
		if CompareVersions(item.Version, current) > 0 && (!found || CompareVersions(item.Version, newest.Version) > 0) {
			newest, found = item, true
		}
	}
	return newest, found
}

// CompareVersions compares versions such as 2026.1 and 2026.1.2 number by number, as Sparkle does
// for the versions the release scripts make: below zero when left is older, above when newer. A
// version that runs on past an equal start is the newer.
func CompareVersions(left, right string) int {
	l, r := strings.Split(left, "."), strings.Split(right, ".")
	for i := range max(len(l), len(r)) {
		if i >= len(l) {
			return -1
		}
		if i >= len(r) {
			return 1
		}
		a, errA := strconv.Atoi(l[i])
		b, errB := strconv.Atoi(r[i])
		if errA != nil || errB != nil {
			if c := strings.Compare(l[i], r[i]); c != 0 {
				return c
			}
			continue
		}
		if a != b {
			return a - b
		}
	}
	return 0
}

// IsReleaseVersion is whether version is one the release scripts make, rather than a build from a
// working tree such as "dev" or a git description, which never updates itself.
func IsReleaseVersion(version string) bool {
	parts := strings.Split(version, ".")
	if len(parts) < 2 || len(parts) > 3 {
		return false
	}
	for _, part := range parts {
		if _, err := strconv.Atoi(part); err != nil || part == "" {
			return false
		}
	}
	return true
}

// Architecture names this computer's architecture as the release names its downloads.
func Architecture() string {
	switch runtime.GOARCH {
	case "amd64":
		return "x86_64"
	case "arm64":
		return "aarch64"
	default:
		return runtime.GOARCH
	}
}
