package bible

import "testing"

func TestNormalize(t *testing.T) {
	for in, want := range map[string]string{
		// Books written out.
		"Ps 23":            "Psalm 23",
		"Psalm 23":         "Psalm 23",
		"Psalmen 23-24":    "Psalm 23-24",
		"1. Joh 4,16":      "1. Johannes 4, 16",
		"1Joh 4,16b":       "1. Johannes 4, 16b",
		"Jak 1,22":         "Jakobus 1, 22",
		"5. Mose 6,4-9":    "5. Mose 6, 4-9",
		"5Mo 6,4":          "5. Mose 6, 4",
		"Dtn 6,4":          "5. Mose 6, 4",
		"Lk 2,1-20":        "Lukas 2, 1-20",
		"2 Kor 5,17":       "2. Korinther 5, 17",
		"II Kor 5,17":      "2. Korinther 5, 17",
		"1.Kor 13,1-13":    "1. Korinther 13, 1-13",
		"Jesus Sirach 3,1": "Jesus Sirach 3, 1",
		"Offb 21,1-7":      "Offenbarung 21, 1-7",
		// Verses, ranges, several ranges, other chapters.
		"Phil 4,4.5b":            "Philipper 4, 4+5b",
		"Joh 1,14b":              "Johannes 1, 14b",
		"Jes 60,1 - 6":           "Jesaja 60, 1-6",
		"Jes 60:1–6":             "Jesaja 60, 1-6",
		"Ps 1,2-5.10-19":         "Psalm 1, 2-5+10-19",
		"Ps 3,4-8b.11a":          "Psalm 3, 4-8b+11a",
		"Ps 3,4-8+9-10+13-21+23": "Psalm 3, 4-8+9-10+13-21+23",
		"Lk 1,21-2,3; 3,10":      "Lukas 1, 21-2, 3+3, 10",
		"Lk 1,21-2,3.3,10":       "Lukas 1, 21-2, 3+3, 10",
		"Jes 60,1-6; Mt 2,1-12":  "Jesaja 60, 1-6; Matthäus 2, 1-12",
		"  Joh 3,16f ":           "Johannes 3, 16f",
		// Unknown or unreadable: unchanged.
		"Brief 3,1":   "Brief 3,1",
		"Ps 23,1,3":   "Ps 23,1,3",
		"Lesung":      "Lesung",
		"Jes 60,1-6;": "Jes 60,1-6;",
	} {
		if got := Normalize(in); got != want {
			t.Errorf("Normalize(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestBook(t *testing.T) {
	for in, want := range map[string]string{"Hi": "Hiob", "ijob": "Hiob", "III Joh": "3. Johannes", "Röm": "Römer", "Rom.": "Römer", "Jo": ""} {
		if got := Book(in); got != want {
			t.Errorf("Book(%q) = %q, want %q", in, got, want)
		}
	}
}
