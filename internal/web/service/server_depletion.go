package service

import "context"

func (s *ServerService) DropDepletedSessionsContext(ctx context.Context, emails []string) error {
	return s.xrayService.DropDepletedSessionsContext(ctx, emails)
}
