package bot

import "testing"

func TestParseNoteCommand(t *testing.T) {
	tests := []struct {
		name      string
		text      string
		wantBody  string
		wantOK    bool
		wantEmpty bool
	}{
		// English triggers
		{"note word", "note call the landlord", "call the landlord", true, false},
		{"notes with colon", "notes: passport renewal on the 15th", "passport renewal on the 15th", true, false},
		{"bang note", "!note buy milk", "buy milk", true, false},
		{"slash note", "/note buy milk", "buy milk", true, false},
		{"nb", "nb beli susu", "beli susu", true, false},
		// Indonesian triggers
		{"catat", "catat ketemu Budi jam 3", "ketemu Budi jam 3", true, false},
		{"catet", "catet nomor rekening", "nomor rekening", true, false},
		{"catatan", "catatan beli hadiah ultah mama", "beli hadiah ultah mama", true, false},
		{"catetan", "catetan bayar listrik", "bayar listrik", true, false},
		// Chinese triggers, with a space
		{"筆記 space", "筆記 下週三 牙醫 3:30", "下週三 牙醫 3:30", true, false},
		{"記事 space", "記事 買電池", "買電池", true, false},
		{"备忘 space", "备忘 打电话给房东", "打电话给房东", true, false},
		{"備忘 space", "備忘 繳税", "繳税", true, false},
		// Chinese triggers need a space, colon or line break after them, so
		// compounds stay expenses (筆記本 = notebook, 筆記型電腦 = laptop).
		{"筆記 line break", "筆記\n明天開會", "明天開會", true, false},
		{"no space is not a note", "筆記明天開會", "", false, false},
		{"notebook expense", "筆記本 150", "", false, false},
		{"laptop expense", "筆記型電腦 25000", "", false, false},
		{"memo pad expense", "備忘錄 30", "", false, false},
		{"記事本 expense", "記事本 45", "", false, false},
		// Case-insensitive and colon forms
		{"upper case", "NOTE Call Joel", "Call Joel", true, false},
		{"Note colon", "Note: x", "x", true, false},
		{"NB colon", "NB: check the boiler", "check the boiler", true, false},
		{"catatan colon", "catatan: tagihan kartu", "tagihan kartu", true, false},
		{"notes colon upper", "NOTES: hello", "hello", true, false},
		{"Chinese full-width colon", "筆記：明天開會", "明天開會", true, false},
		{"Chinese colon with space", "筆記： 明天開會", "明天開會", true, false},
		// Multi-line bodies keep their line breaks, trimmed at the ends
		{"multi-line", "note packing list\n- passport\n- charger\n", "packing list\n- passport\n- charger", true, false},
		{"line break after trigger", "note\nbuy bread", "buy bread", true, false},
		{"trigger then tab", "note\tbuy bread", "buy bread", true, false},
		// Notes with amounts or hashtags stay notes (they never become transactions)
		{"amount is still a note", "note lunch with joel 150", "lunch with joel 150", true, false},
		{"hashtag inside a note", "note #tokyo-trip hotel ideas", "#tokyo-trip hotel ideas", true, false},
		{"owe is still a note", "note owe joel 50", "owe joel 50", true, false},
		// Trigger alone asks for text
		{"note alone", "note", "", true, true},
		{"note with spaces only", "note   ", "", true, true},
		{"notes colon alone", "notes:", "", true, true},
		{"note colon alone", "Note:", "", true, true},
		{"catatan alone", "catatan", "", true, true},
		{"nb alone", "nb", "", true, true},
		{"CJK alone", "筆記", "", true, true},
		{"CJK colon alone", "筆記:", "", true, true},
		{"trigger then newline only", "note\n", "", true, true},
		// Not notes
		{"empty", "", "", false, false},
		{"plain chat", "ok thanks", "", false, false},
		{"see you", "see you at 5", "", false, false},
		{"expense with hashtag", "#coffee 85", "", false, false},
		{"hash space coffee", "# coffee 85", "", false, false},
		{"expense", "lunch 150", "", false, false},
		{"nbc is not nb", "nbc beli susu", "", false, false},
		{"nbsp is not nb", "nbsp 100", "", false, false},
		{"catetin is not catet", "catetin jajan 20", "", false, false},
		{"catatanku is not a trigger", "catatanku", "", false, false},
		{"catetanku is not a trigger", "catetanku", "", false, false},
		{"bare notes is a list", "notes", "", false, false},
		{"bare bang notes is a list", "!notes", "", false, false},
		{"notes word inside text", "my note about rent", "", false, false},
		{"note with colon glued to text", "note:lunch", "", false, false},
		{"trigger inside a word", "xnote lunch", "", false, false},
		{"trigger not first", "hi note lunch", "", false, false},
		{"catatan aku is a list not a note", "catatan aku", "", false, false},
		{"Chinese list phrase is not a note", "我的筆記", "", false, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body, ok, empty := ParseNoteCommand(tt.text)
			if ok != tt.wantOK || empty != tt.wantEmpty || body != tt.wantBody {
				t.Errorf("ParseNoteCommand(%q) = (%q, %v, %v), want (%q, %v, %v)",
					tt.text, body, ok, empty, tt.wantBody, tt.wantOK, tt.wantEmpty)
			}
		})
	}
}

