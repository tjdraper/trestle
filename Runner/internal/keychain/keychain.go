// Package keychain keeps secrets as generic password items in the Mac's login Keychain, where the
// runner's identity key and the CLI's device keys live (§8 of the plan). It has nothing on Linux,
// where those keys are 0600 files.
package keychain
