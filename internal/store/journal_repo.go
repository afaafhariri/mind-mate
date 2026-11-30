package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/afaafhariri/mind-mate/internal/domain"
)

// CreateJournal inserts a new journal entry (transparently encrypted when vault is enabled).
func (s *Store) CreateJournal(j *domain.Journal) error {
	_, encrypted, err := s.activeCipher()
	if err != nil {
		return err
	}

	now := time.Now().UTC()
	if j.CreatedAt.IsZero() {
		j.CreatedAt = now
	}
	j.UpdatedAt = now

	triggersJSON, err := marshalTriggers(j.Triggers)
	if err != nil {
		return err
	}

	storedTopic, err := s.encryptField(j.Topic)
	if err != nil {
		return err
	}
	storedBody, err := s.encryptField(j.Body)
	if err != nil {
		return err
	}
	storedEmotion, err := s.encryptField(j.PrimaryEmotion)
	if err != nil {
		return err
	}
	storedTriggers, err := s.encryptField(triggersJSON)
	if err != nil {
		return err
	}

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	res, err := tx.Exec(`
		INSERT INTO journals (topic, body, mood_score, anxiety_level, sleep_quality, primary_emotion, triggers_json, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
	`,
		storedTopic, storedBody, j.MoodScore, j.AnxietyLevel, j.SleepQuality,
		storedEmotion, storedTriggers, j.CreatedAt.Format(time.RFC3339), j.UpdatedAt.Format(time.RFC3339),
	)
	if err != nil {
		return fmt.Errorf("insert journal: %w", err)
	}

	id, err := res.LastInsertId()
	if err != nil {
		return err
	}
	j.ID = id

	if !encrypted {
		triggersText := strings.Join(j.Triggers, " ")
		if _, err := tx.Exec(`
			INSERT INTO journals_fts (rowid, topic, body, primary_emotion, triggers_text)
			VALUES (?, ?, ?, ?, ?)
		`, j.ID, j.Topic, j.Body, j.PrimaryEmotion, triggersText); err != nil {
			return fmt.Errorf("insert fts: %w", err)
		}
	}

	return tx.Commit()
}

// UpdateJournal modifies an existing journal entry (transparently encrypted when vault is enabled).
func (s *Store) UpdateJournal(j *domain.Journal) error {
	_, encrypted, err := s.activeCipher()
	if err != nil {
		return err
	}

	j.UpdatedAt = time.Now().UTC()

	triggersJSON, err := marshalTriggers(j.Triggers)
	if err != nil {
		return err
	}

	storedTopic, err := s.encryptField(j.Topic)
	if err != nil {
		return err
	}
	storedBody, err := s.encryptField(j.Body)
	if err != nil {
		return err
	}
	storedEmotion, err := s.encryptField(j.PrimaryEmotion)
	if err != nil {
		return err
	}
	storedTriggers, err := s.encryptField(triggersJSON)
	if err != nil {
		return err
	}

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if !encrypted {
		var oldTopic, oldBody, oldEmotion, oldTriggersJSON string
		err = tx.QueryRow(`SELECT topic, body, primary_emotion, triggers_json FROM journals WHERE id = ?`, j.ID).
			Scan(&oldTopic, &oldBody, &oldEmotion, &oldTriggersJSON)
		if err != nil {
			return fmt.Errorf("load old journal for update: %w", err)
		}
		oldTriggers := unmarshalTriggers(oldTriggersJSON)

		if _, err := tx.Exec(`
			INSERT INTO journals_fts (journals_fts, rowid, topic, body, primary_emotion, triggers_text)
			VALUES ('delete', ?, ?, ?, ?, ?)
		`, j.ID, oldTopic, oldBody, oldEmotion, strings.Join(oldTriggers, " ")); err != nil {
			return fmt.Errorf("delete old fts: %w", err)
		}
	}

	if _, err := tx.Exec(`
		UPDATE journals
		SET topic = ?, body = ?, mood_score = ?, anxiety_level = ?, sleep_quality = ?,
		    primary_emotion = ?, triggers_json = ?, updated_at = ?
		WHERE id = ?
	`,
		storedTopic, storedBody, j.MoodScore, j.AnxietyLevel, j.SleepQuality,
		storedEmotion, storedTriggers, j.UpdatedAt.Format(time.RFC3339), j.ID,
	); err != nil {
		return fmt.Errorf("update journal: %w", err)
	}

	if !encrypted {
		if _, err := tx.Exec(`
			INSERT INTO journals_fts (rowid, topic, body, primary_emotion, triggers_text)
			VALUES (?, ?, ?, ?, ?)
		`, j.ID, j.Topic, j.Body, j.PrimaryEmotion, strings.Join(j.Triggers, " ")); err != nil {
			return fmt.Errorf("reinsert fts: %w", err)
		}
	}

	return tx.Commit()
}

