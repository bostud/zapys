package config

import "log/slog"

const masked = "***"

// Secret is a string whose value never appears in fmt, JSON or slog output.
type Secret string

// Reveal returns the underlying value; call it only where the value is used.
func (s Secret) Reveal() string { return string(s) }

func (s Secret) String() string               { return masked }
func (s Secret) GoString() string             { return masked }
func (s Secret) MarshalJSON() ([]byte, error) { return []byte(`"` + masked + `"`), nil }
func (s Secret) LogValue() slog.Value         { return slog.StringValue(masked) }
