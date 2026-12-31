package strength

import "testing"

func TestByProfile_ReadsTheCommittedFile(t *testing.T) {
	got, err := ByProfile()
	if err != nil {
		t.Fatal(err)
	}
	for profile, games := range got {
		for game, m := range games {
			if m.Low > m.Rating || m.Rating > m.High {
				t.Errorf("%s in %s: rating %v outside its interval [%v, %v]", profile, game, m.Rating, m.Low, m.High)
			}
		}
	}
}
