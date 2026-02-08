package search

import "context"

type ServiceImpl struct {
	repo *Repository
}

func NewService(repo *Repository) *ServiceImpl {
	return &ServiceImpl{repo: repo}
}

func (s *ServiceImpl) Search(ctx context.Context, query string, limit int) (SearchResponse, error) {
	return s.repo.Search(ctx, query, limit)
}

func (s *ServiceImpl) SearchForUser(ctx context.Context, query string, limit int, userID int64) (SearchResponse, error) {
	return s.repo.SearchForUser(ctx, query, limit, userID)
}
