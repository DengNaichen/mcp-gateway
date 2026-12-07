package routing

import (
	"cmp"
	"maps"
	"math"
	"slices"
	"strings"
	"unicode"

	"github.com/blevesearch/snowballstem"
	"github.com/blevesearch/snowballstem/english"
)

func isCJK(r rune) bool {
	// The prolonged sound mark belongs to both Japanese syllabaries.
	return r == 'ー' || unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul)
}

func tokenize(text string) []string {
	return tokenizeExcept(text, nil)
}

// Skip a known service name as a single word, before emitting its camel-case
// parts. Otherwise GitHub can still match "git" and "hub" after filtering "github".
func tokenizeExcept(text string, excluded map[string]bool) []string {
	runes := []rune(text)
	var tokens []string
	for i := 0; i < len(runes); {
		r := runes[i]
		if isCJK(r) {
			i++
			for {
				tokens = append(tokens, string(runes[i-1]))
				if i == len(runes) || !isCJK(runes[i]) {
					break
				}
				tokens = append(tokens, string(runes[i-1:i+1]))
				i++
			}
			continue
		}
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			i++
			continue
		}
		wordStart := i
		for i < len(runes) {
			next := runes[i]
			if isCJK(next) ||
				(!unicode.IsLetter(next) && !unicode.IsDigit(next) && !unicode.IsMark(next)) {
				break
			}
			i++
		}
		wordRunes := runes[wordStart:i]
		if len(excluded) > 0 && excluded[normalizeToken(string(wordRunes))] {
			continue
		}
		parts := 0
		for segStart := 0; segStart < len(wordRunes); {
			segEnd := segStart + 1
			for segEnd < len(wordRunes) {
				next := wordRunes[segEnd]
				// Split before S in both runtimeServer and HTTPServer.
				if unicode.IsUpper(next) && (unicode.IsLower(wordRunes[segEnd-1]) || unicode.IsDigit(wordRunes[segEnd-1]) ||
					(segEnd-segStart >= 2 && segEnd+1 < len(wordRunes) && unicode.IsLower(wordRunes[segEnd+1]))) {
					break
				}
				segEnd++
			}
			parts++
			if tok := normalizeToken(string(wordRunes[segStart:segEnd])); tok != "" {
				tokens = append(tokens, tok)
			}
			segStart = segEnd
		}
		// Keep the joined lowercase form for PascalCase/camelCase product names
		// (e.g. GitHub -> github, PostgreSQL -> postgresql, OpenAPI -> openapi).
		if parts >= 2 {
			if joined := normalizeToken(string(wordRunes)); joined != "" {
				tokens = append(tokens, joined)
			}
		}
	}
	return tokens
}

func normalizeToken(raw string) string {
	word := strings.ToLower(raw)
	switch word {
	case "", "a", "an", "and", "are", "as", "at", "be", "by", "for", "from", "in", "is", "it", "of", "on", "or", "that", "the", "this", "to", "with", "into", "about", "your", "my", "our", "can", "please", "want", "need":
		return ""
	}
	return stem(word)
}

// stem normalizes ASCII English words with the Snowball (Porter2) stemmer so
// plurals and verb inflections (e.g. deploy/deployed/deploying, query/queries)
// converge without hand-maintained suffix tables.
func stem(word string) string {
	if len(word) < 3 || !isASCIILowerLetters(word) {
		return word
	}
	env := snowballstem.NewEnv(word)
	english.Stem(env)
	return env.Current()
}

func isASCIILowerLetters(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 'a' || s[i] > 'z' {
			return false
		}
	}
	return true
}

