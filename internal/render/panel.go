package render

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/lipgloss/table"
	"github.com/muesli/termenv"
	"golang.org/x/term"

	"github.com/ahmardchain/hangover/internal/diag"
)

const (
	redHex   = "#e5534b"
	greenHex = "#3fb950"
	textHex  = "#e6e6e6"
	dimHex   = "#9a9a9a"
	lineHex  = "#6a6a6a"
)

// Block is one headed chunk inside a panel.
type Block struct {
	Heading string
	Body    string
	// Command is the corrected gnokey command, drawn in green when color is on.
	Command bool
}

// Box is one bordered panel.
type Box struct {
	Title string
	// Tone is "fail", "ok", or "" (neutral border).
	Tone   string
	Label  string
	Blocks []Block
}

// Panel writes a diagnosis as a bordered panel. Call it only for a TTY.
// With Color false (NO_COLOR or --no-color) the same boxes are drawn with
// no ANSI sequences.
func Panel(w io.Writer, d diag.Diagnosis, o Options) {
	tone := "fail"
	title := "✗ " + string(d.Class)
	if !d.Failed() {
		tone = "ok"
		title = "✔ " + string(d.Class)
	}
	label := string(d.Label)
	if d.Label == diag.Inferred && d.Confidence != "" {
		label = "inferred (" + d.Confidence + " confidence)"
	}
	if d.Title != "" {
		if label != "" {
			label += " · "
		}
		label += d.Title
	}
	var blocks []Block
	if d.Explanation != "" {
		blocks = append(blocks, Block{Heading: "What happened", Body: d.Explanation})
	}
	if d.Panic != nil && len(d.Panic.Frames) > 0 {
		var b strings.Builder
		for i, f := range d.Panic.Frames {
			if i >= 4 {
				break
			}
			fmt.Fprintf(&b, "%s at %s/%s:%d\n", f.Func, f.Pkg, f.File, f.Line)
		}
		blocks = append(blocks, Block{Heading: "Stack", Body: strings.TrimRight(b.String(), "\n")})
	}
	if d.Source != nil && len(d.Source.Lines) > 0 {
		var b strings.Builder
		n := 0
		for i, l := range d.Source.Lines {
			if n >= 6 {
				break
			}
			line := d.Source.First + i
			mark := "  "
			if line == d.Source.Line {
				mark = "> "
			}
			fmt.Fprintf(&b, "%s%4d | %s\n", mark, line, strings.TrimRight(l, "\n"))
			n++
		}
		blocks = append(blocks, Block{Heading: "Source", Body: strings.TrimRight(b.String(), "\n")})
	}
	if strings.TrimSpace(d.Fix) != "" {
		blocks = append(blocks, Block{Heading: "How to fix", Body: d.Fix})
	}
	if d.Command != "" {
		cmd := d.Command
		if d.CommandNote != "" {
			cmd += "\n# " + d.CommandNote
		}
		heading := ""
		if strings.TrimSpace(d.Fix) == "" {
			heading = "How to fix"
		}
		blocks = append(blocks, Block{Heading: heading, Body: cmd, Command: true})
	}
	if d.Casebook != nil {
		blocks = append(blocks, Block{Heading: "Casebook", Body: fmt.Sprintf("#%d, %d votes, community-written (not verified)\n%s", d.Casebook.ID, d.Casebook.Votes, d.Casebook.Explanation)})
	} else if d.Class == diag.Panic || d.Class == diag.Unknown {
		blocks = append(blocks, Block{Heading: "Casebook", Body: "no entry yet"})
	}
	if len(d.Facts) > 0 {
		var b strings.Builder
		for _, f := range d.Facts {
			fmt.Fprintf(&b, "• %s\n", f.Text)
			if o.Proof && f.Proof != nil && f.Proof.Curl != "" {
				fmt.Fprintf(&b, "  $ %s\n", f.Proof.Curl)
			}
		}
		blocks = append(blocks, Block{Heading: "Checked", Body: strings.TrimRight(b.String(), "\n")})
	}
	Show(w, Box{Title: title, Tone: tone, Label: label, Blocks: blocks}, o)
}

// Show writes one bordered panel.
func Show(w io.Writer, b Box, o Options) {
	r := renderer(w, o.Color)
	width := o.Width
	if width <= 0 {
		width = termWidth(w)
	}
	inner := width - 4
	if inner < 36 {
		inner = 36
		width = inner + 4
	}
	title := r.NewStyle().Bold(o.Color).Foreground(toneColor(b.Tone, o.Color)).Width(inner).Render(b.Title)
	parts := []string{title}
	if b.Label != "" {
		parts = append(parts, r.NewStyle().Foreground(fg(dimHex, o.Color)).Width(inner).Render(b.Label))
	}
	head := r.NewStyle().Bold(o.Color).Foreground(fg(textHex, o.Color))
	body := r.NewStyle().Foreground(fg(textHex, o.Color))
	cmd := r.NewStyle().Foreground(fg(greenHex, o.Color))
	for _, blk := range b.Blocks {
		if blk.Heading != "" {
			parts = append(parts, "")
			parts = append(parts, head.Width(inner).Render(blk.Heading))
		} else if blk.Command {
			parts = append(parts, "")
		}
		text := strings.TrimRight(blk.Body, "\n")
		if text == "" {
			continue
		}
		st := body
		if blk.Command {
			st = cmd
		}
		parts = append(parts, st.Width(inner).Render(text))
	}
	content := strings.Join(parts, "\n")
	box := r.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(toneColor(b.Tone, o.Color)).
		Padding(0, 1).
		Width(width).
		Render(content)
	fmt.Fprintln(w, box)
}

