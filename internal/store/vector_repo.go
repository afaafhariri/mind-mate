package store

import (
	"encoding/binary"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/afaafhariri/mind-mate/internal/domain"
)

// ReplaceJournalChunks atomically replaces all vector chunks for a journal and updates the RAM cache.
func (s *Store) ReplaceJournalChunks(journalID int64, chunks []domain.JournalChunk) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`DELETE FROM journal_chunks WHERE journal_id = ?`, journalID); err != nil {
		return fmt.Errorf("clear old chunks: %w", err)
	}

	now := time.Now().UTC().Format(time.RFC3339)
	for i, ch := range chunks {
		blob := encodeFloat32Slice(ch.Embedding)
		if _, err := tx.Exec(`
			INSERT INTO journal_chunks (journal_id, chunk_index, content, embedding, created_at)
			VALUES (?, ?, ?, ?, ?)
		`, journalID, i, ch.Content, blob, now); err != nil {
			return fmt.Errorf("insert chunk %d: %w", i, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return err
	}

	return s.ReloadVectorCache()
}

// ReloadVectorCache loads all journal embeddings into memory for sub-millisecond cosine search.
func (s *Store) ReloadVectorCache() error {
	rows, err := s.db.Query(`
		SELECT c.id, c.journal_id, j.topic, j.created_at, j.mood_score, j.primary_emotion, c.content, c.embedding
		FROM journal_chunks c
		JOIN journals j ON j.id = c.journal_id
	`)
	if err != nil {
		return err
	}
	defer rows.Close()

	var loaded []cachedVector
	for rows.Next() {
		var cv cachedVector
		var createdStr string
		var blob []byte
		if err := rows.Scan(
			&cv.ChunkID, &cv.JournalID, &cv.JournalTopic, &createdStr,
			&cv.MoodScore, &cv.Emotion, &cv.Content, &blob,
		); err != nil {
			return err
		}
		cv.JournalDate = parseTimestamp(createdStr).Unix()
		cv.Embedding = decodeFloat32Slice(blob)
		cv.Norm = vectorNorm(cv.Embedding)
		loaded = append(loaded, cv)
	}
	if err := rows.Err(); err != nil {
		return err
	}

	s.vecMu.Lock()
	s.vecCache = loaded
	s.vecMu.Unlock()
	return nil
}

func (s *Store) removeJournalFromVectorCache(journalID int64) {
	s.vecMu.Lock()
	defer s.vecMu.Unlock()
	filtered := s.vecCache[:0]
	for _, cv := range s.vecCache {
		if cv.JournalID != journalID {
			filtered = append(filtered, cv)
		}
	}
	s.vecCache = filtered
}

// IndexedChunkCount returns the total number of embedded chunks ready for RAG search.
func (s *Store) IndexedChunkCount() int {
	s.vecMu.RLock()
	defer s.vecMu.RUnlock()
	return len(s.vecCache)
}

// UnindexedJournalIDs returns journals that currently have no chunks stored.
func (s *Store) UnindexedJournalIDs() ([]int64, error) {
	rows, err := s.db.Query(`
		SELECT j.id
		FROM journals j
		LEFT JOIN journal_chunks c ON c.journal_id = j.id
		WHERE c.id IS NULL
		ORDER BY j.created_at DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// HybridSearch combines exact in-memory vector cosine similarity with SQLite FTS5 BM25
// using Reciprocal Rank Fusion (RRF). Works gracefully even if queryEmbedding is nil.
func (s *Store) HybridSearch(queryText string, queryEmbedding []float32, topK int) ([]domain.RetrievedChunk, error) {
	if topK <= 0 {
		topK = 6
	}

	const rrfK = 60.0

	type candidate struct {
		chunk domain.RetrievedChunk
		score float64
	}
	byJournal := make(map[int64]*candidate)

	// 1. Vector cosine ranking over cached chunks.
	if len(queryEmbedding) > 0 {
		qNorm := vectorNorm(queryEmbedding)
		if qNorm > 0 {
			type scored struct {
				cv  cachedVector
				sim float64
			}
			s.vecMu.RLock()
			scoredList := make([]scored, 0, len(s.vecCache))
			for _, cv := range s.vecCache {
				if len(cv.Embedding) != len(queryEmbedding) || cv.Norm == 0 {
					continue
				}
				sim := dotProduct(queryEmbedding, cv.Embedding) / (qNorm * cv.Norm)
				scoredList = append(scoredList, scored{cv: cv, sim: sim})
			}
			s.vecMu.RUnlock()

			sort.Slice(scoredList, func(i, j int) bool {
				return scoredList[i].sim > scoredList[j].sim
			})

			limit := topK * 3
			if limit > len(scoredList) {
				limit = len(scoredList)
			}
			for rank, item := range scoredList[:limit] {
				rrf := 1.0 / (rrfK + float64(rank+1))
				// Boost slightly by raw cosine similarity so clearly relevant memories rise to the top.
				if item.sim > 0 {
					rrf += item.sim * 0.02
				}
				existing, ok := byJournal[item.cv.JournalID]
				if !ok || rrf > existing.score {
					byJournal[item.cv.JournalID] = &candidate{
						chunk: domain.RetrievedChunk{
							JournalID:    item.cv.JournalID,
							JournalTopic: item.cv.JournalTopic,
							JournalDate:  time.Unix(item.cv.JournalDate, 0).UTC(),
							MoodScore:    item.cv.MoodScore,
							Emotion:      item.cv.Emotion,
							Content:      item.cv.Content,
						},
						score: rrf,
					}
				}
			}
		}
	}

	// 2. SQLite FTS5 BM25 keyword ranking.
	ftsQuery := sanitizeFTSQuery(queryText)
	if ftsQuery != "" {
		rows, err := s.db.Query(`
			SELECT j.id, j.topic, j.body, j.mood_score, j.primary_emotion, j.created_at
			FROM journals_fts f
			JOIN journals j ON j.id = f.rowid
			WHERE journals_fts MATCH ?
			ORDER BY bm25(journals_fts)
			LIMIT ?
		`, ftsQuery, topK*2)
		if err == nil {
			rank := 0
			for rows.Next() {
				var id int64
				var topic, body, emotion, createdStr string
				var mood int
				if scanErr := rows.Scan(&id, &topic, &body, &mood, &emotion, &createdStr); scanErr != nil {
					continue
				}
				rrf := 1.0 / (rrfK + float64(rank+1))
				if existing, ok := byJournal[id]; ok {
					existing.score += rrf
				} else {
					snippet := body
					if len(snippet) > 900 {
						snippet = snippet[:900] + "..."
					}
					byJournal[id] = &candidate{
						chunk: domain.RetrievedChunk{
							JournalID:    id,
							JournalTopic: topic,
							JournalDate:  parseTimestamp(createdStr),
							MoodScore:    mood,
							Emotion:      emotion,
							Content:      snippet,
						},
						score: rrf,
					}
				}
				rank++
			}
			rows.Close()
		}
	}

	// 3. Fallback: if nothing matched (e.g., general question like "how was my week?"), return recent journals.
	if len(byJournal) == 0 {
		recent, err := s.ListJournals(domain.SortNewest, "")
		if err == nil {
			limit := topK
			if limit > len(recent) {
				limit = len(recent)
			}
			out := make([]domain.RetrievedChunk, 0, limit)
			for _, j := range recent[:limit] {
				content := j.Body
				if len(content) > 900 {
					content = content[:900] + "..."
				}
				out = append(out, domain.RetrievedChunk{
					JournalID:    j.ID,
					JournalTopic: j.Topic,
					JournalDate:  j.CreatedAt,
					MoodScore:    j.MoodScore,
					Emotion:      j.PrimaryEmotion,
					Content:      content,
					Score:        0.01,
				})
			}
			return out, nil
		}
	}

	results := make([]domain.RetrievedChunk, 0, len(byJournal))
	for _, c := range byJournal {
		c.chunk.Score = c.score
		results = append(results, c.chunk)
	}
	sort.Slice(results, func(i, j int) bool {
		return results[i].Score > results[j].Score
	})
	if len(results) > topK {
		results = results[:topK]
	}
	return results, nil
}

func sanitizeFTSQuery(raw string) string {
	// Keep alphanumeric words and join with OR for forgiving FTS5 matching.
	var terms []string
	var cur strings.Builder
	for _, r := range strings.ToLower(raw) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			cur.WriteRune(r)
		} else if cur.Len() > 0 {
			word := cur.String()
			if len(word) >= 2 && !isStopWord(word) {
				terms = append(terms, `"`+word+`"`)
			}
			cur.Reset()
		}
	}
	if cur.Len() > 0 {
		word := cur.String()
		if len(word) >= 2 && !isStopWord(word) {
			terms = append(terms, `"`+word+`"`)
		}
	}
	if len(terms) == 0 {
		return ""
	}
	return strings.Join(terms, " OR ")
}

func isStopWord(w string) bool {
	switch w {
	case "the", "and", "for", "with", "that", "this", "from", "have", "was", "were",
		"are", "about", "what", "when", "where", "how", "did", "does", "my", "me", "you", "your":
		return true
	}
	return false
}

func encodeFloat32Slice(vec []float32) []byte {
	buf := make([]byte, len(vec)*4)
	for i, v := range vec {
		binary.LittleEndian.PutUint32(buf[i*4:], math.Float32bits(v))
	}
	return buf
}

func decodeFloat32Slice(buf []byte) []float32 {
	if len(buf)%4 != 0 {
		return nil
	}
	n := len(buf) / 4
	out := make([]float32, n)
	for i := 0; i < n; i++ {
		out[i] = math.Float32frombits(binary.LittleEndian.Uint32(buf[i*4:]))
	}
	return out
}

func dotProduct(a, b []float32) float64 {
	var sum float64
	for i := range a {
		sum += float64(a[i]) * float64(b[i])
	}
	return sum
}

func vectorNorm(v []float32) float64 {
	var sum float64
	for _, x := range v {
		sum += float64(x) * float64(x)
	}
	return math.Sqrt(sum)
}