// schemaPropertyNames reads two levels of properties, including local definitions.
// Visit shallower nodes first so a shared definition gets its full depth budget.
func schemaPropertyNames(schema map[string]any) []string {
	const maxNames = 64
	var names []string
	seen := map[string]bool{}
	visitedRefs := map[string]bool{}
	level := []map[string]any{schema}
	for range 2 {
		var children []map[string]any
		for _, node := range level {
			for node != nil {
				properties, _ := node["properties"].(map[string]any)
				for _, name := range parameterNames(node) {
					if !seen[name] {
						seen[name] = true
						names = append(names, name)
						if len(names) == maxNames {
							return names
						}
					}
					if child, ok := properties[name].(map[string]any); ok {
						children = append(children, child)
					}
				}
				ref, _ := node["$ref"].(string)
				if visitedRefs[ref] || !(strings.HasPrefix(ref, "#/$defs/") || strings.HasPrefix(ref, "#/definitions/")) {
					break
				}
				visitedRefs[ref] = true
				node = schema
				for part := range strings.SplitSeq(ref[2:], "/") {
					key := strings.ReplaceAll(strings.ReplaceAll(part, "~1", "/"), "~0", "~")
					node, _ = node[key].(map[string]any)
				}
			}
		}
		level = children
	}
	return names
}

type bm25Term struct {
	fieldWeight      float64
	descriptionCount int
}

type bm25Document struct {
	terms             map[string]bm25Term
	descriptionLength int
	localName         []string
	descriptionLead   []string
}

// BM25Index stores the tokenized documents for one immutable catalog.
// Its methods accept subsets of those same tool definitions.
type BM25Index struct {
	documents map[string]bm25Document
}

func NewBM25Index(tools []Tool) *BM25Index {
	idx := &BM25Index{documents: make(map[string]bm25Document, len(tools))}
	for _, tool := range tools {
		if _, exists := idx.documents[tool.ID]; exists {
			// A standalone registry can contain duplicate IDs. Their distinct
			// documents cannot be addressed by ID alone.
			idx.documents[tool.ID] = bm25Document{}
			continue
		}
		idx.documents[tool.ID] = indexBM25(tool)
	}
	return idx
}

func indexBM25(tool Tool) bm25Document {
	local := tool.Name
	if i := strings.LastIndex(local, "__"); i >= 0 {
		local = local[i+2:]
	}
	lead, _, _ := strings.Cut(tool.Description, ".")
	lead, _, _ = strings.Cut(lead, "\n")
	doc := bm25Document{terms: map[string]bm25Term{}, localName: tokenize(local), descriptionLead: tokenize(lead)}
	addField := func(value string, weight float64) {
		seen := map[string]bool{}
		for _, term := range tokenize(value) {
			if !seen[term] {
				entry := doc.terms[term]
				entry.fieldWeight += weight
				doc.terms[term] = entry
				seen[term] = true
			}
		}
	}
	addField(tool.Name+" "+tool.ID, 3)
	addField(strings.Join(tool.Tags, " "), 2)
	addField(tool.ServerID, 1.5)
	addField(strings.Join(schemaPropertyNames(tool.InputSchema), " "), 0.35)
	for _, term := range tokenize(tool.Description) {
		entry := doc.terms[term]
		entry.descriptionCount++
		doc.terms[term] = entry
		doc.descriptionLength++
	}
	return doc
}

// RecallBM25 ranks the eligible tools for this request. Only descriptions use
// length normalization. Field presence elsewhere counts once per query term.
func RecallBM25(req Request, tools []Tool, limit int) []Tool {
	return (*BM25Index)(nil).Recall(req, tools, limit)
}

// Recall ranks a subset of the indexed catalog. A nil index builds documents
// for the request, as in RecallBM25.
func (idx *BM25Index) Recall(req Request, tools []Tool, limit int) []Tool {
	return idx.recall(req, tools, limit, nil)
}

