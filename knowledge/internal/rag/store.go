package rag

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Store 是 rag schema 的唯一读写入口（D06：MSFV-server 不直接碰 SQL）。
type Store struct{ pool *pgxpool.Pool }

// NewStore 连接数据库。
func NewStore(ctx context.Context, dsn string) (*Store, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return &Store{pool: pool}, nil
}

// Close 释放连接。
func (s *Store) Close() { s.pool.Close() }

// Page 是命中页面的投影。
type Page struct {
	URLNorm   string     `json:"url_norm"`
	Title     string     `json:"title"`
	Content   string     `json:"content"`
	PageID    int64      `json:"page_id"`
	ExpiresAt *time.Time `json:"expires_at"`
}

// GetPage 返回未过期页面。
func (s *Store) GetPage(ctx context.Context, urlNorm string) (*Page, error) {
	var p Page
	err := s.pool.QueryRow(ctx, `
SELECT id, url_norm, title, content, expires_at FROM rag.web_pages
WHERE url_norm = $1 AND (expires_at IS NULL OR expires_at > now())`, urlNorm).
		Scan(&p.PageID, &p.URLNorm, &p.Title, &p.Content, &p.ExpiresAt)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// UpsertPage 写入通过校验的页面并返回 id。
func (s *Store) UpsertPage(ctx context.Context, in *IngestInput, expiresAt time.Time) (int64, error) {
	var id int64
	err := s.pool.QueryRow(ctx, `
INSERT INTO rag.web_pages(url_norm, url_hash, domain, title, content, content_chars,
    content_source, fetch_status, http_status, content_type, verified_at, verify_source, expires_at)
VALUES ($1,$2,$3,$4,$5,$6,$7,'ok',$8,$9,now(),$10,$11)
ON CONFLICT (url_norm) DO UPDATE SET
    title = EXCLUDED.title, content = EXCLUDED.content, content_chars = EXCLUDED.content_chars,
    content_source = EXCLUDED.content_source, fetch_status = 'ok', http_status = EXCLUDED.http_status,
    content_type = EXCLUDED.content_type, verified_at = now(), verify_source = EXCLUDED.verify_source,
    expires_at = EXCLUDED.expires_at, updated_at = now()
RETURNING id`,
		in.URLNorm, hashOf(in.URLNorm), domainOf(in.URLNorm), in.Title, in.Content,
		len([]rune(in.Content)), in.ContentSource, in.HTTPStatus, in.ContentType, in.VerifySource, expiresAt).Scan(&id)
	return id, err
}

// UpsertVector 写入/更新向量（kind+text_hash 唯一）。
func (s *Store) UpsertVector(ctx context.Context, in *IngestInput, model string, vec []float32, snapshot []byte) (int64, error) {
	text := in.VectorText
	if strings.TrimSpace(text) == "" {
		text = in.Title
	}
	var id int64
	err := s.pool.QueryRow(ctx, `
INSERT INTO rag.retrieval_vectors(kind, text, text_hash, embedding, model, source_annotation_task_id, rigor, result_snapshot, expires_at)
VALUES ($1,$2,$3,$4::vector,$5,$6,$7,$8,now() + interval '10 minutes')
ON CONFLICT (kind, text_hash) DO UPDATE SET
    embedding = EXCLUDED.embedding, model = EXCLUDED.model, result_snapshot = EXCLUDED.result_snapshot
RETURNING id`, in.Kind, text, hashOf(text), vectorLiteral(vec), model, in.SourceTaskID, in.Rigor, snapshot).Scan(&id)
	return id, err
}

// Link 建立向量与页面的关联（存在即「保留且已校验」）。
func (s *Store) Link(ctx context.Context, vectorID, pageID int64, score float64) error {
	_, err := s.pool.Exec(ctx, `
INSERT INTO rag.vector_page_links(vector_id, page_id, rank_score) VALUES ($1,$2,$3)
ON CONFLICT (vector_id, page_id) DO UPDATE SET rank_score = GREATEST(rag.vector_page_links.rank_score, EXCLUDED.rank_score)`,
		vectorID, pageID, score)
	return err
}

// SearchItem 是召回结果。
type SearchItem struct {
	URLNorm   string     `json:"url_norm"`
	URL       string     `json:"url"`
	Title     string     `json:"title"`
	Content   string     `json:"content"`
	ExpiresAt *time.Time `json:"expires_at"`
	RankScore float64    `json:"rank_score"`
}

// Search 按余弦距离召回相关页面（LIMIT 5，跨用户复用，不声明来源）。
func (s *Store) Search(ctx context.Context, vec []float32, limit int) ([]SearchItem, error) {
	if limit <= 0 || limit > 20 {
		limit = 5
	}
	rows, err := s.pool.Query(ctx, `
WITH cand AS (
    SELECT p.url_norm, p.title, p.content, p.expires_at,
           1 - (v.embedding <=> $1::vector) AS score
    FROM rag.retrieval_vectors v
    JOIN rag.vector_page_links l ON l.vector_id = v.id
    JOIN rag.web_pages p ON p.id = l.page_id
    WHERE v.embedding IS NOT NULL AND (p.expires_at IS NULL OR p.expires_at > now())
    ORDER BY v.embedding <=> $1::vector
    LIMIT 50
)
SELECT DISTINCT ON (url_norm) url_norm, title, content, expires_at, score
FROM cand ORDER BY url_norm, score DESC LIMIT $2`, vectorLiteral(vec), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SearchItem
	for rows.Next() {
		var it SearchItem
		if err := rows.Scan(&it.URLNorm, &it.Title, &it.Content, &it.ExpiresAt, &it.RankScore); err != nil {
			return nil, err
		}
		it.URL = it.URLNorm
		out = append(out, it)
	}
	return out, rows.Err()
}

// TouchHits 异步更新命中计数（失败不影响主路径）。
func (s *Store) TouchHits(ctx context.Context, urlNorms []string) {
	for _, u := range urlNorms {
		_, _ = s.pool.Exec(ctx, `
UPDATE rag.retrieval_vectors v SET hit_count = hit_count + 1, last_hit_at = now()
WHERE v.id IN (SELECT vector_id FROM rag.vector_page_links l JOIN rag.web_pages p ON p.id = l.page_id WHERE p.url_norm = $1)`, u)
	}
}

func hashOf(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func vectorLiteral(vec []float32) string {
	parts := make([]string, len(vec))
	for i, f := range vec {
		parts[i] = strconv.FormatFloat(float64(f), 'f', 6, 32)
	}
	return "[" + strings.Join(parts, ",") + "]"
}

func domainOf(raw string) string {
	i := strings.Index(raw, "://")
	if i < 0 {
		return ""
	}
	rest := raw[i+3:]
	if j := strings.IndexAny(rest, "/?#"); j >= 0 {
		rest = rest[:j]
	}
	if j := strings.Index(rest, ":"); j >= 0 {
		rest = rest[:j]
	}
	return strings.ToLower(rest)
}

var _ = errors.Is
var _ = fmt.Sprintf
var _ = pgx.ErrNoRows
