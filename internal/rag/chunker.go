package rag

import (
	"fmt"
	"strings"
)

const (
	defaultChunkSize    = 850
	defaultChunkOverlap = 120
)

// ChunkJournal splits a journal topic and body into overlapping semantic chunks.
func ChunkJournal(topic, body string) []string {
	topic = strings.TrimSpace(topic)
	body = strings.TrimSpace(body)
	if topic == "" && body == "" {
		return nil
	}

	header := ""
	if topic != "" {
		header = fmt.Sprintf("Topic: %s\n", topic)
	}

	if len(body) <= defaultChunkSize {
		return []string{strings.TrimSpace(header + body)}
	}

	paragraphs := splitParagraphs(body)
	var chunks []string
	var cur strings.Builder

	flush := func() {
		text := strings.TrimSpace(cur.String())
		if text != "" {
			chunks = append(chunks, strings.TrimSpace(header+text))
		}
	}

	for _, p := range paragraphs {
		if len(p) > defaultChunkSize {
			// Flush current buffer first, then slice long paragraph with overlap.
			if cur.Len() > 0 {
				flush()
				cur.Reset()
			}
			for _, slice := range sliceWithOverlap(p, defaultChunkSize, defaultChunkOverlap) {
				chunks = append(chunks, strings.TrimSpace(header+slice))
			}
			continue
		}

		if cur.Len() > 0 && cur.Len()+len(p)+2 > defaultChunkSize {
			prev := cur.String()
			flush()
			cur.Reset()
			if overlap := tailOverlap(prev, defaultChunkOverlap); overlap != "" {
				cur.WriteString(overlap)
				cur.WriteString("\n\n")
			}
		}

		if cur.Len() > 0 {
			cur.WriteString("\n\n")
		}
		cur.WriteString(p)
	}

	if cur.Len() > 0 {
		flush()
	}

	return chunks
}

func splitParagraphs(s string) []string {
	normalized := strings.ReplaceAll(s, "\r\n", "\n")
	raw := strings.Split(normalized, "\n\n")
	out := make([]string, 0, len(raw))
	for _, p := range raw {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func sliceWithOverlap(text string, size, overlap int) []string {
	runes := []rune(text)
	if len(runes) <= size {
		return []string{text}
	}
	var out []string
	step := size - overlap
	if step <= 0 {
		step = size
	}
	for start := 0; start < len(runes); start += step {
		end := start + size
		if end > len(runes) {
			end = len(runes)
		}
		out = append(out, strings.TrimSpace(string(runes[start:end])))
		if end == len(runes) {
			break
		}
	}
	return out
}

func tailOverlap(s string, maxChars int) string {
	runes := []rune(strings.TrimSpace(s))
	if len(runes) <= maxChars {
		return string(runes)
	}
	tail := string(runes[len(runes)-maxChars:])
	if idx := strings.IndexByte(tail, ' '); idx > 0 && idx < len(tail)-1 {
		return strings.TrimSpace(tail[idx+1:])
	}
	return strings.TrimSpace(tail)
}