// Check is one doctor row.
type Check struct {
	Mark string // "ok", "fail", "warn", "skip"
	Name string
	Text string
	Fix  string
}

// Checks writes a doctor report as a bordered table.
func Checks(w io.Writer, title, footer string, rows []Check, o Options) {
	r := renderer(w, o.Color)
	width := o.Width
	if width <= 0 {
		width = termWidth(w)
	}
	neutral := fg(lineHex, o.Color)
	t := table.New().
		Border(lipgloss.RoundedBorder()).
		BorderStyle(r.NewStyle().Foreground(neutral)).
		BorderHeader(true).
		BorderRow(false).
		BorderColumn(true).
		Headers(" ", "check", "result").
		Width(width).
		StyleFunc(func(row, col int) lipgloss.Style {
			s := r.NewStyle().Foreground(fg(textHex, o.Color))
			if row == table.HeaderRow {
				return s.Bold(o.Color).Foreground(fg(dimHex, o.Color))
			}
			if col == 0 && row >= 0 && row < len(rows) {
				return s.Foreground(markColor(rows[row].Mark, o.Color)).Bold(o.Color)
			}
			return s
		})
	for _, row := range rows {
		text := row.Text
		if row.Fix != "" {
			text += " → " + row.Fix
		}
		t.Row(markGlyph(row.Mark), row.Name, text)
	}
	fmt.Fprintln(w, r.NewStyle().Bold(o.Color).Foreground(fg(textHex, o.Color)).Render(title))
	fmt.Fprintln(w, t.String())
	if footer != "" {
		col := fg(greenHex, o.Color)
		if strings.Contains(footer, "failed") {
			col = fg(redHex, o.Color)
		}
		fmt.Fprintln(w, r.NewStyle().Foreground(col).Bold(o.Color).Render(footer))
	}
}

// Classes writes the failure-class list as a bordered table.
func Classes(w io.Writer, rows [][2]string, o Options) {
	r := renderer(w, o.Color)
	width := o.Width
	if width <= 0 {
		width = termWidth(w)
	}
	t := table.New().
		Border(lipgloss.RoundedBorder()).
		BorderStyle(r.NewStyle().Foreground(fg(lineHex, o.Color))).
		BorderHeader(true).
		BorderRow(false).
		BorderColumn(true).
		Headers("class", "what it means").
		Width(width).
		StyleFunc(func(row, col int) lipgloss.Style {
			s := r.NewStyle().Foreground(fg(textHex, o.Color))
			if row == table.HeaderRow {
				return s.Bold(o.Color).Foreground(fg(dimHex, o.Color))
			}
			if col == 0 && row >= 0 && row < len(rows) && rows[row][0] != string(diag.Unknown) {
				return s.Foreground(fg(redHex, o.Color))
			}
			return s
		})
	for _, row := range rows {
		t.Row(row[0], row[1])
	}
	fmt.Fprintln(w, t.String())
}

func renderer(w io.Writer, color bool) *lipgloss.Renderer {
	r := lipgloss.NewRenderer(w)
	if color {
		r.SetColorProfile(termenv.TrueColor)
		return r
	}
	r.SetColorProfile(termenv.Ascii)
	return r
}

func toneColor(tone string, color bool) lipgloss.Color {
	switch tone {
	case "fail":
		return fg(redHex, color)
	case "ok":
		return fg(greenHex, color)
	default:
		return fg(lineHex, color)
	}
}

func markColor(mark string, color bool) lipgloss.Color {
	switch mark {
	case "ok":
		return fg(greenHex, color)
	case "fail":
		return fg(redHex, color)
	default:
		return fg(dimHex, color)
	}
}

func markGlyph(mark string) string {
	switch mark {
	case "ok":
		return "✔"
	case "fail":
		return "✗"
	case "warn":
		return "!"
	default:
		return "-"
	}
}

func fg(hex string, color bool) lipgloss.Color {
	if !color {
		return lipgloss.Color("")
	}
	return lipgloss.Color(hex)
}

func termWidth(w io.Writer) int {
	f, ok := w.(*os.File)
	if !ok {
		return 88
	}
	cols, _, err := term.GetSize(int(f.Fd()))
	if err != nil || cols < 48 {
		return 88
	}
	if cols > 100 {
		return 98
	}
	return cols - 2
}
