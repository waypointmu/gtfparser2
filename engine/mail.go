package engine

import (
	"time"

	"github.com/waypointmu/gtfparser2/v2/lang"
)

// Mail is the optional seam of an application that can watch mailboxes. The
// engine says which and how often; the application looks as it sees fit and
// answers with ReportMail. No files, or every 0, means do not watch.
type Mail interface {
	WatchMail(files []string, every time.Duration)
}

// ReportMail says which mailboxes hold new mail now: %nmail is their number,
// and each new one raises MAIL and shows its notice.
func (e *Engine) ReportMail(files []string) {
	defer e.direct("mail")()
	e.in.ReportMail(files)
}

var (
	_ lang.MailHost = bridge{}
	_ lang.MailHost = (*seamHost)(nil)
)

func (h *seamHost) WatchMail(files []string, every time.Duration) bool {
	if h.s.Mail == nil {
		return false
	}
	h.s.Mail.WatchMail(files, every)
	return true
}

func (b bridge) WatchMail(files []string, every time.Duration) bool {
	if h, ok := hostAs[lang.MailHost](b); ok { // the seams of Open
		return h.WatchMail(files, every)
	}
	h, ok := hostAs[Mail](b)
	if ok {
		h.WatchMail(files, every)
	}
	return ok
}
