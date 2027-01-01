package engine

import "github.com/waypointmu/gtfparser2/v2/lang"

// The translation seam. The engine translates nothing: an application may, and
// scripts then use op_translate() with /await or /async.

type (
	TranslateRequest = lang.TranslateRequest
	AddedLine        = lang.AddedLine
)

// Translator translates for scripts. Translate must not block: the answer is
// given later, or at once, with CompleteTranslation on the engine's goroutine.
// CancelTranslation says it is no longer wanted. Text typed while input is
// secret is never given to it.
type Translator interface {
	Translate(TranslateRequest) error
	CancelTranslation(id int)
}

// CompleteTranslation ends request id with the translated text, or with what
// went wrong. It reports false if the request is over. Then NextDue says when
// to run what waited.
func (e *Engine) CompleteTranslation(id int, text string, err error) bool {
	defer e.direct("translation")()
	if err != nil {
		e.in.TranslationFailed(err)
		return e.in.CompleteOpData(id, "error", "")
	}
	return e.in.CompleteOpData(id, "", text)
}

// label is a line as a task list may show it.
func (e *Engine) label(line string) string {
	if e.in.SecretInput() {
		return ""
	}
	return line
}
