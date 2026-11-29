package domain

import "time"

// SortOrder defines journal list ordering options.
type SortOrder string

const (
	SortNewest       SortOrder = "newest"
	SortOldest       SortOrder = "oldest"
	SortAlphabetical SortOrder = "alpha"
	SortHighestMood  SortOrder = "mood_desc"
)

// Journal represents a daily journal entry with manual mindful check-in metrics.
type Journal struct {
	ID             int64     `json:"id"`
	Topic          string    `json:"topic"`
	Body           string    `json:"body"`
	MoodScore      int       `json:"mood_score"`      // 1-10 (0 = unset)
	AnxietyLevel   int       `json:"anxiety_level"`   // 1-10 (0 = unset)
	SleepQuality   int       `json:"sleep_quality"`   // 1-10 (0 = unset)
	PrimaryEmotion string    `json:"primary_emotion"` // e.g., "calm", "grateful", "anxious"
	Triggers       []string  `json:"triggers"`        // e.g., ["work", "sleep", "social"]
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// JournalChunk stores a text chunk of a journal and its vector embedding for RAG.
type JournalChunk struct {
	ID         int64
	JournalID  int64
	ChunkIndex int
	Content    string
	Embedding  []float32
	CreatedAt  time.Time
}

// RetrievedChunk represents a ranked chunk returned by hybrid RAG search.
type RetrievedChunk struct {
	JournalID    int64
	JournalTopic string
	JournalDate  time.Time
	MoodScore    int
	Emotion      string
	Content      string
	Score        float64
}

// Citation links an AI RAG answer back to a specific journal entry.
type Citation struct {
	Index     int
	JournalID int64
	Topic     string
	Date      string
	Snippet   string
}

// ChatMessage is a single turn in the RAG conversation.
type ChatMessage struct {
	Role      string // "user" or "assistant"
	Content   string
	Citations []Citation
	Timestamp time.Time
}

// TrendPoint holds a single day's averaged check-in metrics for dashboard charts.
type TrendPoint struct {
	Date         string // YYYY-MM-DD
	MoodScore    float64
	AnxietyLevel float64
	SleepQuality float64
	Count        int
}

// LabelCount tracks frequency of emotions or triggers.
type LabelCount struct {
	Label   string
	Count   int
	AvgMood float64
}

// AnalyticsSummary aggregates deterministic local mental wellbeing metrics.
type AnalyticsSummary struct {
	TotalJournals     int
	ThisWeekCount     int
	CurrentStreak     int
	LongestStreak     int
	AvgMood           float64
	AvgAnxiety        float64
	AvgSleep          float64
	TopEmotions       []LabelCount
	TopTriggers       []LabelCount
	DailyActivity     map[string]int // YYYY-MM-DD -> entry count
	DailyMood         map[string]float64
	TrendPoints       []TrendPoint
	WellnessNotes     []string // Deterministic observations (e.g. sleep vs mood)
	IndexedChunkCount int
}

// DefaultEmotions provides quick-select mindful emotion tags.
var DefaultEmotions = []string{
	"calm",
	"grateful",
	"happy",
	"energized",
	"reflective",
	"neutral",
	"tired",
	"stressed",
	"anxious",
	"sad",
	"overwhelmed",
}

// DefaultTriggers provides quick-select common wellbeing triggers.
var DefaultTriggers = []string{
	"work",
	"sleep",
	"exercise",
	"social",
	"family",
	"health",
	"finances",
	"nature",
	"focus",
	"rest",
}
