package ripscrip

import "log/slog"

// maxWarnings is how many warnings of each kind a Renderer logs. A file can cause
// hundreds of thousands of them.
const maxWarnings = 10

// warnings logs problems that don't stop a render, up to maxWarnings of each kind.
// A nil *warnings, or one without a logger, discards them.
type warnings struct {
	logger *slog.Logger
	counts map[warningKind]int
}

// warningKind identifies a kind of warning. It must not hold anything that comes from
// the file, or the file could cause any number of kinds.
type warningKind struct {
	msg, what string
}

func (w *warnings) warn(msg string, args ...any) {
	w.warnKind(warningKind{msg: msg}, args...)
}

func (w *warnings) warnKind(kind warningKind, args ...any) {
	if w == nil || w.logger == nil || w.counts[kind] >= maxWarnings {
		return
	}
	if w.counts == nil {
		w.counts = make(map[warningKind]int)
	}
	w.counts[kind]++
	if kind.what != "" {
		args = append([]any{"what", kind.what}, args...)
	}
	if w.counts[kind] == maxWarnings {
		args = append(args, "note", "further warnings of this kind are left out")
	}
	w.logger.Warn("ripscrip: "+kind.msg, args...)
}

// clampIndex limits v to [0, n) for use as an index into drawing state.
//
// Out-of-range drawing state is logged and clamped rather than returned as an
// error: a bad color index says nothing about whether the rest of the file can
// be drawn, so it shouldn't abandon the scene. Errors are reserved for input
// that can't be parsed at all.
func (w *warnings) clampIndex(what string, v, n int) int {
	kind := warningKind{msg: "value out of range, clamping", what: what}
	switch {
	case v < 0:
		w.warnKind(kind, "value", v, "min", 0)
		return 0
	case v >= n:
		w.warnKind(kind, "value", v, "max", n-1)
		return n - 1
	}
	return v
}
