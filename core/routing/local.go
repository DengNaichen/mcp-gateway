package routing

import "slices"

type requestedOperation struct{ action, subject string }

type localQuery struct {
	subjects    []string
	operations  []requestedOperation
	actionSeen  bool
	serviceOnly bool
}

func describeLocalQuery(intent string, tools []Tool) localQuery {
	serviceTerms := make(map[string]bool)
	services := make(map[string]bool)
	for _, tool := range tools {
		if !services[tool.ServerID] {
			services[tool.ServerID] = true
			for _, term := range tokenize(tool.ServerID) {
				serviceTerms[term] = true
			}
		}
	}

	var query localQuery
	var action string
	for _, term := range tokenizeExcept(intent, serviceTerms) {
		if isActionWord(term) {
			query.actionSeen = true
			action = term
			continue
		}
		query.subjects = append(query.subjects, term)
		if action != "" {
			query.operations = append(query.operations, requestedOperation{action, term})
			action = ""
		}
	}
	if query.actionSeen && len(query.subjects) == 0 {
		query.serviceOnly = slices.ContainsFunc(tokenize(intent), func(term string) bool { return serviceTerms[term] })
	}
	return query
}

// The same action word appears across otherwise unrelated capabilities. A
// local selection needs a subject from the intent or an exact tool identifier.
func isActionWord(term string) bool {
	switch term {
	case "add", "check", "creat", "delet", "edit", "execut", "fetch", "find", "get", "list",
		"make", "open", "post", "read", "remov", "retriev", "run", "search", "send", "set",
		"show", "updat", "use", "view", "write":
		return true
	}
	return false
}

func (q localQuery) subjectMatch(doc bm25Document) bool {
	return slices.ContainsFunc(q.subjects, func(term string) bool {
		_, ok := doc.terms[term]
		return ok
	})
}

func (q localQuery) operationMatch(doc bm25Document) bool {
	return slices.ContainsFunc(q.operations, func(op requestedOperation) bool {
		return (slices.Contains(doc.localName, op.action) || slices.Contains(doc.descriptionLead, op.action)) &&
			(slices.Contains(doc.localName, op.subject) || slices.Contains(doc.descriptionLead, op.subject))
	})
}
