package rate_limit

import (
	"context"

	redisClient "github.com/redis/go-redis/v9"
)

// Locked reports whether key already exhausted attemptCount without incrementing.
func (s *Service) Locked(ctx context.Context, key string, attemptCount int) error {
	count, err := s.client.Get(ctx, key).Int64()
	if err == redisClient.Nil {
		return nil
	}
	if err != nil {
		return err
	}
	if count >= int64(attemptCount) {
		ttl, err := s.client.PTTL(ctx, key).Result()
		if err != nil {
			return err
		}
		return &TooManyAttemptsError{RetryAfter: ttl}
	}
	return nil
}