func (idx *BM25Index) recall(req Request, tools []Tool, limit int, local *localQuery) []Tool {
	if limit <= 0 || len(tools) == 0 {
		return nil
	}
	weights := map[string]float64{}
	contextRunes := []rune(req.Context)
	for _, term := range tokenize(string(contextRunes[:min(len(contextRunes), 512)])) {
		weights[term] = 0.3
	}
	for _, term := range tokenize(req.Intent) {
		weights[term] = 1
	}
	query := slices.Sorted(maps.Keys(weights)) // stable floating-point addition order
	docs := make([]bm25Document, len(tools))
	df := make(map[string]int, len(query))
	totalLength := 0
	for i, tool := range tools {
		var doc bm25Document
		if idx != nil {
			doc = idx.documents[tool.ID]
		}
		if doc.terms == nil {
			doc = indexBM25(tool)
		}
		docs[i] = doc
		totalLength += doc.descriptionLength
		if len(query) > len(doc.terms) {
			for term := range doc.terms {
				if weights[term] != 0 {
					df[term]++
				}
			}
			continue
		}
		for _, term := range query {
			if _, ok := doc.terms[term]; ok {
				df[term]++
			}
		}
	}
	avgLength := float64(totalLength) / float64(len(tools))
	if avgLength == 0 {
		avgLength = 1
	}
	termWeight := map[string]float64{}
	intentIDF, contextIDF := 0.0, 0.0
	for _, term := range query {
		// Terms missing from every tool or present in every candidate (such as
		// the service ID in a single-service pool) carry no discriminating power
		// and must not suppress fallback.
		frequency := df[term]
		if frequency == 0 || (len(tools) > 1 && frequency == len(tools)) {
			continue
		}
		termWeight[term] = math.Log1p((float64(len(tools)-frequency) + 0.5) / (float64(frequency) + 0.5))
		if weights[term] == 1 {
			intentIDF += termWeight[term]
		} else {
			contextIDF += termWeight[term]
		}
	}
	intent := strings.TrimSpace(req.Intent)
	hasExactIntent := false
	if intent != "" {
		for _, tool := range tools {
			if strings.EqualFold(intent, tool.Name) || strings.EqualFold(intent, tool.ID) {
				hasExactIntent = true
				break
			}
		}
	}
	// Do not let context-only terms or uniform service tokens suppress fallback
	// when the intent itself has no discriminating lexical match.
	if intentIDF == 0 && !hasExactIntent {
		return nil
	}
	// Scale verbose context as a group, preserving the ranking of context
	// matches while giving the intent the larger share of the query weight.
	contextScale := 1.0
	if intentIDF > 0 && contextIDF > intentIDF {
		contextScale = intentIDF / contextIDF
	}
	for _, term := range query {
		if weights[term] != 1 {
			termWeight[term] *= weights[term] * contextScale
		}
	}
	type hit struct {
		index     int
		score     float64
		exact     bool
		operation bool
	}
	var hits []hit
	for i, doc := range docs {
		const k1, b = 1.2, 0.75
		norm := k1 * (1 - b + b*float64(doc.descriptionLength)/avgLength)
		score := 0.0
		for _, term := range query {
			w := termWeight[term]
			if w == 0 {
				continue
			}
			entry := doc.terms[term]
			tf := float64(entry.descriptionCount)
			score += w * (entry.fieldWeight + tf*(k1+1)/(tf+norm))
		}
		fullName := len(doc.localName) > 0
		for _, term := range doc.localName {
			if weights[term] != 1 {
				fullName = false
				break
			}
		}
		if fullName && intentIDF > 0 {
			score += intentIDF
		}
		exact := intent != "" && (strings.EqualFold(intent, tools[i].Name) || strings.EqualFold(intent, tools[i].ID))
		if exact {
			score++ // An exact identifier can consist entirely of stop words.
		}
		if score > 0 && (local == nil || exact || local.subjectMatch(doc)) {
			hits = append(hits, hit{index: i, score: score, exact: exact,
				operation: local != nil && local.operationMatch(doc)})
		}
	}
	slices.SortFunc(hits, func(a, b hit) int {
		if a.exact != b.exact {
			if a.exact {
				return -1
			}
			return 1
		}
		if a.operation != b.operation {
			if a.operation {
				return -1
			}
			return 1
		}
		return cmp.Or(cmp.Compare(b.score, a.score), strings.Compare(tools[a.index].ID, tools[b.index].ID))
	})
	// When more than limit candidates tie at the top score (for example, a
	// mixed-language query that only matched one service's name across two
	// services), cutting at limit would drop tools alphabetically; trigger fallback.
	if len(hits) > limit && !hits[0].exact && hits[0].operation == hits[limit].operation && hits[0].score == hits[limit].score {
		return nil
	}
	var result []Tool
	for _, h := range hits[:min(limit, len(hits))] {
		result = append(result, tools[h.index])
	}
	return result
}
