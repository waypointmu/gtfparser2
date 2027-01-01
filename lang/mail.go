package lang

// Mail. Looking for it is the application's work (MailHost): the engine tells
// it what scripts ask to have watched, and acts on what it reports.

import (
	"strings"
	"time"

	"github.com/waypointmu/gtfparser2/v2/perm"
)

// MailHost is a Host that can watch mailboxes. files is what scripts name
// (%TFMAILPATH, else %MAIL) and every is %maildelay; no files or 0 means do
// not watch. false: this application cannot.
type MailHost interface {
	WatchMail(files []string, every time.Duration) bool
}

const noMail = "% Mail checking is not supported on this platform."

type mailState struct {
	unread map[string]bool // as last reported
	count  int
	told   bool // noMail was said
}

// mailFiles are the words of %TFMAILPATH, where "\ " is a blank, else %MAIL.
func (in *Interp) mailFiles() []string {
	var out []string
	var b strings.Builder
	s := in.text("TFMAILPATH")
	for i := 0; i < len(s); i++ {
		switch {
		case s[i] == '\\' && i+1 < len(s):
			i++
			b.WriteByte(s[i])
		case s[i] == ' ' || s[i] == '\t':
			if b.Len() > 0 {
				out = append(out, b.String())
				b.Reset()
			}
		default:
			b.WriteByte(s[i])
		}
	}
	if b.Len() > 0 {
		out = append(out, b.String())
	}
	if m := in.text("MAIL"); len(out) == 0 && m != "" {
		out = []string{m}
	}
	return out
}

// watchMail tells the application what to watch. asked: a script wants it, so
// an application that cannot is said to, once.
func (in *Interp) watchMail(asked bool) {
	if h, ok := in.Host.(MailHost); ok {
		every := time.Duration(parseNumber(in.text("maildelay")).float() * float64(time.Second))
		if h.WatchMail(in.mailFiles(), max(every, 0)) {
			return
		}
	}
	if asked && !in.mail.told {
		in.mail.told = true
		in.warn(noMail)
	}
}

// mailSet passes a change of a mail variable on. who is nil for the host.
func (in *Interp) mailSet(who *perm.Principal, c *VarCell) {
	switch c.name {
	case "MAIL", "TFMAILPATH", "maildelay":
		in.watchMail(who != nil)
	}
}

// ReportMail is the application's word on which mailboxes hold new mail now.
// Their number is %nmail and what nmail() gives; each that was not in the last
// report raises MAIL.
func (in *Interp) ReportMail(files []string) {
	seen := make(map[string]bool, len(files))
	var arrived []string
	for _, f := range files {
		if !seen[f] && !in.mail.unread[f] {
			arrived = append(arrived, f)
		}
		seen[f] = true
	}
	in.mail.unread, in.mail.count = seen, len(seen)
	in.setGlobal(nil, in.varCell("nmail"), Int(int64(len(seen))), 0)
	for _, f := range arrived {
		in.FireHook(HookEvent{Name: "MAIL", Args: []string{f}})
	}
}
