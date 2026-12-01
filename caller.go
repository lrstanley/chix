// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chix

import (
	"context"
	"log/slog"
	"reflect"
	"runtime"
	"strings"
	"time"
)

// pkgPrefix prefixes the names of functions in this package (e.g.
// "github.com/lrstanley/chix/v2.").
var pkgPrefix = reflect.TypeFor[Config]().PkgPath() + "."

// callerPC returns the program counter of the first frame on the current
// goroutine's stack that isn't part of chix, for use as the source of a
// [slog.Record]. Returns 0 (no source) if there is no such frame.
func callerPC() uintptr {
	var pcs [8]uintptr
	n := runtime.Callers(2, pcs[:]) // Skip [runtime.Callers] and callerPC.
	for _, pc := range pcs[:n] {
		// [runtime.Callers] returns one PC per frame, inlined frames included,
		// and each is a return address, so pc-1 resolves to that frame's function
		// (as [slog.Record.Source] does).
		if fn := runtime.FuncForPC(pc - 1); fn != nil && !strings.HasPrefix(fn.Name(), pkgPrefix) {
			return pc
		}
	}
	return 0
}

// logAttrsAt logs a record using pc as its source location, rather than the
// location of the call to the logger. A pc of 0 means no source.
func logAttrsAt(
	ctx context.Context,
	logger *slog.Logger,
	pc uintptr,
	level slog.Level,
	msg string,
	attrs ...slog.Attr,
) {
	if !logger.Enabled(ctx, level) {
		return
	}
	r := slog.NewRecord(time.Now(), level, msg, pc)
	r.AddAttrs(attrs...)
	_ = logger.Handler().Handle(ctx, r) //nolint:sloglint
}
