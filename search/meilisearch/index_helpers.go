package meilisearch

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

type Index struct {
	UID        string `json:"uid"`
	PrimaryKey string `json:"primaryKey"`
}

type IndexStats struct {
	NumberOfDocuments int  `json:"numberOfDocuments"`
	IsIndexing        bool `json:"isIndexing"`
}

func IsNotFound(err error) bool {
	var he *HTTPError
	return errors.As(err, &he) && he.StatusCode == http.StatusNotFound
}

func indexPath(uid string) string { return "/indexes/" + url.PathEscape(uid) }

func (c *Client) GetIndex(ctx context.Context, uid string) (Index, error) {
	var idx Index
	err := c.do(ctx, http.MethodGet, indexPath(uid), nil, &idx)
	return idx, err
}

func (c *Client) EnsureIndex(ctx context.Context, uid, primaryKey string) error {
	if _, err := c.GetIndex(ctx, uid); err == nil {
		return nil
	} else if !IsNotFound(err) {
		return err
	}
	task, err := c.CreateIndex(ctx, uid, primaryKey)
	if err != nil {
		return err
	}
	if err := c.WaitForTask(ctx, task.TaskUID); err != nil {
		if _, getErr := c.GetIndex(ctx, uid); getErr == nil {
			return nil
		}
		return err
	}
	return nil
}

func (c *Client) DeleteIndex(ctx context.Context, uid string) error {
	var task Task
	if err := c.do(ctx, http.MethodDelete, indexPath(uid), nil, &task); err != nil {
		if IsNotFound(err) {
			return nil
		}
		return err
	}
	return c.WaitForTask(ctx, task.TaskUID)
}

func (c *Client) Stats(ctx context.Context, uid string) (IndexStats, error) {
	var st IndexStats
	err := c.do(ctx, http.MethodGet, indexPath(uid)+"/stats", nil, &st)
	return st, err
}

func (c *Client) UpdateDocuments(ctx context.Context, index, primaryKey string, documents any) (Task, error) {
	path := indexPath(index) + "/documents"
	if primaryKey != "" {
		path += "?primaryKey=" + url.QueryEscape(primaryKey)
	}
	var task Task
	err := c.do(ctx, http.MethodPut, path, documents, &task)
	return task, err
}

type WriteMode int

const (
	Replace WriteMode = iota
	Merge
)

func WriteBatched[T any](ctx context.Context, c *Client, index, primaryKey string, docs []T, batchSize int, mode WriteMode) (int, error) {
	if batchSize <= 0 {
		batchSize = 500
	}
	done := 0
	for start := 0; start < len(docs); start += batchSize {
		end := start + batchSize
		if end > len(docs) {
			end = len(docs)
		}
		var task Task
		var err error
		if mode == Merge {
			task, err = c.UpdateDocuments(ctx, index, primaryKey, docs[start:end])
		} else {
			task, err = c.AddDocuments(ctx, index, primaryKey, docs[start:end])
		}
		if err != nil {
			return done, fmt.Errorf("meilisearch write batch %d-%d: %w", start, end, err)
		}
		if err := c.WaitForTask(ctx, task.TaskUID); err != nil {
			return done, fmt.Errorf("meilisearch index batch %d-%d: %w", start, end, err)
		}
		done = end
	}
	return done, nil
}

func QuoteFilter(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return `"` + s + `"`
}

func InFilter(attr string, values []string) string {
	quoted := make([]string, len(values))
	for i, v := range values {
		quoted[i] = QuoteFilter(v)
	}
	return attr + " IN [" + strings.Join(quoted, ", ") + "]"
}
