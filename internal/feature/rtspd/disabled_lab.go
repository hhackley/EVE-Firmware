//go:build eve_synthetic

// Package rtspd deliberately registers no server, settings, listeners or
// discovery endpoints in EVE. Native shared credentials do not authorize
// individual viewers. Do not re-enable via runtime configuration.
package rtspd
