package bot

import "testing"

func TestParseQuickEntry(t *testing.T) {
	entry, ok := ParseQuickEntry("lunch 150 beef noodles")
	if !ok {
		t.Fatalf("expected valid quick entry")
	}
	if entry.Amount != 150 {
		t.Fatalf("expected amount 150, got %v", entry.Amount)
	}
	if entry.Note != "beef noodles" {
		t.Fatalf("expected note 'beef noodles', got %q", entry.Note)
	}
	if len(entry.CandidateKeywords) != 1 || entry.CandidateKeywords[0] != "lunch" {
		t.Fatalf("unexpected candidates: %+v", entry.CandidateKeywords)
	}

	entry2, ok := ParseQuickEntry("other expense 2,500")
	if !ok {
		t.Fatalf("expected valid quick entry with comma amount")
	}
	if entry2.Amount != 2500 || entry2.Note != "other expense" {
		t.Fatalf("unexpected entry2: %+v", entry2)
	}
	if len(entry2.CandidateKeywords) != 2 || entry2.CandidateKeywords[0] != "other expense" || entry2.CandidateKeywords[1] != "other" {
		t.Fatalf("unexpected candidates: %+v", entry2.CandidateKeywords)
	}

	entry3, ok := ParseQuickEntry("coffee 12.50 oat latte")
	if !ok {
		t.Fatalf("expected valid quick entry with decimal amount")
	}
	if entry3.Amount != 12.50 || entry3.Note != "oat latte" {
		t.Fatalf("unexpected entry3: %+v", entry3)
	}
	if len(entry3.CandidateKeywords) != 1 || entry3.CandidateKeywords[0] != "coffee" {
		t.Fatalf("unexpected candidates: %+v", entry3.CandidateKeywords)
	}

	entry4, ok := ParseQuickEntry("shopping 1,250.75")
	if !ok {
		t.Fatalf("expected valid quick entry with comma decimal amount")
	}
	if entry4.Amount != 1250.75 || entry4.Note != "shopping" {
		t.Fatalf("unexpected entry4: %+v", entry4)
	}
	if len(entry4.CandidateKeywords) != 1 || entry4.CandidateKeywords[0] != "shopping" {
		t.Fatalf("unexpected candidates: %+v", entry4.CandidateKeywords)
	}

	if _, ok := ParseQuickEntry("hello world"); ok {
		t.Fatalf("expected false when no positive number")
	}
}
