package model

import "time"

// Validity classifies whether a telemetry value is genuinely measured,
// unavailable, stale, unsupported by the host/adapter, unbound to any target,
// or explicitly simulated in demo mode.
type Validity string

const (
	ValidityOK          Validity = "ok"
	ValidityMissing     Validity = "missing"
	ValidityStale       Validity = "stale"
	ValidityUnsupported Validity = "unsupported"
	ValidityUnbound     Validity = "unbound"
	ValiditySimulated   Validity = "simulated"
)

// Metric wraps every telemetry field with its provenance, timestamp, unit, and validity.
// Missing/unsupported/unbound metrics keep Value as nil so clients never confuse them with 0.
type Metric[T any] struct {
	Value       *T        `json:"value"`
	Unit        string    `json:"unit,omitempty"`
	Source      string    `json:"source"`
	CollectedAt time.Time `json:"collected_at"`
	Validity    Validity  `json:"validity"`
	Note        string    `json:"note,omitempty"`
}

func OK[T any](v T, unit, source string, at time.Time) Metric[T] {
	return Metric[T]{
		Value:       &v,
		Unit:        unit,
		Source:      source,
		CollectedAt: at.UTC(),
		Validity:    ValidityOK,
	}
}

func Simulated[T any](v T, unit, source string, at time.Time) Metric[T] {
	return Metric[T]{
		Value:       &v,
		Unit:        unit,
		Source:      source,
		CollectedAt: at.UTC(),
		Validity:    ValiditySimulated,
		Note:        "simulated demo data",
	}
}

func Missing[T any](unit, source, note string, at time.Time) Metric[T] {
	return Metric[T]{
		Value:       nil,
		Unit:        unit,
		Source:      source,
		CollectedAt: at.UTC(),
		Validity:    ValidityMissing,
		Note:        note,
	}
}

func Stale[T any](v T, unit, source, note string, at time.Time) Metric[T] {
	return Metric[T]{
		Value:       &v,
		Unit:        unit,
		Source:      source,
		CollectedAt: at.UTC(),
		Validity:    ValidityStale,
		Note:        note,
	}
}

func Unsupported[T any](unit, source, note string, at time.Time) Metric[T] {
	return Metric[T]{
		Value:       nil,
		Unit:        unit,
		Source:      source,
		CollectedAt: at.UTC(),
		Validity:    ValidityUnsupported,
		Note:        note,
	}
}

func Unbound[T any](unit, source, note string, at time.Time) Metric[T] {
	return Metric[T]{
		Value:       nil,
		Unit:        unit,
		Source:      source,
		CollectedAt: at.UTC(),
		Validity:    ValidityUnbound,
		Note:        note,
	}
}
