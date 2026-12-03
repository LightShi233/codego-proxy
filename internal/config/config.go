package config

const (
	DefaultHost = "127.0.0.1"
	DefaultPort = 32130

	// LegacyDefaultPort was the port before 0.1.1. Old config files still carry
	// it; LoadStore migrates them when the port is occupied.
	LegacyDefaultPort = 32126
)
