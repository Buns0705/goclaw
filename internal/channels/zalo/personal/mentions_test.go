package personal

import (
	"testing"
	"unicode/utf16"

	"github.com/nextlevelbuilder/goclaw/internal/channels"
)

func TestResolveMentions(t *testing.T) {
	members := []channels.GroupMember{
		{MemberID: "111111111", Name: "Vân"},
		{MemberID: "222222222", Name: "Member Two"},
	}
	contacts := map[string]bool{"111111111": true}

	tests := []struct {
		name         string
		text         string
		wantText     string
		wantMentions int
	}{
		{
			name:         "no mention pattern",
			text:         "chào mọi người",
			wantText:     "chào mọi người",
			wantMentions: 0,
		},
		{
			name:         "valid member and contact",
			text:         "nhắc @111111111 việc họp",
			wantText:     "nhắc @Vân việc họp",
			wantMentions: 1,
		},
		{
			name:         "real member but not a contact — left literal",
			text:         "nhắc @222222222 việc họp",
			wantText:     "nhắc @222222222 việc họp",
			wantMentions: 0,
		},
		{
			name:         "not a real member — left literal",
			text:         "số @999999999 không tồn tại",
			wantText:     "số @999999999 không tồn tại",
			wantMentions: 0,
		},
		{
			name:         "too-short digit run is not a candidate at all",
			text:         "gọi @12345 nhé",
			wantText:     "gọi @12345 nhé",
			wantMentions: 0,
		},
		{
			name:         "multiple valid mentions",
			text:         "@111111111 và @111111111 ơi",
			wantText:     "@Vân và @Vân ơi",
			wantMentions: 2,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotText, gotMentions := resolveMentions(tt.text, members, contacts)
			if gotText != tt.wantText {
				t.Errorf("resolveMentions() text = %q, want %q", gotText, tt.wantText)
			}
			if len(gotMentions) != tt.wantMentions {
				t.Fatalf("resolveMentions() mentions = %+v, want %d entries", gotMentions, tt.wantMentions)
			}
			// Every reported pos/len must exactly bound the mention text
			// ("@"+name) at its UTF-16 offset within the rewritten string.
			u16 := utf16.Encode([]rune(gotText))
			for _, m := range gotMentions {
				if m.Pos < 0 || m.Pos+m.Len > len(u16) {
					t.Fatalf("mention %+v out of bounds for text of UTF-16 len %d", m, len(u16))
				}
				got := string(utf16.Decode(u16[m.Pos : m.Pos+m.Len]))
				if got != "@Vân" {
					t.Errorf("mention slice at pos=%d len=%d = %q, want %q", m.Pos, m.Len, got, "@Vân")
				}
			}
		})
	}
}

func TestResolveMentions_NoCandidates(t *testing.T) {
	text, mentions := resolveMentions("plain text, no at-sign", nil, nil)
	if text != "plain text, no at-sign" {
		t.Errorf("text changed unexpectedly: %q", text)
	}
	if mentions != nil {
		t.Errorf("expected nil mentions, got %+v", mentions)
	}
}
