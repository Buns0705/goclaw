package tools

import (
	"context"
	"testing"

	"github.com/nextlevelbuilder/goclaw/internal/channels"
)

func TestListGroupMembersTool_RequiredChannelTypes(t *testing.T) {
	tool := NewListGroupMembersTool()
	types := tool.RequiredChannelTypes()
	want := map[string]bool{"feishu": true, "zalo_personal": true}
	if len(types) != len(want) {
		t.Fatalf("RequiredChannelTypes() = %v, want %v", types, want)
	}
	for _, ty := range types {
		if !want[ty] {
			t.Errorf("unexpected channel type %q in RequiredChannelTypes()", ty)
		}
	}
}

func TestListGroupMembersTool_Execute(t *testing.T) {
	tool := NewListGroupMembersTool()
	tool.SetGroupMemberLister(func(ctx context.Context, channel, chatID string) ([]channels.GroupMember, error) {
		if channel != "zalo_personal" || chatID != "grp1" {
			t.Fatalf("lister called with channel=%q chatID=%q", channel, chatID)
		}
		return []channels.GroupMember{{MemberID: "111", Name: "Vân"}}, nil
	})

	res := tool.Execute(context.Background(), map[string]any{"channel": "zalo_personal", "chat_id": "grp1"})
	if res == nil || res.IsError {
		t.Fatalf("Execute() returned error result: %+v", res)
	}
}
