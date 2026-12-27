package service

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
	"github.com/yangxiaobai118/xs-ui/v3/internal/util/random"
	wgutil "github.com/yangxiaobai118/xs-ui/v3/internal/util/wireguard"
)

var errClientAttachChanged = errors.New("client changed while attachment was in progress; reload it and retry")

type clientRecordVersion struct {
	ID               int
	Email            string
	SnapshotRevision string
}

// A fresh revision is stamped on insert, including explicit ID reuse. Substantive
// edits change it, so a stale attach cannot copy outdated fields onto the client.
type clientAttachBindings struct {
	mu         sync.Mutex
	generation uint64
	versions   map[string]clientRecordVersion
	legacySubs map[string]string
	createdAt  int64
}

func newClientAttachBindings(generation uint64, records []*model.ClientRecord) *clientAttachBindings {
	b := &clientAttachBindings{
		generation: generation, versions: make(map[string]clientRecordVersion, len(records)),
		createdAt: time.Now().UnixMilli(),
	}
	for _, row := range records {
		if row == nil {
			continue
		}
		b.versions[row.Email] = clientRecordVersion{ID: row.Id, Email: row.Email, SnapshotRevision: row.SnapshotRevision}
		if strings.TrimSpace(row.SubID) == "" {
			if b.legacySubs == nil {
				b.legacySubs = make(map[string]string)
			}
			b.legacySubs[row.Email] = random.NumLower(16)
		}
	}
	return b
}

// prepare fills missing legacy identity fields once for every target in this request.
func (b *clientAttachBindings) prepare(client *model.Client) {
	if client == nil {
		return
	}
	if subID := b.legacySubs[client.Email]; subID != "" {
		client.SubID = subID
	}
	if client.CreatedAt == 0 {
		client.CreatedAt = b.createdAt
	}
}

func (s *ClientService) fillAttachProtocolDefaults(client *model.Client, inbound *model.Inbound) error {
	if (inbound.Protocol == model.WireGuard || inbound.Protocol == model.AmneziaWG) &&
		client.PrivateKey == "" && client.PublicKey == "" {
		privateKey, publicKey, err := wgutil.GenerateWireguardKeypair()
		if err != nil {
			return err
		}
		client.PrivateKey, client.PublicKey = privateKey, publicKey
	} else if (inbound.Protocol == model.WireGuard || inbound.Protocol == model.AmneziaWG) && client.PublicKey == "" && client.PrivateKey != "" {
		publicKey, err := wgutil.PublicKeyFromPrivate(client.PrivateKey)
		if err != nil {
			return err
		}
		client.PublicKey = publicKey
	}
	return s.fillProtocolDefaults(client, inbound)
}

func (b *clientAttachBindings) load(tx *gorm.DB, emails []string) ([]clientRecordVersion, error) {
	if b == nil {
		return nil, nil
	}
	if database.ConnectionGeneration() != b.generation {
		return nil, ErrDatabaseRestoring
	}
	if len(emails) == 0 {
		return nil, nil
	}
	ids := make([]int, 0, len(emails))
	for _, email := range emails {
		version := b.versions[email]
		if version.ID == 0 || version.SnapshotRevision == "" || strings.TrimSpace(email) != email {
			return nil, fmt.Errorf("client %q: %w", email, errClientAttachChanged)
		}
		ids = append(ids, version.ID)
	}
	slices.Sort(ids)
	var current []clientRecordVersion
	for _, batch := range chunkInts(ids, sqlInChunk) {
		var rows []clientRecordVersion
		q := tx.Model(&model.ClientRecord{}).Select("id", "email", "snapshot_revision").Where("id IN ?", batch).Order("id")
		if tx.Name() == database.DialectPostgres {
			q = q.Clauses(clause.Locking{Strength: "NO KEY UPDATE"})
		}
		if err := q.Scan(&rows).Error; err != nil {
			return nil, err
		}
		current = append(current, rows...)
	}
	if len(current) != len(ids) {
		return nil, errClientAttachChanged
	}
	return current, nil
}

func (b *clientAttachBindings) check(tx *gorm.DB, emails []string) error {
	current, err := b.load(tx, emails)
	if err != nil {
		return err
	}
	for _, row := range current {
		if b.versions[row.Email] != row {
			return fmt.Errorf("client %q: %w", row.Email, errClientAttachChanged)
		}
	}
	return nil
}

func (b *clientAttachBindings) apply(rows []clientRecordVersion) {
	if b == nil || len(rows) == 0 {
		return
	}
	for _, row := range rows {
		if _, ok := b.versions[row.Email]; ok {
			b.versions[row.Email] = row
		}
	}
}
