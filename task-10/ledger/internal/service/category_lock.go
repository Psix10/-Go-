package service

import "context"

func (s *Service) lockCategory(
	ctx context.Context,
	category string,
) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	value, _ := s.categoryLocks.LoadOrStore(
		category,
		make(chan struct{}, 1),
	)
	gate := value.(chan struct{})

	select {
	case <-ctx.Done():
		return nil, ctx.Err()

	case gate <- struct{}{}:
	}

	unlock := func() {
		<-gate
	}

	if err := ctx.Err(); err != nil {
		unlock()
		return nil, err
	}

	return unlock, nil
}
