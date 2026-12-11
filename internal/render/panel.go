package render

import (
	"fmt"
	"io"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/ahmardchain/hangover/internal/diag"
)

var ansi = regexp.MustCompile("\x1b\\[[0-9;]*m")

// visibleLen is the number of terminal cells s takes, ignoring ANSI colour codes.
func visibleLen(s string) int { return utf8.RuneCountInString(ansi.ReplaceAllString(s, "")) }

// padRight pads s with spaces to n visible cells.
func padRight(s string, n int) string {
	if k := n - visibleLen(s); k > 0 {
		return s + strings.Repeat(" ", k)
	}
	return s
}

// short keeps the first n runes of s and adds an ellipsis when it was cut.
func short(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

func paint(code, s string) string { return "\x1b[" + code + "m" + s + "\x1b[0m" }

// Box draws lines inside a rounded border total cells wide, with title
// centred in the top edge. border is the ANSI colour of the frame and title.
// A line too long for the box (a long command) is printed whole, so it stays
// copyable, and the box simply does not close on that line.
func Box(w io.Writer, title, border string, lines []string, total int) {
	inner := total - 4
	t := " " + title + " "
	fill := total - 2 - visibleLen(t)
	if fill < 2 {
		t, fill = "", total-2
	}
	left := fill / 2
	fmt.Fprintln(w, paint(border, "╭"+strings.Repeat("─", left)+t+strings.Repeat("─", fill-left)+"╮"))
	for _, l := range lines {
		if visibleLen(l) > inner {
			fmt.Fprintln(w, paint(border, "│")+" "+l)
			continue
		}
		fmt.Fprintln(w, paint(border, "│")+" "+padRight(l, inner)+" "+paint(border, "│"))
	}
	fmt.Fprintln(w, paint(border, "╰"+strings.Repeat("─", total-2)+"╯"))
}

// Table draws a table with a heavy header, in the style of Python's rich.
// colColor gives the ANSI colour of each column's cells ("" for none).
func Table(w io.Writer, title string, headers []string, rows [][]string, colColor []string, footer string) {
	wd := make([]int, len(headers))
	for i, h := range headers {
		wd[i] = visibleLen(h)
	}
	for _, r := range rows {
		for i, c := range r {
			if n := visibleLen(c); n > wd[i] {
				wd[i] = n
			}
		}
	}
	edge := func(l, m, r, h string) string {
		var segs []string
		for _, n := range wd {
			segs = append(segs, strings.Repeat(h, n+2))
		}
		return l + strings.Join(segs, m) + r
	}
	total := visibleLen(edge("", "x", "", "-")) + 2
	if title != "" {
		pad := (total - visibleLen(title)) / 2
		if pad < 0 {
			pad = 0
		}
		fmt.Fprintln(w, strings.Repeat(" ", pad)+paint("3", title))
	}
	fmt.Fprintln(w, edge("┏", "┳", "┓", "━"))
	var hc []string
	for i, h := range headers {
		hc = append(hc, " "+padRight(paint("1", h), wd[i])+" ")
	}
	fmt.Fprintln(w, "┃"+strings.Join(hc, "┃")+"┃")
	fmt.Fprintln(w, edge("┡", "╇", "┩", "━"))
	for _, r := range rows {
		var cells []string
		for i, c := range r {
			if i < len(colColor) && colColor[i] != "" {
				c = paint(colColor[i], c)
			}
			cells = append(cells, " "+padRight(c, wd[i])+" ")
		}
		fmt.Fprintln(w, "│"+strings.Join(cells, "│")+"│")
	}
	fmt.Fprintln(w, edge("└", "┴", "┘", "─"))
	if footer != "" {
		fmt.Fprintln(w, paint("2", footer))
	}
}

// Classes lists the failure classes: a table on a colour terminal, the
// original two-column text otherwise.
func Classes(w io.Writer, o Options) {
	if !o.Color {
		for _, k := range diag.Classes {
			fmt.Fprintf(w, "%-24s %s\n", k.Class, k.Title)
		}
		return
	}
	rows := make([][]string, 0, len(diag.Classes))
	for _, k := range diag.Classes {
		rows = append(rows, []string{string(k.Class), k.Title})
	}
	Table(w, "Failure classes Hangover can name", []string{"class", "what went wrong"}, rows,
		[]string{"31", ""}, "Every diagnosis is one of these, labelled verified or inferred.")
}
