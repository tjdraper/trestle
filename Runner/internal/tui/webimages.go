package tui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// largestLoaded is the largest image that's loaded from the web or from a file, as in the apps.
const largestLoaded = 50 << 20

const fetchWithin = 2 * time.Minute

// imageAddress is a web image's address, or nil for one that can't be loaded.
func imageAddress(address string) *url.URL {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
		return nil
	}
	return u
}

// fetchImage loads an image from the web, only once a person has chosen to or trusts its host, since a
// request for an address from agent output could send data out (§10 of the plan).
func fetchImage(ctx context.Context, transport http.RoundTripper, address string) ([]byte, error) {
	u := imageAddress(address)
	if u == nil {
		return nil, errors.New("only HTTPS images can be loaded")
	}
	ctx, cancel := context.WithTimeout(ctx, fetchWithin)
	defer cancel()
	browser := http.Client{Transport: transport, CheckRedirect: func(next *http.Request, before []*http.Request) error {
		if next.URL.Scheme != "https" || !strings.EqualFold(next.URL.Host, u.Host) {
			return errors.New("the address leads to another host")
		}
		if len(before) >= 5 {
			return errors.New("the address leads around in circles")
		}
		return nil
	}}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, errors.New("only HTTPS images can be loaded")
	}
	request.Header.Set("Accept", "image/png, image/jpeg, image/gif, image/webp")
	answer, err := browser.Do(request) //nolint:gosec // G107: an address the person chose to load.
	if err != nil {
		var failed *url.Error
		if errors.As(err, &failed) {
			err = failed.Err
		}
		return nil, err
	}
	defer func() { _ = answer.Body.Close() }()
	if answer.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s answered “%s”", u.Hostname(), answer.Status)
	}
	data, err := io.ReadAll(io.LimitReader(answer.Body, largestLoaded+1))
	if err != nil {
		return nil, errors.New("the image stopped coming before its end")
	}
	if len(data) > largestLoaded {
		return nil, errTooLarge
	}
	return data, nil
}

var errTooLarge = errors.New("the image is larger than 50 MB")

// trustedImages are where images load from without asking each time, kept on this device.
type trustedImages struct {
	path  string
	Hosts []string `json:"hosts"`
	// Runners are runners' key hashes, with the names they had.
	Runners map[string]string `json:"runners"`
}

func readTrustedImages(path string) *trustedImages {
	t := &trustedImages{path: path}
	if data, err := os.ReadFile(path); err == nil { //nolint:gosec // G304: the TUI's own file.
		_ = json.Unmarshal(data, t)
	}
	if t.Runners == nil {
		t.Runners = map[string]string{}
	}
	return t
}

func (t *trustedImages) trustsHost(address string) bool {
	u := imageAddress(address)
	return u != nil && slices.Contains(t.Hosts, strings.ToLower(u.Hostname()))
}

func (t *trustedImages) trustHost(host string) error {
	if host = strings.ToLower(host); !slices.Contains(t.Hosts, host) {
		t.Hosts = append(t.Hosts, host)
	}
	return t.save()
}

func (t *trustedImages) forgetHost(host string) error {
	t.Hosts = slices.DeleteFunc(t.Hosts, func(h string) bool { return h == strings.ToLower(host) })
	return t.save()
}

func (t *trustedImages) trustRunner(keyHash, name string) error {
	t.Runners[keyHash] = name
	return t.save()
}

func (t *trustedImages) forgetRunner(keyHash string) error {
	delete(t.Runners, keyHash)
	return t.save()
}

func (t *trustedImages) save() error {
	if t.path == "" {
		return nil
	}
	data, err := json.MarshalIndent(t, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(t.path), 0o700); err != nil {
		return errors.New("the choice couldn’t be kept for next time")
	}
	next := t.path + ".new"
	if err := os.WriteFile(next, data, 0o600); err != nil {
		return errors.New("the choice couldn’t be kept for next time")
	}
	if err := os.Rename(next, t.path); err != nil {
		return errors.New("the choice couldn’t be kept for next time")
	}
	return nil
}