func TestParseNoteListCommand(t *testing.T) {
	tests := []struct {
		name   string
		text   string
		want   NoteListCommand
		wantOK bool
	}{
		// Plain list forms
		{"notes", "notes", NoteListCommand{}, true},
		{"bang notes", "!notes", NoteListCommand{}, true},
		{"slash notes", "/notes", NoteListCommand{}, true},
		{"notes upper case", "NOTES", NoteListCommand{}, true},
		{"catatanku", "catatanku", NoteListCommand{}, true},
		{"catetanku", "catetanku", NoteListCommand{}, true},
		{"catatan aku", "catatan aku", NoteListCommand{}, true},
		{"catetan aku", "catetan aku", NoteListCommand{}, true},
		{"catatan saya", "catatan saya", NoteListCommand{}, true},
		{"catetan saya", "catetan saya", NoteListCommand{}, true},
		{"catatan aku extra spaces", "catatan  aku", NoteListCommand{}, true},
		{"我的筆記", "我的筆記", NoteListCommand{}, true},
		{"list with surrounding spaces", "  notes  ", NoteListCommand{}, true},
		// Searches
		{"notes word", "notes joel", NoteListCommand{Query: "joel"}, true},
		{"catatanku word", "catatanku beli susu", NoteListCommand{Query: "beli susu"}, true},
		{"catetanku word", "catetanku listrik", NoteListCommand{Query: "listrik"}, true},
		{"notes with bang", "!notes passport", NoteListCommand{Query: "passport"}, true},
		{"notes multi word search", "notes lunch with joel", NoteListCommand{Query: "lunch with joel"}, true},
		{"notes hashtag tag filter", "notes #tokyo-trip", NoteListCommand{Tag: "#tokyo-trip"}, true},
		{"catatanku hashtag tag filter", "catatanku #Coffee", NoteListCommand{Tag: "#Coffee"}, true},
		{"notes hashtag with more words is a text search", "notes #tokyo trip", NoteListCommand{Query: "#tokyo trip"}, true},
		{"lone hash is a text search", "notes #", NoteListCommand{Query: "#"}, true},
		{"notes search on next line", "notes\nrent", NoteListCommand{Query: "rent"}, true},
		// Not list commands
		{"catatan aku beli susu is a note", "catatan aku beli susu", NoteListCommand{}, false},
		{"catatan saya beli susu is a note", "catatan saya beli susu", NoteListCommand{}, false},
		{"notes colon is a note", "notes: hello", NoteListCommand{}, false},
		{"notes colon alone is a note hint", "notes:", NoteListCommand{}, false},
		{"note singular is a note", "note lunch", NoteListCommand{}, false},
		{"my notes sentence", "my notes", NoteListCommand{}, false},
		{"Chinese list with words is not a list", "我的筆記 午餐", NoteListCommand{}, false},
		{"expense", "#coffee 85", NoteListCommand{}, false},
		{"nbc", "nbc", NoteListCommand{}, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := ParseNoteListCommand(tt.text)
			if ok != tt.wantOK || got != tt.want {
				t.Errorf("ParseNoteListCommand(%q) = (%+v, %v), want (%+v, %v)",
					tt.text, got, ok, tt.want, tt.wantOK)
			}
		})
	}
}
