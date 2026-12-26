package service

import (
	"context"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
)

// GroupBulkScope resolves a group action to a bounded email snapshot.
type GroupBulkScope struct {
	group  string
	emails []string
}

func (s *GroupBulkScope) Emails() []string {
	if s == nil {
		return nil
	}
	return append([]string(nil), s.emails...)
}

func ResolveGroupBulkScope(ctx context.Context, group, token string) (*GroupBulkScope, error) {
	db := database.GetDB().WithContext(ctx)
	scope, err := findGroupClientScope(db, group, "remove")
	if err != nil {
		return nil, err
	}
	q := scope.candidates(db)
	var rows []groupClientIdentity
	if token != "" {
		rows, err = scope.frozenClients(q, GroupClientSelection{ScopeToken: token})
	} else {
		err = q.Select("c.id, c.email").Order("c.id").Scan(&rows).Error
	}
	if err != nil {
		return nil, err
	}
	return &GroupBulkScope{group: scope.name, emails: groupClientEmails(rows)}, nil
}
