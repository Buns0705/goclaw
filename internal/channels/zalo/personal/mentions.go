package personal

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf16"

	"golang.org/x/sync/errgroup"

	"github.com/nextlevelbuilder/goclaw/internal/channels"
	"github.com/nextlevelbuilder/goclaw/internal/channels/zalo/personal/protocol"
)

// mentionRe matches @<uid> where uid is a Zalo numeric user ID, written by
// the model after calling list_group_members (mirrors Feishu's @ou_xxx
// convention — see feishu.go's mentionRe). Zalo has no self-delimiting UID
// prefix, so a bare digit run would false-positive on any number typed
// after "@" — a 6+ digit minimum narrows that, and every match is further
// validated against the real group roster in resolveMentions before ever
// being treated as a mention.
var mentionRe = regexp.MustCompile(`@(\d{6,})`)

// resolveMentions rewrites @<uid> placeholders into their display name and
// computes the UTF-16 pos/len each occupies in the rewritten text, for the
// outbound mentionInfo payload (see protocol.SendMessage/buildMentionInfo).
// Zalo's wire format is a flat string plus a byte-offset array (unlike
// Feishu's structured post-content elements), and those offsets are UTF-16
// code units because the reference client (zca-js) computes them against a
// JS string.
//
// A candidate is converted only when its UID is BOTH a real member of this
// group AND already a saved contact — mentioning arbitrary/unverified group
// members is out of scope by product requirement (only contacts can be
// tagged). Unresolved candidates are left as literal text, unchanged.
func resolveMentions(text string, members []channels.GroupMember, contacts map[string]bool) (string, []protocol.Mention) {
	if !mentionRe.MatchString(text) {
		return text, nil
	}

	nameByID := make(map[string]string, len(members))
	for _, m := range members {
		nameByID[m.MemberID] = m.Name
	}

	var out strings.Builder
	var mentions []protocol.Mention
	utf16Pos := 0
	last := 0

	for _, loc := range mentionRe.FindAllStringSubmatchIndex(text, -1) {
		start, end := loc[0], loc[1]
		uid := text[loc[2]:loc[3]]

		before := text[last:start]
		out.WriteString(before)
		utf16Pos += utf16Len(before)

		name, isMember := nameByID[uid]
		if !isMember || !contacts[uid] {
			literal := text[start:end]
			out.WriteString(literal)
			utf16Pos += utf16Len(literal)
			last = end
			continue
		}

		mentionText := "@" + name
		mLen := utf16Len(mentionText)
		mentions = append(mentions, protocol.Mention{UID: uid, Pos: utf16Pos, Len: mLen})
		out.WriteString(mentionText)
		utf16Pos += mLen
		last = end
	}
	out.WriteString(text[last:])

	return out.String(), mentions
}

func utf16Len(s string) int {
	return len(utf16.Encode([]rune(s)))
}

// mentionCandidates fetches the data needed to validate outbound @mentions:
// the target group's live roster (only real members can be mentioned) and
// the account's contact list (only contacts can be mentioned — a product
// scope requirement, not a technical limit, guarding against tagging
// unverified/unknown group members). Fetched fresh on every call rather
// than cached — mention sends are rare enough that a network round trip per
// call is cheaper than reasoning about staleness (e.g. a member removed
// from the group mid-session should not remain taggable).
func (c *Channel) mentionCandidates(ctx context.Context, groupID string) ([]channels.GroupMember, map[string]bool, error) {
	sess := c.session()
	if sess == nil {
		return nil, nil, fmt.Errorf("zalo_personal: not connected")
	}

	var members []channels.GroupMember
	var friends []protocol.FriendInfo
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() error {
		m, err := c.ListGroupMembers(gctx, groupID)
		if err != nil {
			return err
		}
		members = m
		return nil
	})
	g.Go(func() error {
		f, err := protocol.FetchFriends(gctx, sess)
		if err != nil {
			return err
		}
		friends = f
		return nil
	})
	if err := g.Wait(); err != nil {
		return nil, nil, err
	}

	contacts := make(map[string]bool, len(friends))
	for _, f := range friends {
		contacts[f.UserID] = true
	}
	return members, contacts, nil
}
