package engine

import (
	"strconv"
	"strings"
)

// The report option: nvi's line-change report (common/msg.c mod_rpt). The
// commands that change whole lines count them as they go, in sp->rptlines;
// when the command is done the counts are reported, "6 lines deleted" or
// "3 lines added; 3 lines deleted", once there are more than 'report' of
// them, and cleared either way.
//
// The counts are kept where nvi keeps them, which is not in the line store
// but in the operations: common/delete.c del (lines deleted), common/put.c
// put (lines added, and the line a characterwise put changes), the undo log
// (common/log.c: every line undo or redo adds, deletes or changes),
// ex/ex_subst.c (lines changed, and the lines a split adds), ex/ex_filter.c
// (the lines a filter reads), ex/ex_move.c (moved), ex/ex_join.c (joined),
// ex/ex_shift.c (shifted) and vi/v_yank.c (yanked). Text input, :a/:i/:c,
// :r file, :m's own copy and delete, ~, r and ^A count nothing.
//
// vi reports at the end of each command that is not followed by more keys of
// a map (vi/vi.c, vi/vs_msg.c vs_resolve); a colon command, :g included,
// reports once when it is done. ex reports after every command, each command
// of a :g or a '|' list too (ex/ex.c ex_cmd). ex batch mode never reports
// (SC_EX_SILENT).

// The report kinds, in nvi's order (common/screen.h L_ADDED ... L_YANKED).
const (
	rptAdded = iota
	rptChanged
	rptDeleted
	rptJoined
	rptMoved
	rptShifted
	rptYanked
	rptKinds
)

var rptAction = [rptKinds]string{"added", "changed", "deleted", "joined", "moved", "shifted", "yanked"}

// rptCount adds n lines of kind k to the report.
func (s *screen) rptCount(k int, n int64) {
	if n > 0 {
		s.rpt[k] += n
	}
}

// rptChange counts line lno as changed, once for a run of changes to the
// same line (nvi sp->rptlchange).
func (s *screen) rptChange(lno int64) {
	if s.rptLchange != lno {
		s.rptLchange = lno
		s.rpt[rptChanged]++
	}
}

// modRpt is nvi's mod_rpt: it returns the report for the counts gathered
// since the last one ("" when there is nothing to say) and clears them.
// Historic vi reported more than 'report' lines, but a yank of 'report' or
// more; nvi also reports a one-line yank when report is 1 (msg.c).
func (s *screen) modRpt() string {
	s.rptLchange = 0
	var total int64
	for _, n := range s.rpt {
		total += n
	}
	if total == 0 {
		return ""
	}
	val := int64(s.opts.Int("report"))
	if total <= val && s.rpt[rptYanked] < val {
		s.rpt = [rptKinds]int64{}
		return ""
	}
	var b strings.Builder
	for k, n := range s.rpt {
		if n == 0 {
			continue
		}
		if b.Len() > 0 {
			b.WriteString("; ")
		}
		b.WriteString(strconv.FormatInt(n, 10))
		if n == 1 {
			b.WriteString(" line ")
		} else {
			b.WriteString(" lines ")
		}
		b.WriteString(rptAction[k])
	}
	s.rpt = [rptKinds]int64{}
	return b.String()
}

// modRpt is s.modRpt for a report that is shown: a silent session has none.
func (e *Engine) modRpt(s *screen) string {
	msg := s.modRpt()
	if e.silentNow() {
		return ""
	}
	return msg
}

// viReport shows the report at the end of a vi command (nvi vs_resolve).
// A message the command left is joined by "; " (vs_msg); with output
// waiting at a continue prompt, the report comes once it is dismissed.
func (e *Engine) viReport() {
	s := e.scr
	msg := e.modRpt(s)
	if msg == "" {
		return
	}
	switch {
	case s.marea != nil && s.marea.waiting():
		s.marea.afterMsg = joinMsg(s.marea.afterMsg, msg)
	case s.msg == "" || len(e.mapMsgs) > 0:
		e.queueMsg() // endMapMsgs joins them
		s.msg, s.msgKind = msg, MsgInfo
	default:
		e.joinReport(msg)
	}
}

// colonReport shows the report after a colon command, once its output has
// been resolved (nvi vs_ex_resolve, then vs_resolve). One line the command
// left on the status row is finished, so the report goes on a line of its
// own: the two then wait at "Press any key to continue" (vs_msg draws the
// divider for the second line, vs_resolve waits with SCROLL_W).
func (e *Engine) colonReport() {
	if msg := e.modRpt(e.scr); msg != "" {
		e.afterColonMsg(MsgInfo, msg)
	}
}

// afterColonMsg shows a message the vi loop makes after a colon command is
// resolved (the report, "Interrupted"): it gets no period, and it starts a
// new line below one the command left (nvi vs_resolve / vi.c, after
// vs_ex_resolve finished that line).
func (e *Engine) afterColonMsg(kind MessageKind, msg string) {
	s := e.scr
	switch {
	case s.marea != nil && s.marea.waiting():
		s.marea.afterMsg = joinMsg(s.marea.afterMsg, msg)
	case s.msg == "":
		s.marea = nil
		s.msg, s.msgKind = msg, kind
	default:
		a := e.msgAreaFor(s)
		a.output(s.msgKind, s.msg)
		a.lcontinue = 0
		a.message(kind, msg)
		a.lcontinue = 0
		s.msg, s.msgKind = "", MsgNone
		a.scroll(swPlain)
		e.showArea(s, 0)
	}
}

// joinReport adds the report to the message on the status row, after "; ", or
// on a line of its own when the two do not fit there (vs_msg). Only the first
// of the two is inverse, when it is an error.
func (e *Engine) joinReport(rpt string) {
	s := e.scr
	a := e.msgAreaFor(s)
	a.message(s.msgKind, s.msg)
	a.message(MsgInfo, rpt)
	a.lcontinue = 0
	s.msg, s.msgKind = "", MsgNone
	if a.totalcount < 2 {
		e.areaToStatusRow(s)
		return
	}
	a.scroll(swPlain)
	e.showArea(s, 0)
}

// exReport prints the report after an ex command in ex mode (nvi ex/ex.c
// ex_cmd). A message the command left comes first, as nvi prints its
// messages as they are made.
func (e *Engine) exReport() {
	s := e.scr
	msg := e.modRpt(s)
	if msg == "" {
		return
	}
	if e.startup {
		// The command's message comes first; a status line stays
		// for vi (D427).
		e.flushStartupMsg()
	} else if s.msg != "" {
		e.exEchoMsg(s.msg, s.msgKind)
		s.msg, s.msgKind = "", MsgNone
	}
	e.exEcho(msg)
}

func joinMsg(a, b string) string {
	if a == "" {
		return b
	}
	return a + "; " + b
}
