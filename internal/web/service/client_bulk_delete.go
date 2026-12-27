package service

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
	"github.com/yangxiaobai118/xs-ui/v3/internal/logger"
	"github.com/yangxiaobai118/xs-ui/v3/internal/xray"
)

var errBulkDeleteChanged = errors.New("client or membership changed during bulk deletion; reload it and retry")

type bulkDeletePlan struct {
	generation uint64
	targets    map[string]clientRecordVersion
	links      map[int]map[string]string
}

func (p *bulkDeletePlan) staleReason() string { return errBulkDeleteChanged.Error() }

func bulkDeleteVersion(row *model.ClientRecord) clientRecordVersion {
	return clientRecordVersion{ID: row.Id, Email: row.Email, SnapshotRevision: row.SnapshotRevision}
}

func (p *bulkDeletePlan) matches(row *model.ClientRecord) bool {
	return row != nil && row.SnapshotRevision != "" && p.targets[row.Email] == bulkDeleteVersion(row)
}

func (p *bulkDeletePlan) load(tx *gorm.DB, emails []string) (map[string]*model.ClientRecord, error) {
	if p.generation != database.ConnectionGeneration() {
		return nil, ErrDatabaseRestoring
	}
	ids := make([]int, 0, len(emails))
	for _, email := range emails {
		if id := p.targets[email].ID; id > 0 {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	records := make(map[string]*model.ClientRecord, len(ids))
	for _, batch := range chunkInts(ids, sqlInChunk) {
		var rows []model.ClientRecord
		q := tx.Select("id", "email", "snapshot_revision", "sub_id").Where("id IN ?", batch).Order("id")
		if tx.Name() == database.DialectPostgres {
			q = q.Clauses(clause.Locking{Strength: "UPDATE"})
		}
		if err := q.Find(&rows).Error; err != nil {
			return nil, err
		}
		for i := range rows {
			records[rows[i].Email] = &rows[i]
		}
	}
	return records, nil
}

func (s *ClientService) BulkDelete(inboundSvc *InboundService, emails []string, keepTraffic bool) (BulkDeleteResult, bool, error) {
	result := BulkDeleteResult{}
	cleanEmails := trimmedUniqueEmails(emails)
	if len(cleanEmails) == 0 {
		return result, false, nil
	}
	plan := &bulkDeletePlan{
		generation: database.ConnectionGeneration(),
		targets:    make(map[string]clientRecordVersion),
		links:      make(map[int]map[string]string),
	}
	skipped := make(map[string]string)
	emailsByInbound := make(map[int][]string)
	err := runSerializedTx(func(tx *gorm.DB) error {
		if plan.generation != database.ConnectionGeneration() {
			return ErrDatabaseRestoring
		}
		records, err := clientRecordsByEmail(tx, cleanEmails)
		if err != nil {
			return err
		}
		ids := make([]int, 0, len(records))
		for _, email := range cleanEmails {
			record := records[email]
			if record == nil {
				skipped[email] = "client not found"
				continue
			}
			if record.SnapshotRevision == "" {
				skipped[email] = plan.staleReason()
				continue
			}
			plan.targets[email] = bulkDeleteVersion(record)
			ids = append(ids, record.Id)
		}
		emailByID := make(map[int]string, len(ids))
		for email, record := range records {
			if record != nil {
				emailByID[record.Id] = email
			}
		}
		for _, batch := range chunkInts(ids, sqlInChunk) {
			var links []model.ClientInbound
			if err := tx.Select("client_id", "inbound_id", "incarnation").Where("client_id IN ?", batch).Find(&links).Error; err != nil {
				return err
			}
			for _, link := range links {
				email := emailByID[link.ClientId]
				if email == "" || link.Incarnation == "" {
					continue
				}
				if plan.links[link.InboundId] == nil {
					plan.links[link.InboundId] = make(map[string]string)
				}
				plan.links[link.InboundId][email] = link.Incarnation
				emailsByInbound[link.InboundId] = append(emailsByInbound[link.InboundId], email)
			}
		}
		return nil
	})
	if err != nil {
		return result, false, err
	}
	tombstoneEmails := make([]string, 0, len(plan.targets))
	for email := range plan.targets {
		tombstoneEmails = append(tombstoneEmails, email)
	}
	tombstoneClientEmails(tombstoneEmails)

	needRestart := false
	inboundIDs := sortedInboundIds(emailsByInbound)
	parts, panics := fanoutInboundResults(inboundIDs, inboundFanoutConcurrency, func(i int) bulkInboundDeleteResult {
		return s.bulkDelInboundClients(inboundSvc, inboundIDs[i], emailsByInbound[inboundIDs[i]], keepTraffic, plan)
	})
	for i, part := range parts {
		if panics[i] != nil {
			needRestart = true
			for _, email := range emailsByInbound[inboundIDs[i]] {
				if _, exists := skipped[email]; !exists {
					skipped[email] = panics[i].Error()
				}
			}
			continue
		}
		needRestart = needRestart || part.needRestart
		for email, reason := range part.perEmailSkipped {
			if _, exists := skipped[email]; !exists {
				skipped[email] = reason
			}
		}
	}

	candidates := make([]string, 0, len(plan.targets))
	for _, email := range cleanEmails {
		if _, failed := skipped[email]; failed {
			continue
		}
		if _, found := plan.targets[email]; found {
			candidates = append(candidates, email)
		}
	}
	deleted, deletedEmails, finalErr := plan.finalize(candidates, keepTraffic, skipped)
	if finalErr != nil {
		for _, email := range candidates {
			if _, exists := skipped[email]; !exists {
				skipped[email] = finalErr.Error()
			}
		}
	}
	deletedSet := make(map[string]struct{}, len(deletedEmails))
	for _, email := range deletedEmails {
		deletedSet[email] = struct{}{}
	}
	withdraw := make([]string, 0, len(skipped))
	for email := range skipped {
		if _, deleted := deletedSet[email]; !deleted {
			withdraw = append(withdraw, email)
		}
	}
	withdrawClientTombstones(withdraw...)

	result.Deleted = deleted
	for _, email := range cleanEmails {
		if reason, exists := skipped[email]; exists {
			result.Skipped = append(result.Skipped, BulkDeleteReport{Email: email, Reason: reason})
		}
	}
	result.SkippedCount = len(result.Skipped)
	return result, needRestart, finalErr
}

func (p *bulkDeletePlan) finalize(candidates []string, keepTraffic bool, skipped map[string]string) (int, []string, error) {
	if len(candidates) == 0 {
		return 0, nil, nil
	}
	var deletedEmails []string
	err := runSerializedTx(func(tx *gorm.DB) error {
		if p.generation != database.ConnectionGeneration() {
			return ErrDatabaseRestoring
		}
		records, err := p.load(tx, candidates)
		if err != nil {
			return err
		}
		ids := make([]int, 0, len(candidates))
		ready := make([]string, 0, len(candidates))
		for _, email := range candidates {
			record := records[email]
			if !p.matches(record) {
				skipped[email] = p.staleReason()
				continue
			}
			ids = append(ids, record.Id)
			ready = append(ready, email)
		}
		linked := make(map[int]bool)
		for _, batch := range chunkInts(ids, sqlInChunk) {
			var linkedIDs []int
			if err := tx.Model(&model.ClientInbound{}).Where("client_id IN ?", batch).Distinct("client_id").Pluck("client_id", &linkedIDs).Error; err != nil {
				return err
			}
			for _, id := range linkedIDs {
				linked[id] = true
			}
		}
		ids = ids[:0]
		candidates = candidates[:0]
		subIDs := make([]string, 0, len(ready))
		for _, email := range ready {
			record := records[email]
			if linked[record.Id] {
				skipped[email] = p.staleReason()
				continue
			}
			ids = append(ids, record.Id)
			candidates = append(candidates, email)
			if subID := strings.TrimSpace(record.SubID); subID != "" {
				subIDs = append(subIDs, subID)
			}
		}
		if len(ids) == 0 {
			return nil
		}
		if _, err := promoteClientReplicaRetirementsTx(tx, ids); err != nil {
			return err
		}
		if err := adjustGroupBaselinesForRemovedTraffic(tx, candidates); err != nil {
			return err
		}
		for _, batch := range chunkInts(ids, sqlInChunk) {
			if err := tx.Where("client_id IN ?", batch).Delete(&model.ClientExternalLink{}).Error; err != nil {
				return err
			}
			result := tx.Where("id IN ?", batch).Where(noClientMembership).Delete(&model.ClientRecord{})
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected != int64(len(batch)) {
				return errBulkDeleteChanged
			}
		}
		if err := deleteUnownedOrphanHWIDs(tx, subIDs); err != nil {
			return err
		}
		if !keepTraffic {
			if err := deleteFinalOrphanTraffic(tx, candidates); err != nil {
				return err
			}
		}
		deletedEmails = append(deletedEmails, candidates...)
		return nil
	})
	if err != nil {
		return 0, nil, err
	}
	return len(deletedEmails), deletedEmails, nil
}

func (s *ClientService) bulkDelInboundClients(inboundSvc *InboundService, inboundID int, emails []string, keepTraffic bool, plan *bulkDeletePlan) bulkInboundDeleteResult {
	res := bulkInboundDeleteResult{perEmailSkipped: make(map[string]string)}
	fail := func(err error) bulkInboundDeleteResult {
		for _, email := range emails {
			if _, exists := res.perEmailSkipped[email]; !exists {
				res.perEmailSkipped[email] = err.Error()
			}
		}
		return res
	}
	defer InvalidateSubData()
	defer lockInbound(inboundID).Unlock()

	oldInbound, err := inboundSvc.GetInbound(inboundID)
	if err != nil {
		return fail(err)
	}
	var detach []string
	var foundEmails map[string]bool
	var enableByEmail map[string]bool
	var pending []model.NodePendingClientDelete
	var next map[string]*model.ClientRecord
	trackedEmails := make(map[string]bool, len(emails))
	for _, email := range emails {
		trackedEmails[email] = true
	}
	notDepletedByEmail := bulkTrafficEnableByEmail(trackedEmails)
	txErr := runSerializedTxAdmitted(context.Background(), false, func(tx *gorm.DB) error {
		records, err := plan.load(tx, emails)
		if err != nil {
			return err
		}
		ids := make([]int, 0, len(emails))
		for _, email := range emails {
			record := records[email]
			if !plan.matches(record) {
				res.perEmailSkipped[email] = plan.staleReason()
				continue
			}
			ids = append(ids, record.Id)
		}
		links := make(map[int]string, len(ids))
		for _, batch := range chunkInts(ids, sqlInChunk) {
			var rows []model.ClientInbound
			q := tx.Select("client_id", "incarnation").Where("inbound_id = ? AND client_id IN ?", inboundID, batch).Order("client_id")
			if tx.Name() == database.DialectPostgres {
				q = q.Clauses(clause.Locking{Strength: "UPDATE"})
			}
			if err := q.Find(&rows).Error; err != nil {
				return err
			}
			for _, row := range rows {
				links[row.ClientId] = row.Incarnation
			}
		}
		for _, email := range emails {
			if _, failed := res.perEmailSkipped[email]; failed {
				continue
			}
			record := records[email]
			if record == nil || plan.links[inboundID][email] == "" || links[record.Id] != plan.links[inboundID][email] {
				res.perEmailSkipped[email] = plan.staleReason()
				continue
			}
			detach = append(detach, email)
		}
		if len(detach) == 0 {
			return nil
		}
		var raw string
		if err := tx.Model(&model.Inbound{}).Where("id = ?", inboundID).Pluck("settings", &raw).Error; err != nil {
			return err
		}
		var newRaw string
		foundEmails, enableByEmail, newRaw, err = removeBulkClientSettings(tx, raw, detach)
		if err != nil {
			return err
		}
		oldInbound.Settings = newRaw
		foundList := make([]string, 0, len(foundEmails))
		for email := range foundEmails {
			foundList = append(foundList, email)
		}
		sharedSet, err := inboundSvc.emailsUsedByOtherInbounds(tx, foundList, inboundID)
		if err != nil {
			return err
		}
		if !keepTraffic {
			purge := make([]string, 0, len(foundList))
			for _, email := range foundList {
				if !sharedSet[strings.ToLower(strings.TrimSpace(email))] {
					purge = append(purge, email)
				}
			}
			if len(purge) > 0 {
				if err := inboundSvc.delClientIPsByEmails(tx, purge); err != nil {
					return err
				}
				if err := inboundSvc.delClientStatsByEmails(tx, purge); err != nil {
					return err
				}
			}
		}
		if err := commitInboundClientSettings(tx, oldInbound, raw); err != nil {
			return err
		}
		if err := s.ApplyInboundClientDelta(tx, inboundID, nil, detach); err != nil {
			return err
		}
		if oldInbound.NodeID != nil {
			pending, err = queueNodeClientDeletes(tx, oldInbound.NodeID, detach)
			if err != nil {
				return err
			}
			if err := (&NodeService{}).MarkNodeDirtyTx(tx, *oldInbound.NodeID); err != nil {
				return err
			}
		}
		next, err = plan.load(tx, detach)
		return err
	}, func() {
		for email, row := range next {
			if _, tracked := plan.targets[email]; tracked {
				plan.targets[email] = bulkDeleteVersion(row)
			}
		}
	})
	if txErr != nil {
		return fail(txErr)
	}

	if oldInbound.NodeID == nil {
		if len(foundEmails) == 0 {
			return res
		}
		rt, rtErr := inboundSvc.runtimeFor(oldInbound)
		if rtErr != nil {
			res.needRestart = true
		} else {
			for _, email := range detach {
				if !foundEmails[email] || !enableByEmail[email] || !notDepletedByEmail[email] {
					continue
				}
				if err := rt.RemoveUser(context.Background(), oldInbound, email); err != nil {
					if !strings.Contains(err.Error(), "not found") {
						logger.Debug("Error in deleting client on", rt.Name(), ":", err)
						res.needRestart = true
					}
				}
			}
		}
		if res.needRestart {
			noteLocalXrayRevocation(oldInbound)
		}
		return res
	}
	if len(pending) == 0 || len(pending) > nodeBulkPushThreshold {
		return res
	}
	rt, push, _, perr := inboundSvc.nodePushPlan(oldInbound)
	if perr != nil {
		logger.Warning("BulkDelete: node runtime lookup after commit failed:", perr)
		return res
	}
	if push {
		ctx, cancel := nodePushContext()
		defer cancel()
		for _, row := range pending {
			if ctx.Err() != nil {
				break
			}
			if err := applyNodeClientDelete(ctx, rt, row); err != nil {
				logger.Warning("Error in deleting client on", rt.Name(), ":", err)
				break
			}
		}
	}
	return res
}

func removeBulkClientSettings(tx *gorm.DB, raw string, detach []string) (map[string]bool, map[string]bool, string, error) {
	var settings map[string]any
	if err := json.Unmarshal([]byte(raw), &settings); err != nil {
		return nil, nil, "", err
	}
	wanted := make(map[string]struct{}, len(detach))
	for _, email := range detach {
		wanted[email] = struct{}{}
	}
	clients, _ := settings["clients"].([]any)
	found := make(map[string]bool, len(detach))
	enabled := make(map[string]bool, len(detach))
	kept := make([]any, 0, len(clients))
	for _, entry := range clients {
		client, email := clientEntryEmail(entry)
		if _, drop := wanted[email]; drop {
			found[email] = true
			on, _ := client["enable"].(bool)
			if on {
				enabled[email] = true
			}
			continue
		}
		kept = append(kept, entry)
	}
	kept = compactOrphans(tx, kept)
	if kept == nil {
		kept = []any{}
	}
	settings["clients"] = kept
	data, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return nil, nil, "", err
	}
	return found, enabled, string(data), nil
}

func bulkTrafficEnableByEmail(emails map[string]bool) map[string]bool {
	if len(emails) == 0 {
		return nil
	}
	list := make([]string, 0, len(emails))
	for email := range emails {
		list = append(list, email)
	}
	out := make(map[string]bool, len(list))
	db := database.GetDB()
	for _, batch := range chunkStrings(list, sqlInChunk) {
		var rows []struct {
			Email  string
			Enable bool
		}
		if err := db.Model(&xray.ClientTraffic{}).Where("email IN ?", batch).Select("email, enable").Scan(&rows).Error; err != nil {
			continue
		}
		for _, row := range rows {
			out[row.Email] = row.Enable
		}
	}
	return out
}
