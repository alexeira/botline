package ui

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"bloomfx.dev/bloom"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/alexeira/botline/internal/config"
)

var mentionRe = regexp.MustCompile(`(?:^|\s)@([^\s@]*)$`)

func (m *Model) sender() (config.Bot, bool) {
	for _, b := range m.bots {
		if b.Via == "" {
			return b, true
		}
	}
	return config.Bot{}, false
}

func (m *Model) senderName() string {
	b, _ := m.sender()
	return b.Name
}

func (m *Model) mentionQuery() (string, bool) {
	v := m.note.Value()
	if !m.focus.Is(fieldNote) || (m.mentionDismissed && v == m.dismissedAt) {
		return "", false
	}
	sm := mentionRe.FindStringSubmatch(v)
	if sm == nil {
		return "", false
	}
	return sm[1], true
}

func (m *Model) suggestions() []int {
	q, ok := m.mentionQuery()
	if !ok {
		return nil
	}
	q = strings.ToLower(q)
	var starts, words, contains []int
	for i, b := range m.bots {
		if b.Via == "" {
			continue
		}
		name := strings.ToLower(b.Name)
		switch {
		case q == "" || strings.HasPrefix(name, q):
			starts = append(starts, i)
		case wordStarts(name, q):
			words = append(words, i)
		case strings.Contains(name, q):
			contains = append(contains, i)
		}
	}
	return append(append(starts, words...), contains...)
}

func wordStarts(name, q string) bool {
	for _, w := range strings.Fields(name) {
		if strings.HasPrefix(w, q) {
			return true
		}
	}
	return false
}

func (m *Model) mentionKey(k tea.KeyPressMsg) (tea.Cmd, bool) {
	sug := m.suggestions()
	if len(sug) == 0 {
		return nil, false
	}
	m.mentionSel = min(m.mentionSel, len(sug)-1)
	switch k.String() {
	case "up", "ctrl+p":
		m.mentionSel = max(m.mentionSel-1, 0)
	case "down", "ctrl+n":
		m.mentionSel = min(m.mentionSel+1, len(sug)-1)
	case "enter", "tab":
		m.pickMention(m.bots[sug[m.mentionSel]])
	case "esc":
		m.mentionDismissed, m.dismissedAt = true, m.note.Value()
	default:
		return nil, false
	}
	return nil, true
}

func (m *Model) pickMention(b config.Bot) {
	v := m.note.Value()
	loc := mentionRe.FindStringSubmatchIndex(v)
	m.note.SetValue(v[:loc[2]-1] + "@" + b.Name + " ")
	m.note.CursorEnd()
	m.mentionSel = 0
	m.saveDraft()
}

func (m *Model) mentionsIn(note string) []int {
	var out []int
	for _, h := range m.mentionHits(note) {
		if !slices.Contains(out, h.bot) {
			out = append(out, h.bot)
		}
	}
	slices.Sort(out)
	return out
}

type mentionHit struct{ at, end, bot int }

// mentionHits finds @Name at a word end, longest name first, so @Reviewer2 is
// never also read as @Reviewer.
func (m *Model) mentionHits(s string) []mentionHit {
	var hits []mentionHit
	for bi, b := range m.bots {
		if b.Via == "" {
			continue
		}
		name := "@" + b.Name
		for from := 0; ; {
			i := strings.Index(s[from:], name)
			if i < 0 {
				break
			}
			at, end := from+i, from+i+len(name)
			if r, _ := utf8.DecodeRuneInString(s[end:]); end == len(s) || !(unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_') {
				hits = append(hits, mentionHit{at, end, bi})
			}
			from = end
		}
	}
	slices.SortFunc(hits, func(a, b mentionHit) int { return cmp.Or(a.at-b.at, b.end-a.end) })
	var out []mentionHit
	pos := 0
	for _, h := range hits {
		if h.at >= pos {
			out = append(out, h)
			pos = h.end
		}
	}
	return out
}

func botIDs(bots []config.Bot, idx []int) []string {
	out := []string{}
	for _, i := range idx {
		out = append(out, bots[i].ID)
	}
	return out
}

func (m *Model) mentionLayers() []bloom.LayerNode {
	sug := m.suggestions()
	if len(sug) == 0 {
		return nil
	}
	sel := min(m.mentionSel, len(sug)-1)
	rows := bloom.List(len(sug), func(i int) bloom.Child {
		b := m.bots[sug[i]]
		st := m.st.row
		if i == sel {
			st = m.st.rowSel
		}
		return bloom.Box(st, bloom.Row(
			bloom.Text("██ ").Style(lipgloss.NewStyle().Foreground(lipgloss.Color(b.Color))),
			bloom.Fill(bloom.Text(b.Name).Truncate()),
		))
	}).Keep(sel)
	box := bloom.Box(m.st.focused, rows).
		Edge(bloom.Top, bloom.Start, bloom.Text("@ bots").Style(m.st.title)).
		Edge(bloom.Bottom, bloom.End, bloom.Text("↑↓ · enter").Style(m.st.faint))
	return []bloom.LayerNode{bloom.Layer(box).AnchorTo(fieldNote, bloom.Bottom).Offset(2, 0).Size(min(m.w-4, 40), min(len(sug), 8)+2)}
}

func (m *Model) colorMentions(s string, base lipgloss.Style) string {
	var out strings.Builder
	pos := 0
	for _, h := range m.mentionHits(s) {
		out.WriteString(renderLines(base, s[pos:h.at]))
		out.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(m.bots[h.bot].Color)).Render(s[h.at:h.end]))
		pos = h.end
	}
	out.WriteString(renderLines(base, s[pos:]))
	return out.String()
}

// renderLines styles each line on its own: Render on a multi-line string
// pads every line to the widest one.
func renderLines(st lipgloss.Style, s string) string {
	if s == "" {
		return ""
	}
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		if l != "" {
			lines[i] = st.Render(l)
		}
	}
	return strings.Join(lines, "\n")
}
