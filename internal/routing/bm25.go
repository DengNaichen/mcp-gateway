package routing

import (
	"cmp"
	"maps"
	"math"
	"slices"
	"strings"
	"unicode"
)

func isCJK(r rune) bool {
	// The prolonged sound mark belongs to both Japanese syllabaries.
	return r == 'ー' || unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul)
}

func tokenize(text string) []string {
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
	word := stem(strings.ToLower(raw))
	switch word {
	case "", "a", "an", "and", "are", "as", "at", "be", "by", "for", "from", "in", "is", "it", "of", "on", "or", "that", "the", "this", "to", "with", "into", "about", "your", "my", "our", "can", "please", "want", "need":
		return ""
	default:
		return word
	}
}

// stem applies a symmetric plural normalizer so singular and plural forms
// map to the same token without splitting related tool nouns like meeting/meetings
// or setting/settings.
func stem(word string) string {
	switch {
	case len(word) > 4 && strings.HasSuffix(word, "ies") &&
		!strings.HasSuffix(word, "kies") && !strings.HasSuffix(word, "vies"):
		return word[:len(word)-3] + "y"
	case len(word) > 4 && (strings.HasSuffix(word, "shes") ||
		strings.HasSuffix(word, "sses") || strings.HasSuffix(word, "xes") || strings.HasSuffix(word, "zzes") ||
		strings.HasSuffix(word, "iases") || strings.HasSuffix(word, "tuses") ||
		(strings.HasSuffix(word, "ches") && !strings.HasSuffix(word, "aches"))):
		return word[:len(word)-2]
	case len(word) > 3 && strings.HasSuffix(word, "s") && !strings.HasSuffix(word, "ss") &&
		!strings.HasSuffix(word, "ias") && !strings.HasSuffix(word, "is") &&
		!strings.HasSuffix(word, "os") && !strings.HasSuffix(word, "us"):
		return word[:len(word)-1]
	default:
		return word
	}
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
}

func indexBM25(tool Tool) bm25Document {
	local := tool.Name
	if i := strings.LastIndex(local, "__"); i >= 0 {
		local = local[i+2:]
	}
	doc := bm25Document{terms: map[string]bm25Term{}, localName: tokenize(local)}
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
	df := map[string]int{}
	totalLength := 0
	for i, tool := range tools {
		docs[i] = indexBM25(tool)
		totalLength += docs[i].descriptionLength
		for term := range docs[i].terms {
			df[term]++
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
		if df[term] == 0 || (len(tools) > 1 && df[term] == len(tools)) {
			continue
		}
		termWeight[term] = math.Log1p((float64(len(tools)-df[term]) + 0.5) / (float64(df[term]) + 0.5))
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
		index int
		score float64
		exact bool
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
		if score > 0 {
			hits = append(hits, hit{i, score, exact})
		}
	}
	slices.SortFunc(hits, func(a, b hit) int {
		if a.exact != b.exact {
			if a.exact {
				return -1
			}
			return 1
		}
		return cmp.Or(cmp.Compare(b.score, a.score), strings.Compare(tools[a.index].ID, tools[b.index].ID))
	})
	// When more than limit candidates tie at the top score (for example, a
	// mixed-language query that only matched one service's name across two
	// services), cutting at limit would drop tools alphabetically; trigger fallback.
	if len(hits) > limit && !hits[0].exact && hits[0].score == hits[limit].score {
		return nil
	}
	var result []Tool
	for _, h := range hits[:min(limit, len(hits))] {
		result = append(result, tools[h.index])
	}
	return result
}
