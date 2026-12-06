package kws

import (
	"encoding/json"
	"math"
	"math/rand/v2"
	"testing"
)

// Sensitivity must keep working above p = 0.99: the old probability
// threshold was capped there, so "less often" stopped doing anything.
func TestThresholdLogit(t *testing.T) {
	base := ThresholdLogit(0.99, 0)
	if math.Abs(float64(base)-4.595) > 0.01 {
		t.Fatalf("logit(0.99) = %.3f", base)
	}
	if s := ThresholdLogit(0.99, 0.2); s-base < 1.99 {
		t.Fatalf("stricter offset moved the threshold by %.2f, want 2", s-base)
	}
	if s := ThresholdLogit(0.99, -0.3); base-s < 2.99 {
		t.Fatalf("looser offset moved the threshold by %.2f, want 3", base-s)
	}
	if s := ThresholdLogit(0.5, -1); s != minLogit {
		t.Fatalf("not clamped below: %.2f", s)
	}
	if s := ThresholdLogit(0.9999, 1); s != maxLogit {
		t.Fatalf("not clamped above: %.2f", s)
	}
	if z := Logit(Sigmoid(9)); math.Abs(float64(z)-9) > 0.01 {
		t.Fatalf("logit(sigmoid(9)) = %.3f", z)
	}
}

// The model score is the mean logit of its heads, and a model saved
// without extra heads (older stations) still loads and scores as before.
func TestModelEnsemble(t *testing.T) {
	rng := rand.New(rand.NewPCG(5, 6))
	a, b := newHead(rng), newHead(rng)
	x := make([]float32, Ctx*EmbDim)
	for i := range x {
		x[i] = float32(rng.NormFloat64())
	}
	old := &Model{Name: "w", Threshold: 0.97, Head: a}
	raw, _ := json.Marshal(old)
	m, err := ReadModel(raw)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := m.Logit(x), a.Logit(x); math.Abs(float64(got-want)) > 1e-4 {
		t.Fatalf("single-head logit %.4f, want %.4f", got, want)
	}
	if p, z := a.Score(x), a.Logit(x); math.Abs(float64(p-Sigmoid(z))) > 1e-6 {
		t.Fatalf("Score %.6f != sigmoid(Logit) %.6f", p, Sigmoid(z))
	}

	raw, _ = json.Marshal(&Model{Name: "w", Threshold: 0.99, Head: a, Extra: []*Head{b}})
	if m, err = ReadModel(raw); err != nil {
		t.Fatal(err)
	}
	want := (a.Logit(x) + b.Logit(x)) / 2
	if got := m.Logit(x); math.Abs(float64(got-want)) > 1e-4 {
		t.Fatalf("ensemble logit %.4f, want %.4f", got, want)
	}

	raw = []byte(`{"name":"w","head":` + string(mustJSON(a)) + `,"extra_heads":[null]}`)
	if _, err := ReadModel(raw); err == nil {
		t.Fatal("a model with an empty extra head loaded")
	}
}

func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}
