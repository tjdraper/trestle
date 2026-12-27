// Package licenses holds the license notices of the software built into trestle, which has to go
// with every copy of it. Scripts/write-third-party-notices.py writes them.
package licenses

import _ "embed" // For the notices.

// Notices is every notice, as text.
//
//go:embed ThirdPartyNotices.txt
var Notices string
