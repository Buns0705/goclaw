package personal

import (
	"context"
	"log/slog"
	"regexp"
	"strings"
	"unicode/utf16"

	"github.com/nextlevelbuilder/goclaw/internal/channels"
	"github.com/nextlevelbuilder/goclaw/internal/channels/zalo/personal/protocol"
	"github.com/nextlevelbuilder/goclaw/internal/store"
)

// mentionRe matches @<uid> where uid is a Zalo numeric user ID, written by
// the model after calling list_group_members (mirrors Feishu's @ou_xxx
// convention — see feishu.go's mentionRe). Zalo has no self-delimiting UID
// prefix, so a bare digit run would false-positive on any number typed
// after "@" — a 6+ digit minimum narrows that, and every match is further
// validated against the real group roster in resolveMentions before ever
// being treated as a mention.
var mentionRe = regexp.MustCompile(`@(\d{6,})`)

// mentionOutcome summarizes what happened to each @<uid> candidate during
// resolveMentions, for the send-path log line — the contact/member gates
// below skip silently by design, which is undiagnosable without this.
type mentionOutcome struct {
	Converted  int
	NotMember  int
	NotContact int
}

// resolveMentions rewrites @<uid> placeholders into their display name and
// computes the UTF-16 pos/len each occupies in the rewritten text, for the
// outbound mentionInfo payload (see protocol.SendMessage/buildMentionInfo).
// Zalo's wire format is a flat string plus a byte-offset array (unlike
// Feishu's structured post-content elements), and those offsets are UTF-16
// code units because the reference client (zca-js) computes them against a
// JS string.
//
// A candidate becomes a real (notifying) mention only when its UID is BOTH
// a real member of this group AND already a saved contact — mentioning
// arbitrary/unverified group members is out of scope by product requirement
// (only contacts can be tagged). A member that fails the contact gate still
// gets its raw UID replaced by "@<display name>" as plain text — the reader
// should never see a bare numeric ID. Only a UID that isn't in the roster
// at all is left untouched (no name to substitute).
func resolveMentions(text string, members []channels.GroupMember, contacts map[string]bool) (string, []protocol.Mention, mentionOutcome) {
	var outcome mentionOutcome
	if !mentionRe.MatchString(text) {
		return text, nil, outcome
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
		if !isMember {
			outcome.NotMember++
			literal := text[start:end]
			out.WriteString(literal)
			utf16Pos += utf16Len(literal)
			last = end
			continue
		}

		mentionText := "@" + name
		mLen := utf16Len(mentionText)
		if contacts[uid] {
			outcome.Converted++
			mentions = append(mentions, protocol.Mention{UID: uid, Pos: utf16Pos, Len: mLen})
		} else {
			outcome.NotContact++
		}
		out.WriteString(mentionText)
		utf16Pos += mLen
		last = end
	}
	out.WriteString(text[last:])

	return out.String(), mentions, outcome
}

func utf16Len(s string) int {
	return len(utf16.Encode([]rune(s)))
}

// mentionCandidates fetches the data needed to validate outbound @mentions:
// the target group's live roster (only real members can be mentioned) and
// which of those members are already collected contacts in GoClaw's contact
// store — the dashboard "Contacts" list, NOT the Zalo friend list (Zalo
// itself allows mentioning any co-member without friendship; the contacts
// gate is a product scope requirement guarding against tagging people the
// system has never interacted with). The roster is fetched fresh on every
// call rather than cached — mention sends are rare enough that a network
// round trip per call is cheaper than reasoning about staleness.
//
// A contact-store failure degrades rather than aborts: members are still
// returned with an empty contact set, so callers substitute readable names
// without emitting notifying mentions (fail closed on the tagging scope,
// never leak a raw UID into the visible message).
func (c *Channel) mentionCandidates(ctx context.Context, groupID string) ([]channels.GroupMember, map[string]bool, error) {
	members, err := c.ListGroupMembers(ctx, groupID)
	if err != nil {
		return nil, nil, err
	}
	if len(members) == 0 {
		return nil, nil, nil
	}

	cc := c.ContactCollector()
	if cc == nil {
		slog.Warn("zalo_personal: no contact store available, mentions degrade to plain names", "group_id", groupID)
		return members, nil, nil
	}

	ids := make([]string, len(members))
	for i, m := range members {
		ids[i] = m.MemberID
	}
	contacts, err := cc.KnownSenderIDs(store.WithTenantID(ctx, c.TenantID()), ids)
	if err != nil {
		slog.Warn("zalo_personal: contact lookup failed, mentions degrade to plain names", "group_id", groupID, "error", err)
		return members, nil, nil
	}
	return members, contacts, nil
}
