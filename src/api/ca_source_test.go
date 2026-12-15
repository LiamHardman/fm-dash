package main

import "testing"

func TestSaveCAReplacesTheEstimate(t *testing.T) {
	estimated := saveOnlyRow(t, nil, nil)
	if estimated.CA == 0 || estimated.CA == 152 {
		t.Fatalf("estimate should be a non-trivial value other than 152, got %d", estimated.CA)
	}
	withSave := saveOnlyRow(t, []string{"CA", "PA"}, []string{"152", "171"})
	if withSave.CA != 152 {
		t.Errorf("CA = %d, want the save's 152", withSave.CA)
	}

	// Recalculation (weights change, cache rebuild) re-runs enhancement; CA must stay SaveCA.
	EnhancePlayerWithCalculations(&withSave)
	if withSave.CA != 152 {
		t.Errorf("after recalculation CA = %d, want 152", withSave.CA)
	}

	// Without a PA, MBR never reads CA; the PA-based potential modifier is the only path.
	caOnly := saveOnlyRow(t, []string{"CA"}, []string{"152"})
	if caOnly.MBR != estimated.MBR || caOnly.Overall != estimated.Overall {
		t.Errorf("MBR/Overall changed with SaveCA alone: %d/%d vs %d/%d", caOnly.MBR, caOnly.Overall, estimated.MBR, estimated.Overall)
	}
	if withSave.Overall != estimated.Overall {
		t.Errorf("Overall changed with SaveCA/PA: %d vs %d", withSave.Overall, estimated.Overall)
	}
}

func TestScoutReportStarsUseSaveCA(t *testing.T) {
	best := saveOnlyRow(t, []string{"CA"}, []string{"180"})
	subject := saveOnlyRow(t, []string{"CA"}, []string{"90"})
	if stars := computeStars(subject.CA, []Player{best}); stars != 2.5 {
		t.Errorf("stars = %v, want 2.5 (90/180 of 5)", stars)
	}
}
