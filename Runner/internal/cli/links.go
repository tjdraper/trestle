package cli

import (
	"encoding/base64"
	"net/url"
)

// sessionLink is the link that opens a session in the apps (spec §17), naming its runner by the key
// hash a connection reports in base64, or empty when the runner predates reporting one.
func sessionLink(keyHash, sessionID string) string {
	hash, err := base64.StdEncoding.DecodeString(keyHash)
	if err != nil || len(hash) != 32 {
		return ""
	}
	return "trestle://session/" + base64.RawURLEncoding.EncodeToString(hash) + "/" + url.PathEscape(sessionID)
}
