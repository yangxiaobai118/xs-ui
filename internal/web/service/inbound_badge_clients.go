package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
	"github.com/yangxiaobai118/xs-ui/v3/internal/web/inbounddetails"
	"github.com/yangxiaobai118/xs-ui/v3/internal/web/inboundsummary"
)

type badgeMember struct {
	inboundsummary.Membership
	Comment string
}

type inboundBadgeRows struct {
	items  []inbounddetails.InboundBadgeClient
	total  int
	digest string
}

func badgeMembers(settings string) []badgeMember {
	var projection struct {
		Clients []json.RawMessage `json:"clients"`
	}
	if err := json.Unmarshal([]byte(settings), &projection); err != nil {
		return nil
	}
	members := make([]badgeMember, 0, len(projection.Clients))
	for _, raw := range projection.Clients {
		member, ok := decodeSummaryMembership(raw)
		if !ok {
			continue
		}
		var fields struct {
			Comment string `json:"comment"`
		}
		_ = json.Unmarshal(raw, &fields)
		members = append(members, badgeMember{Membership: member, Comment: fields.Comment})
	}
	return members
}

// GetInboundBadgeClients returns bounded client badges for one authorized inbound.
func (s *InboundService) GetInboundBadgeClients(ctx context.Context, userID, inboundID int, q inbounddetails.Query) (inbounddetails.InboundBadgePage, error) {
	generation := database.ConnectionGeneration()
	db := database.GetDB().WithContext(ctx)
	var ib model.Inbound
	if err := db.Preload("ClientStats").Where("user_id = ?", userID).First(&ib, inboundID).Error; err != nil {
		return inbounddetails.InboundBadgePage{}, err
	}
	settings, err := readInboundSummarySettings(db)
	if err != nil {
		return inbounddetails.InboundBadgePage{}, err
	}
	now := db.NowFunc().UnixMilli()
	available := inboundSummaryTracksClients(ib.Protocol)
	var onlineEmails map[string]struct{}
	if available && q.Category == inbounddetails.Online {
		guid := ib.OriginNodeGuid
		if guid == "" {
			if ib.NodeID != nil {
				guid = synthNodeGuid(*ib.NodeID)
			} else {
				guid = settings.guid
			}
		}
		onlineByGUID, activeByGUID := s.GetOnlineClientsByGuid(), s.GetActiveInboundsByGuid()
		active, observed := activeByGUID[guid]
		emails, hasEmails := onlineByGUID[guid]
		available, _ = inboundSummaryOnline(&ib, observed, active, hasEmails)
		if active != nil && !slices.Contains(active, ib.Tag) {
			emails = nil
		}
		onlineEmails = make(map[string]struct{}, len(emails))
		for _, email := range emails {
			onlineEmails[email] = struct{}{}
		}
	}
	rows := inboundBadgeRows{items: make([]inbounddetails.InboundBadgeClient, 0, q.PageSize)}
	if available {
		s.backfillClientStats(db, []*model.Inbound{&ib})
		s.overlayInboundsClientStats(db, []*model.Inbound{&ib})
		byInbound, err := indexInboundDisplayTraffic(db, []int{ib.Id}, globalTrafficFreshSince(db.NowFunc()))
		if err != nil {
			return inbounddetails.InboundBadgePage{}, err
		}
		traffic := byInbound[ib.Id]
		digest := sha256.New()
		for _, member := range badgeMembers(ib.Settings) {
			if err := ctx.Err(); err != nil {
				return inbounddetails.InboundBadgePage{}, err
			}
			stats := traffic[strings.ToLower(member.Email)]
			category, expiring := inboundsummary.Classify(ib.Enable, member.Membership, stats, now, settings.expireDiff, settings.trafficDiff)
			_, isOnline := onlineEmails[member.Email]
			match := q.Category == inbounddetails.All || q.Category == inbounddetails.Category(category) ||
				(q.Category == inbounddetails.Expiring && expiring) ||
				(q.Category == inbounddetails.Online && category == "active" && isOnline)
			if !match {
				continue
			}
			_, _ = fmt.Fprintf(digest, "%d:%s", len(member.Email), member.Email)
			if rows.total >= q.Offset && len(rows.items) < q.PageSize {
				rows.items = append(rows.items, inbounddetails.InboundBadgeClient{Email: member.Email, Comment: member.Comment})
			}
			rows.total++
		}
		if rows.total > 0 {
			rows.digest = hex.EncodeToString(digest.Sum(nil))
		}
	}
	page, err := inbounddetails.BuildPage(q, rows.items, rows.total, now)
	if err != nil {
		return page, err
	}
	page.Available = available
	scope := fmt.Sprintf("%d:%d:%d:%s:%d:%t:%s", generation, userID, inboundID, q.Category, q.PageSize, available, rows.digest)
	page.Revision = fmt.Sprintf("%x", sha256.Sum256([]byte(scope)))
	if q.Revision != "" && (q.Revision != page.Revision || q.Page > 1 && q.Offset >= rows.total) {
		page.Stale = true
		page.Items = []inbounddetails.InboundBadgeClient{}
		page.HasMore = false
	}
	return page, nil
}