// DeleteJournal removes a journal entry, its FTS5 entry (if unencrypted), and cascaded chunks.
func (s *Store) DeleteJournal(id int64) error {
	_, encrypted, err := s.activeCipher()
	if err != nil {
		return err
	}

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if !encrypted {
		var oldTopic, oldBody, oldEmotion, oldTriggersJSON string
		err = tx.QueryRow(`SELECT topic, body, primary_emotion, triggers_json FROM journals WHERE id = ?`, id).
			Scan(&oldTopic, &oldBody, &oldEmotion, &oldTriggersJSON)
		if err == sql.ErrNoRows {
			return nil
		}
		if err != nil {
			return err
		}
		oldTriggers := unmarshalTriggers(oldTriggersJSON)

		_, _ = tx.Exec(`
			INSERT INTO journals_fts (journals_fts, rowid, topic, body, primary_emotion, triggers_text)
			VALUES ('delete', ?, ?, ?, ?, ?)
		`, id, oldTopic, oldBody, oldEmotion, strings.Join(oldTriggers, " "))
	}

	if _, err := tx.Exec(`DELETE FROM journals WHERE id = ?`, id); err != nil {
		return fmt.Errorf("delete journal: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return err
	}

	s.removeJournalFromVectorCache(id)
	return nil
}

// GetJournal fetches and decrypts a single journal by ID.
func (s *Store) GetJournal(id int64) (*domain.Journal, error) {
	if _, _, err := s.activeCipher(); err != nil {
		return nil, err
	}

	row := s.db.QueryRow(`
		SELECT id, topic, body, mood_score, anxiety_level, sleep_quality,
		       primary_emotion, triggers_json, created_at, updated_at
		FROM journals
		WHERE id = ?
	`, id)
	j, err := s.scanJournal(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return j, err
}

// ListJournals returns decrypted journals sorted and optionally filtered by query.
func (s *Store) ListJournals(sortBy domain.SortOrder, query string) ([]domain.Journal, error) {
	_, encrypted, err := s.activeCipher()
	if err != nil {
		return nil, err
	}

	orderSQL := "created_at DESC, id DESC"
	switch sortBy {
	case domain.SortOldest:
		orderSQL = "created_at ASC, id ASC"
	case domain.SortAlphabetical:
		if !encrypted {
			orderSQL = "LOWER(topic) ASC, created_at DESC"
		}
	case domain.SortHighestMood:
		orderSQL = "mood_score DESC, created_at DESC"
	}

	q := strings.TrimSpace(query)
	var rows *sql.Rows

	if q == "" || encrypted {
		rows, err = s.db.Query(`
			SELECT id, topic, body, mood_score, anxiety_level, sleep_quality,
			       primary_emotion, triggers_json, created_at, updated_at
			FROM journals
			ORDER BY ` + orderSQL)
	} else {
		like := "%" + strings.ToLower(q) + "%"
		rows, err = s.db.Query(`
			SELECT id, topic, body, mood_score, anxiety_level, sleep_quality,
			       primary_emotion, triggers_json, created_at, updated_at
			FROM journals
			WHERE LOWER(topic) LIKE ? OR LOWER(body) LIKE ? OR LOWER(primary_emotion) LIKE ? OR LOWER(triggers_json) LIKE ?
			ORDER BY `+orderSQL, like, like, like, like)
	}
	if err != nil {
		return nil, fmt.Errorf("list journals: %w", err)
	}
	defer rows.Close()

	qLower := strings.ToLower(q)
	var result []domain.Journal
	for rows.Next() {
		j, scanErr := s.scanJournal(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		if encrypted && qLower != "" && !matchesJournalQuery(j, qLower) {
			continue
		}
		result = append(result, *j)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if encrypted && sortBy == domain.SortAlphabetical {
		sort.Slice(result, func(i, j int) bool {
			li := strings.ToLower(result[i].Topic)
			lj := strings.ToLower(result[j].Topic)
			if li != lj {
				return li < lj
			}
			return result[i].CreatedAt.After(result[j].CreatedAt)
		})
	}

	return result, nil
}

func matchesJournalQuery(j *domain.Journal, qLower string) bool {
	if strings.Contains(strings.ToLower(j.Topic), qLower) ||
		strings.Contains(strings.ToLower(j.Body), qLower) ||
		strings.Contains(strings.ToLower(j.PrimaryEmotion), qLower) {
		return true
	}
	for _, t := range j.Triggers {
		if strings.Contains(strings.ToLower(t), qLower) {
			return true
		}
	}
	return false
}

// ComputeAnalytics calculates 100% deterministic local mental wellbeing metrics for the dashboard.
func (s *Store) ComputeAnalytics(periodDays int) (*domain.AnalyticsSummary, error) {
	all, err := s.ListJournals(domain.SortOldest, "")
	if err != nil {
		return nil, err
	}

	summary := &domain.AnalyticsSummary{
		TotalJournals:     len(all),
		DailyActivity:     make(map[string]int),
		DailyMood:         make(map[string]float64),
		IndexedChunkCount: s.IndexedChunkCount(),
	}

	if len(all) == 0 {
		return summary, nil
	}

	now := time.Now()
	weekAgo := now.AddDate(0, 0, -7)
	var cutoff time.Time
	if periodDays > 0 {
		cutoff = now.AddDate(0, 0, -periodDays)
	}

	// Track per-day activity and mood for streaks, heatmap, and trend points.
	daySet := make(map[string]bool)
	dayMoodSum := make(map[string]float64)
	dayMoodCnt := make(map[string]int)

	type dayAgg struct {
		moodSum, anxSum, sleepSum float64
		moodCnt, anxCnt, sleepCnt int
		total                     int
	}
	periodDaysMap := make(map[string]*dayAgg)

	var totalMood, totalAnx, totalSleep float64
	var cntMood, cntAnx, cntSleep int

	emotionStats := make(map[string]*struct {
		cnt     int
		moodSum float64
		moodCnt int
	})
	triggerStats := make(map[string]*struct {
		cnt     int
		moodSum float64
		moodCnt int
	})

	var highSleepMoodSum, lowSleepMoodSum float64
	var highSleepCnt, lowSleepCnt int

	for _, j := range all {
		localDate := j.CreatedAt.Local()
		dateKey := localDate.Format("2006-01-02")
		daySet[dateKey] = true
		summary.DailyActivity[dateKey]++

		if j.MoodScore > 0 {
			dayMoodSum[dateKey] += float64(j.MoodScore)
			dayMoodCnt[dateKey]++
		}

		if !localDate.Before(weekAgo) {
			summary.ThisWeekCount++
		}

		inPeriod := cutoff.IsZero() || !localDate.Before(cutoff)
		if inPeriod {
			agg, ok := periodDaysMap[dateKey]
			if !ok {
				agg = &dayAgg{}
				periodDaysMap[dateKey] = agg
			}
			agg.total++
			if j.MoodScore > 0 {
				agg.moodSum += float64(j.MoodScore)
				agg.moodCnt++
				totalMood += float64(j.MoodScore)
				cntMood++
			}
			if j.AnxietyLevel > 0 {
				agg.anxSum += float64(j.AnxietyLevel)
				agg.anxCnt++
				totalAnx += float64(j.AnxietyLevel)
				cntAnx++
			}
			if j.SleepQuality > 0 {
				agg.sleepSum += float64(j.SleepQuality)
				agg.sleepCnt++
				totalSleep += float64(j.SleepQuality)
				cntSleep++
			}

			if j.MoodScore > 0 && j.SleepQuality > 0 {
				if j.SleepQuality >= 7 {
					highSleepMoodSum += float64(j.MoodScore)
					highSleepCnt++
				} else {
					lowSleepMoodSum += float64(j.MoodScore)
					lowSleepCnt++
				}
			}

			if emo := strings.TrimSpace(j.PrimaryEmotion); emo != "" {
				st, ok := emotionStats[emo]
				if !ok {
					st = &struct {
						cnt     int
						moodSum float64
						moodCnt int
					}{}
					emotionStats[emo] = st
				}
				st.cnt++
				if j.MoodScore > 0 {
					st.moodSum += float64(j.MoodScore)
					st.moodCnt++
				}
			}

			for _, trig := range j.Triggers {
				t := strings.TrimSpace(trig)
				if t == "" {
					continue
				}
				st, ok := triggerStats[t]
				if !ok {
					st = &struct {
						cnt     int
						moodSum float64
						moodCnt int
					}{}
					triggerStats[t] = st
				}
				st.cnt++
				if j.MoodScore > 0 {
					st.moodSum += float64(j.MoodScore)
					st.moodCnt++
				}
			}
		}
	}

	for k, sum := range dayMoodSum {
		if dayMoodCnt[k] > 0 {
			summary.DailyMood[k] = sum / float64(dayMoodCnt[k])
		}
	}

	if cntMood > 0 {
		summary.AvgMood = round1(totalMood / float64(cntMood))
	}
	if cntAnx > 0 {
		summary.AvgAnxiety = round1(totalAnx / float64(cntAnx))
	}
	if cntSleep > 0 {
		summary.AvgSleep = round1(totalSleep / float64(cntSleep))
	}

	// Build sorted trend points.
	dates := make([]string, 0, len(periodDaysMap))
	for d := range periodDaysMap {
		dates = append(dates, d)
	}
	sort.Strings(dates)
	for _, d := range dates {
		agg := periodDaysMap[d]
		pt := domain.TrendPoint{Date: d, Count: agg.total}
		if agg.moodCnt > 0 {
			pt.MoodScore = round1(agg.moodSum / float64(agg.moodCnt))
		}
		if agg.anxCnt > 0 {
			pt.AnxietyLevel = round1(agg.anxSum / float64(agg.anxCnt))
		}
		if agg.sleepCnt > 0 {
			pt.SleepQuality = round1(agg.sleepSum / float64(agg.sleepCnt))
		}
		summary.TrendPoints = append(summary.TrendPoints, pt)
	}

	// Calculate current and longest streaks.
	summary.CurrentStreak, summary.LongestStreak = calculateStreaks(daySet, now)

	// Rank emotions and triggers.
	for k, st := range emotionStats {
		avg := 0.0
		if st.moodCnt > 0 {
			avg = round1(st.moodSum / float64(st.moodCnt))
		}
		summary.TopEmotions = append(summary.TopEmotions, domain.LabelCount{
			Label: k, Count: st.cnt, AvgMood: avg,
		})
	}
	sort.Slice(summary.TopEmotions, func(i, j int) bool {
		if summary.TopEmotions[i].Count != summary.TopEmotions[j].Count {
			return summary.TopEmotions[i].Count > summary.TopEmotions[j].Count
		}
		return summary.TopEmotions[i].Label < summary.TopEmotions[j].Label
	})

	for k, st := range triggerStats {
		avg := 0.0
		if st.moodCnt > 0 {
			avg = round1(st.moodSum / float64(st.moodCnt))
		}
		summary.TopTriggers = append(summary.TopTriggers, domain.LabelCount{
			Label: k, Count: st.cnt, AvgMood: avg,
		})
	}
	sort.Slice(summary.TopTriggers, func(i, j int) bool {
		if summary.TopTriggers[i].Count != summary.TopTriggers[j].Count {
			return summary.TopTriggers[i].Count > summary.TopTriggers[j].Count
		}
		return summary.TopTriggers[i].Label < summary.TopTriggers[j].Label
	})

	// Deterministic, rule-based wellness notes (zero LLM).
	if highSleepCnt >= 2 && lowSleepCnt >= 2 {
		hi := round1(highSleepMoodSum / float64(highSleepCnt))
		lo := round1(lowSleepMoodSum / float64(lowSleepCnt))
		diff := round1(hi - lo)
		if diff >= 0.5 {
			summary.WellnessNotes = append(summary.WellnessNotes,
				fmt.Sprintf("On well-rested days (sleep ≥ 7), your average mood is %.1f/10 vs %.1f/10 (+%.1f).", hi, lo, diff))
		}
	}
	if len(summary.TopTriggers) > 0 {
		// Find lowest-mood and highest-mood triggers with at least 2 occurrences
		var best, hardest *domain.LabelCount
		for i := range summary.TopTriggers {
			t := &summary.TopTriggers[i]
			if t.Count < 2 || t.AvgMood == 0 {
				continue
			}
			if best == nil || t.AvgMood > best.AvgMood {
				best = t
			}
			if hardest == nil || t.AvgMood < hardest.AvgMood {
				hardest = t
			}
		}
		if best != nil && hardest != nil && best.Label != hardest.Label {
			summary.WellnessNotes = append(summary.WellnessNotes,
				fmt.Sprintf("Entries tagged #%s average %.1f/10 mood, while #%s averages %.1f/10.", best.Label, best.AvgMood, hardest.Label, hardest.AvgMood))
		}
	}
	if summary.CurrentStreak >= 3 {
		summary.WellnessNotes = append(summary.WellnessNotes,
			fmt.Sprintf("You're on a %d-day journaling streak — consistency builds self-awareness.", summary.CurrentStreak))
	}

	return summary, nil
}

func calculateStreaks(daySet map[string]bool, now time.Time) (current int, longest int) {
	if len(daySet) == 0 {
		return 0, 0
	}

	// Current streak: check today, or allow starting from yesterday if not yet journaled today.
	cursor := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	if !daySet[cursor.Format("2006-01-02")] {
		cursor = cursor.AddDate(0, 0, -1)
	}
	for daySet[cursor.Format("2006-01-02")] {
		current++
		cursor = cursor.AddDate(0, 0, -1)
	}

	// Longest streak across all history.
	days := make([]string, 0, len(daySet))
	for d := range daySet {
		days = append(days, d)
	}
	sort.Strings(days)

	run := 0
	var prev time.Time
	for i, d := range days {
		t, err := time.Parse("2006-01-02", d)
		if err != nil {
			continue
		}
		if i == 0 || t.Sub(prev) == 24*time.Hour {
			run++
		} else {
			run = 1
		}
		if run > longest {
			longest = run
		}
		prev = t
	}
	return current, longest
}

type rowScanner interface {
	Scan(dest ...any) error
}

func (s *Store) scanJournal(r rowScanner) (*domain.Journal, error) {
	var j domain.Journal
	var rawTopic, rawBody, rawEmotion, rawTriggersJSON, createdStr, updatedStr string
	if err := r.Scan(
		&j.ID, &rawTopic, &rawBody,
		&j.MoodScore, &j.AnxietyLevel, &j.SleepQuality,
		&rawEmotion, &rawTriggersJSON, &createdStr, &updatedStr,
	); err != nil {
		return nil, err
	}
	var err error
	if j.Topic, err = s.decryptField(rawTopic); err != nil {
		return nil, err
	}
	if j.Body, err = s.decryptField(rawBody); err != nil {
		return nil, err
	}
	if j.PrimaryEmotion, err = s.decryptField(rawEmotion); err != nil {
		return nil, err
	}
	decTriggers, err := s.decryptField(rawTriggersJSON)
	if err != nil {
		return nil, err
	}
	j.Triggers = unmarshalTriggers(decTriggers)
	j.CreatedAt = parseTimestamp(createdStr)
	j.UpdatedAt = parseTimestamp(updatedStr)
	return &j, nil
}

func marshalTriggers(triggers []string) (string, error) {
	if triggers == nil {
		triggers = []string{}
	}
	b, err := json.Marshal(triggers)
	return string(b), err
}

func unmarshalTriggers(raw string) []string {
	var out []string
	if raw == "" {
		return out
	}
	_ = json.Unmarshal([]byte(raw), &out)
	return out
}

func parseTimestamp(s string) time.Time {
	formats := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05",
	}
	for _, f := range formats {
		if t, err := time.Parse(f, s); err == nil {
			return t
		}
	}
	return time.Now().UTC()
}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}
