package kws

import "math"

// Scores are compared in logit space. A trained head is very confident:
// real words and its worst false alarms both land at 0.996..1.000, where a
// probability threshold (capped at 0.99) cannot tell them apart, while their
// logits still differ by several units (a word typically reaches 10..16).
const (
	// Ensemble is how many heads a word is trained with. Their mean logit
	// is much steadier than one head's: single heads trained on the same
	// takes differ several-fold in false alarms.
	Ensemble = 3
	// SensScale converts a sensitivity offset (the UI slider, -0.3..0.3)
	// into logit units.
	SensScale = 10
	minLogit  = -2.94 // logit(0.05)
	maxLogit  = 12
	// IdleLogit is the score shown before any audio: the empty meter.
	IdleLogit = -6
)

// Logit is the inverse of the sigmoid, clamped to finite values.
func Logit(p float32) float32 {
	q := min(max(float64(p), 1e-7), 1-1e-7)
	return float32(math.Log(q / (1 - q)))
}

// Sigmoid maps a logit to a probability.
func Sigmoid(z float32) float32 { return sigmoid(z) }

// ThresholdLogit is the logit a model with probability threshold thr must
// pass, shifted by off (positive = stricter, in slider units).
func ThresholdLogit(thr, off float32) float32 {
	return min(maxLogit, max(minLogit, Logit(thr)+SensScale*off))
}

// MeterPos places a logit on a 0..1 meter for the UI (-6 -> 0, 12 -> 1), so
// thresholds above 0.99 stay visible instead of sticking to the edge.
func MeterPos(z float32) float32 { return min(1, max(0, (z-IdleLogit)/(maxLogit-IdleLogit))) }
