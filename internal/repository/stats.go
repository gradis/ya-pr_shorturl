package repository

import "context"

// Stats returns counts of stored URLs and distinct non-empty owners.
func (r *PostgresRepository) Stats(ctx context.Context) (int, int, error) {
	var urls, users int
	err := r.pool.QueryRow(ctx, `SELECT count(*), count(DISTINCT NULLIF(user_id,'')) FROM urls`).Scan(&urls, &users)
	return urls, users, err
}

// Stats returns counts from a consistent snapshot.
func (r *MemoryRepository) Stats(ctx context.Context) (int, int, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return countStats(ctx, r.urls)
}

// Stats counts the in-memory index without re-reading the file.
func (r *FileRepository) Stats(ctx context.Context) (int, int, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return countStats(ctx, r.urls)
}

func countStats(ctx context.Context, urls map[string]URLRecord) (int, int, error) {
	if err := ctx.Err(); err != nil {
		return 0, 0, err
	}
	users := make(map[string]struct{})
	for _, record := range urls {
		if err := ctx.Err(); err != nil {
			return 0, 0, err
		}
		if record.UserID != "" {
			users[record.UserID] = struct{}{}
		}
	}
	return len(urls), len(users), nil
}
