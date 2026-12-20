package domain

import (
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Links are derived from the body, never authored as a field (design doc
// 0024). OKF SPEC §6.1 defines cross-linking as plain markdown links and
// says the kind of relationship is carried by the surrounding prose, not
// by the link — so ochakai stores what the body says and nothing more.
// The path fields are the other half of the bundle graph (SPEC §6.4):
// PathFieldLinks reads them, and DeriveLinks is the two together.
//
// A target takes the two in-bundle forms SPEC §6 defines:
//
//	[text](/metrics/revenue.md)     from the bundle root
//	[text](./revenue.md)            relative to the entry's own directory
//
// and the link takes the forms CommonMark gives it (SPEC §6.1: "Only
// `[text](target)` links (and reference-style links) are links"):
//
//	[text](target)  [text](<a target>)  [text](target "title")
//	[text][ref]  [text][]  [text]       with a [ref]: target definition
//
// A target is a URI reference (SPEC §6), so it is percent-decoded before
// it is resolved: my%20concept.md addresses the concept "my concept".
//
// ochakai:// used to be a third target form, taught as first-class. It
// went with design doc 0046 §3.6: a body travels in the bundle, and no
// other consumer can resolve a scheme ochakai invented — an exported
// bundle full of them is a bundle whose links only work here. (The scheme
// survives where it is not a portability question: MCP requires a URI
// for a resource, and that URI never leaves this server.)
//
// http(s) URLs are not links between entries (design doc 0024 §4), and
// non-.md file references are files (design doc 0008), so both are
// left alone. A .md target is read as an entry here and as a path by
// FilesFromBody too, because which it is depends on what sits at the
// path (OKF SPEC §6.1, decision 0165).

var (
	// fenceOpenRe matches a line that may open a fenced code block
	// (CommonMark §4.5): the fence — a run of three or more backticks or
	// three or more tildes — and the info string after it.
	fenceOpenRe = regexp.MustCompile("^\\s{0,3}(`{3,}|~{3,})(.*)$")
	// fenceCloseRe matches a line that may close one: a fence and nothing
	// after it but spaces and tabs. Which fence it closes is codeFence's
	// question.
	fenceCloseRe = regexp.MustCompile("^\\s{0,3}(`{3,}|~{3,})[ \\t]*$")
	// inlineCodeRe matches a backtick code span, which is masked before
	// links are read so a documented example never becomes an edge.
	inlineCodeRe = regexp.MustCompile("`+[^`]*`+")
	// linkDefRe matches a one-line link reference definition, capturing
	// the label and the destination (angle brackets included). The
	// destination is CommonMark's (§6.3): in angle brackets, holding no
	// unescaped "<" or ">", or bare — not starting with "<", and holding
	// no space and no ASCII control character. A bare destination's
	// parentheses must also balance, which a regexp cannot count, so
	// linkDefinition checks that. A label starting with "^" is a footnote
	// (SPEC §4.2), not a link, and the caller drops it. A definition whose
	// title continues on the next line is not recognized — a gap the same
	// size as the one indented code leaves, and in the same direction
	// (see proseLines).
	linkDefRe = regexp.MustCompile(`^ {0,3}\[((?:[^\]\\]|\\.)+)\]:[ \t]*(<(?:[^<>\n\\]|\\.)*>|[^\s<\x00-\x1f\x7f][^\s\x00-\x1f\x7f]*)(?:[ \t]+(?:"[^"]*"|'[^']*'|\([^()]*\)))?[ \t]*$`)
)

// bodyLink is one link the body makes, as the scanner read it: an inline
// link, or a reference-style one already resolved through its definition.
type bodyLink struct {
	image  bool
	text   string
	target string // the destination as written, without angle brackets
}

// LinksFromBody extracts the entry's outbound links from its markdown
// body. id is the entry's own id, used to resolve relative targets and to
// drop self-links. Exact (target, text) duplicates collapse; the same
// target under two different words is kept, because naming the same
// entry twice in prose is legitimate.
func LinksFromBody(id, body string) []Link {
	var links []Link
	seen := map[Link]bool{}
	for _, l := range bodyLinks(body) {
		if l.image { // an image is a file reference
			continue
		}
		target := Normalize(resolveTarget(id, l.target))
		if target == "" || target == id {
			continue
		}
		link := Link{Target: target, Text: strings.TrimSpace(l.text)}
		if seen[link] {
			continue
		}
		seen[link] = true
		links = append(links, link)
	}
	return links
}

// bodyLinks reads every link and image in the body's prose, in order.
// Reference definitions are collected first, because a reference may sit
// above the definition it uses.
func bodyLinks(body string) []bodyLink {
	lines := proseLines(body)
	defs := map[string]string{}
	isDef := make([]bool, len(lines))
	for i, line := range lines {
		label, _, target, ok := linkDefinition(line)
		if !ok {
			continue
		}
		isDef[i] = true
		if _, dup := defs[label]; !dup { // the first definition wins
			defs[label] = target
		}
	}
	var out []bodyLink
	for i, line := range lines {
		if isDef[i] {
			continue
		}
		scanLinks(line, 0, len(line), defs, func(l bodyLink, _, _ int) { out = append(out, l) })
	}
	return out
}

// linkDefinition reads line as a link reference definition: the
// normalized label, the destination's byte span in line (inside any angle
// brackets), and the destination itself.
func linkDefinition(line string) (label string, span [2]int, target string, ok bool) {
	m := linkDefRe.FindStringSubmatchIndex(line)
	if m == nil || strings.HasPrefix(line[m[2]:m[3]], "^") {
		return "", span, "", false
	}
	lo, hi := m[4], m[5]
	if line[lo] == '<' { // only the bracketed form starts with one
		lo, hi = lo+1, hi-1
	} else if !balancedParens(line[lo:hi]) {
		return "", span, "", false
	}
	return normLabel(line[m[2]:m[3]]), [2]int{lo, hi}, line[lo:hi], true
}

// balancedParens reports whether s, a bare link destination, holds its
// unescaped parentheses in balanced pairs — what CommonMark §6.3 asks of
// one. "[r]: a(.md" defines nothing; it is a paragraph.
func balancedParens(s string) bool {
	depth := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '(':
			depth++
		case ')':
			if depth == 0 {
				return false
			}
			depth--
		}
	}
	return depth == 0
}

// normLabel is CommonMark's label matching: case-insensitive, with runs
// of whitespace collapsed.
func normLabel(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(s), " "))
}

// scanLinks finds the links in line[lo:hi] and calls emit for each, with
// the byte span of its destination when the line spells one (an inline
// link), or -1, -1 when it came through a definition. line has had its
// code spans masked. A link's own text is scanned too, which is where an
// image inside a link — a badge — sits.
func scanLinks(line string, lo, hi int, defs map[string]string, emit func(l bodyLink, dlo, dhi int)) {
	for i := lo; i < hi; {
		switch line[i] {
		case '\\':
			i += 2
			continue
		case '[':
		default:
			i++
			continue
		}
		end := matchBracket(line, i, hi)
		if end < 0 {
			i++
			continue
		}
		image := i > lo && line[i-1] == '!'
		text := line[i+1 : end]
		if strings.HasPrefix(text, "^") { // a footnote reference
			i = end + 1
			continue
		}
		next := end + 1
		if next < hi && line[next] == '(' {
			if dlo, dhi, after, ok := inlineDestination(line, next, hi); ok {
				emit(bodyLink{image: image, text: text, target: line[dlo:dhi]}, dlo, dhi)
				scanLinks(line, i+1, end, defs, emit)
				i = after
				continue
			}
		}
		if next < hi && line[next] == '[' {
			if close := matchBracket(line, next, hi); close >= 0 {
				label := line[next+1 : close]
				if strings.TrimSpace(label) == "" { // collapsed: [text][]
					label = text
				}
				if target, ok := defs[normLabel(label)]; ok {
					emit(bodyLink{image: image, text: text, target: target}, -1, -1)
					scanLinks(line, i+1, end, defs, emit)
					i = close + 1
					continue
				}
			}
		}
		if target, ok := defs[normLabel(text)]; ok && strings.TrimSpace(text) != "" { // shortcut: [text]
			emit(bodyLink{image: image, text: text, target: target}, -1, -1)
			scanLinks(line, i+1, end, defs, emit)
			i = end + 1
			continue
		}
		i++
	}
}

// matchBracket returns the index of the "]" closing the "[" at line[i],
// counting nested brackets and skipping backslash escapes, or -1.
func matchBracket(line string, i, hi int) int {
	depth := 0
	for j := i; j < hi; j++ {
		switch line[j] {
		case '\\':
			j++
		case '[':
			depth++
		case ']':
			depth--
			if depth == 0 {
				return j
			}
		}
	}
	return -1
}

// inlineDestination reads the "(destination "title")" that opens at
// line[open], returning the destination's span (inside any angle
// brackets) and the index just past the closing ")".
func inlineDestination(line string, open, hi int) (dlo, dhi, after int, ok bool) {
	k := skipBlanks(line, open+1, hi)
	if k < hi && line[k] == '<' {
		dlo = k + 1
		for k = dlo; k < hi && line[k] != '>'; k++ {
			switch line[k] {
			case '\\':
				k++
			case '<':
				return 0, 0, 0, false
			}
		}
		if k >= hi {
			return 0, 0, 0, false
		}
		dhi, k = k, k+1
	} else {
		dlo = k
		depth := 0
	scan:
		for ; k < hi; k++ {
			switch c := line[k]; {
			case c == '\\':
				k++
			case c == ' ' || c == '\t' || c < 0x20:
				break scan
			case c == '(':
				depth++
			case c == ')':
				if depth == 0 {
					break scan
				}
				depth--
			}
		}
		if depth != 0 || k > hi {
			return 0, 0, 0, false
		}
		dhi = k
	}
	if k = skipBlanks(line, k, hi); k < hi && k > dhi && strings.IndexByte(`"'(`, line[k]) >= 0 {
		closer := line[k]
		if closer == '(' {
			closer = ')'
		}
		for k++; k < hi && line[k] != closer; k++ {
			if line[k] == '\\' {
				k++
			}
		}
		if k >= hi {
			return 0, 0, 0, false
		}
		k = skipBlanks(line, k+1, hi)
	}
	if k >= hi || line[k] != ')' {
		return 0, 0, 0, false
	}
	return dlo, dhi, k + 1, true
}

func skipBlanks(line string, k, hi int) int {
	for k < hi && (line[k] == ' ' || line[k] == '\t') {
		k++
	}
	return k
}

// resolveTarget turns one link target into an entry id, or "" when the
// target does not address an entry (an external URL, a file, an
// anchor). id is the referring entry, whose directory relative targets
// resolve against.
func resolveTarget(id, target string) string {
	target, _ = splitFragment(target)
	if target == "" {
		return ""
	}
	// A scheme (http, https, mailto, gs) addresses something outside the
	// bundle — including ochakai://, which is no longer a link form a
	// body may use (design doc 0046 §3.6).
	if schemeRe.MatchString(target) {
		return ""
	}
	rest, ok := strings.CutSuffix(DecodeTarget(target), ".md")
	if !ok {
		return "" // a non-markdown file is a file, not an entry (design doc 0008)
	}
	// ".md" alone, or after a slash, names a file with no name, and
	// resolving the empty rest read it as the directory's own concept;
	// "..md" and "...md" name files too, and cutting ".md" first left a
	// "." or ".." that resolving read as a directory to climb to.
	if last := rest[strings.LastIndexByte(rest, '/')+1:]; last == "" || last == "." || last == ".." {
		return ""
	}
	p, ok := resolvePath(id, rest)
	if !ok || strings.ContainsFunc(p, unicode.IsControl) {
		return ""
	}
	return p
}

// resolvePath resolves a decoded path against the directory of the
// entry at id (SPEC §6): from the bundle root when it starts with "/",
// from the entry's directory otherwise. A path that climbs above the
// bundle root is external, and ok is false.
func resolvePath(id, p string) (string, bool) {
	if abs, ok := strings.CutPrefix(p, "/"); ok {
		p = path.Clean(strings.TrimLeft(abs, "/"))
	} else {
		dir := path.Dir(id)
		if dir == "." {
			dir = ""
		}
		p = path.Join(dir, p)
	}
	if p == "." || p == "" || p == ".." || strings.HasPrefix(p, "../") {
		return "", false
	}
	return p, true
}

var schemeRe = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+.-]*:`)

// DecodeTarget reads a link target or path field value as the path it
// names: CommonMark's backslash escapes removed, then percent-decoded
// (SPEC §6: a target is a URI reference). A value whose percent signs do
// not decode is read as written — a bundle that put a bare "%" in a path
// meant a "%" — and so is one that decodes to bytes that are not UTF-8,
// which no path ochakai holds can be: "%80" read as the byte 0x80 named
// nothing, and written back out became U+FFFD, another nothing.
func DecodeTarget(s string) string {
	if strings.IndexByte(s, '\\') >= 0 {
		var b strings.Builder
		for i := 0; i < len(s); i++ {
			if s[i] == '\\' && i+1 < len(s) && isASCIIPunct(s[i+1]) {
				i++
			}
			b.WriteByte(s[i])
		}
		s = b.String()
	}
	if strings.IndexByte(s, '%') < 0 {
		return s
	}
	if d, err := url.PathUnescape(s); err == nil && utf8.ValidString(d) {
		return d
	}
	return s
}

func isASCIIPunct(c byte) bool {
	return strings.IndexByte("!\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~", c) >= 0
}

// EncodeTarget writes a bundle path as a link target or path field
// value: a URI reference (SPEC §6), so a space or any other character a
// URI reserves is percent-encoded — my concept.md becomes
// my%20concept.md. "/" stays the separator.
//
// Letters outside ASCII are left as they are. CommonMark and every
// renderer a bundle is read in take them in a destination, a Japanese id
// written as /指標/売上.md is the one a person can read, and the decode
// on the way back in is the same either way. Parentheses are encoded
// although a URI allows them, because a markdown destination needs them
// balanced.
func EncodeTarget(p string) string {
	var b strings.Builder
	for _, r := range p {
		switch {
		case r < 0x80 && keepInTarget(byte(r)):
			b.WriteRune(r)
		case r >= 0x80 && !unicode.IsSpace(r) && !unicode.IsControl(r) && r != utf8.RuneError:
			b.WriteRune(r)
		default:
			var buf [4]byte
			n := utf8.EncodeRune(buf[:], r)
			for _, c := range buf[:n] {
				b.WriteByte('%')
				b.WriteByte("0123456789ABCDEF"[c>>4])
				b.WriteByte("0123456789ABCDEF"[c&15])
			}
		}
	}
	return b.String()
}

// keepInTarget is the ASCII a target spells as itself: RFC 3986's
// unreserved characters, the sub-delimiters other than the parentheses,
// ":", "@" and the "/" between segments.
func keepInTarget(c byte) bool {
	switch {
	case 'a' <= c && c <= 'z', 'A' <= c && c <= 'Z', '0' <= c && c <= '9':
		return true
	}
	return strings.IndexByte("-._~!$&'*+,;=:@/", c) >= 0
}

// EscapeLinkText writes s so it can stand between the brackets of a
// markdown link: the characters that would end or nest the text are
// backslash-escaped, and a line break, which would end the link, is a
// space.
func EscapeLinkText(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	return strings.NewReplacer(`\`, `\\`, `[`, `\[`, `]`, `\]`).Replace(s)
}

// proseLines returns the body's lines with fenced code blocks dropped and
// inline code spans masked, so links that appear only as documentation
// examples are not read as edges (design doc 0024 §3.4).
//
// Fences and code spans only: an indented code block (four spaces) reads
// as prose, and a link inside one becomes an edge. Detecting indentation
// as code means deciding whether a four-space line is a code block or the
// continuation of a list item, and getting that wrong in the other
// direction drops an edge the author meant — a link that is missing is
// worse than an example that is counted, because nothing in the entry
// shows it is gone.
func proseLines(body string) []string {
	var out []string
	var fence codeFence
	for line := range strings.SplitSeq(body, "\n") {
		if fence.code(line) {
			continue
		}
		out = append(out, maskCode(line))
	}
	return out
}

// codeFence follows the fenced code blocks of a body read line by line
// (CommonMark §4.5). Its zero value is outside any block.
//
// A fence is three or more backticks or tildes. One of backticks with a
// backtick in its info string opens nothing — "```x```" on a line of its
// own is a code span. A block is closed only by a fence of the same
// character, at least as long as the one that opened it, with nothing
// after it: a "```" inside a "````" block, or a "```js" inside a "```"
// block, is a line of the code. A block left open runs to the end of the
// body.
type codeFence struct {
	char byte // '`' or '~' inside a block, 0 outside one
	n    int  // the opening fence's length
}

// code reports whether line belongs to a fenced code block — its
// opening or closing fence, or a line inside it — and moves past it.
func (f *codeFence) code(line string) bool {
	if f.char != 0 {
		if m := fenceCloseRe.FindStringSubmatch(line); m != nil && m[1][0] == f.char && len(m[1]) >= f.n {
			*f = codeFence{}
		}
		return true
	}
	m := fenceOpenRe.FindStringSubmatch(line)
	if m == nil || (m[1][0] == '`' && strings.Contains(m[2], "`")) {
		return false
	}
	*f = codeFence{char: m[1][0], n: len(m[1])}
	return true
}

// maskCode blanks the line's code spans byte for byte, so offsets into
// the result are offsets into the line.
func maskCode(line string) string {
	return inlineCodeRe.ReplaceAllStringFunc(line, func(s string) string { return strings.Repeat(" ", len(s)) })
}

// RewriteBodyLinks rewrites links that resolve to oldID so they point at
// newID, and returns the body unchanged when nothing referred to oldID.
// id is the entry whose body this is, needed to resolve relative targets.
//
// A rewritten target becomes bundle-absolute ("/newID.md"),
// percent-encoded where newID needs it. A relative target cannot simply
// have its id swapped — where it resolves to depends on the referring
// entry's own location, which a move may have just changed — so
// normalizing to absolute is the one predictable outcome (design doc
// 0024 §3.5). A reference-style link is repaired in its definition,
// which is where its target is spelled.
func RewriteBodyLinks(id, body, oldID, newID string) string {
	return rewriteBody(body, func(target string) string {
		target, frag := splitFragment(target)
		if Normalize(resolveTarget(id, target)) != oldID {
			return target + frag
		}
		return "/" + EncodeTarget(ConceptPath(newID)) + frag
	})
}

// AbsolutizeBodyLinks rewrites the body's relative links and images into
// bundle-absolute form, resolved as if the body still lived at id.
//
// This is what a move owes the entry that moved. Links are derived from
// the body against the entry's own id (design doc 0024), so a relative
// target reads differently the moment the entry changes directory:
// "./gross.md" in metrics/revenue means metrics/gross, and the same three
// words in insights/revenue mean insights/gross. Nothing in the body
// changed, so nothing looks wrong — the edge just points somewhere else,
// or nowhere, the next time the entry is written.
//
// Every in-bundle target is rewritten, a file's as well as a concept's:
// "../seeds/orders.csv" breaks the same way "./gross.md" does, and a
// path field is absolutized whatever it names (MovePathValue).
// Absolute is the one form a move cannot reinterpret, which is the same
// reasoning 0024 §3.5 applies to the links that point at a moved entry.
// Targets that already carry a fragment keep it.
func AbsolutizeBodyLinks(id, body string) string {
	return rewriteBody(body, func(target string) string {
		path, frag := splitFragment(target)
		if path == "" || strings.HasPrefix(path, "/") || schemeRe.MatchString(path) {
			return target // already absolute, or not an in-bundle target at all
		}
		resolved := resolveFileTarget(id, path)
		if resolved == "" {
			return target
		}
		return "/" + EncodeTarget(resolved) + frag
	})
}

// RewriteBodyFileLinks rewrites the links and images that resolve to a
// file a move carried, so they name where it went. moved maps the old
// bundle path of each file that moved to its new one; id is the entry
// whose body this is, which relative targets resolve against.
//
// The map holds the files that really moved, not the directories they
// moved under, because a `.md` path under a moved concept's namespace may
// be a concept that stays where it is (design doc 0075 §5) or a markdown
// file that went with the namespace (decision 0162), and only what was
// there says which. A rewritten target is bundle-absolute, as
// RewriteBodyLinks writes one.
func RewriteBodyFileLinks(id, body string, moved map[string]string) string {
	if len(moved) == 0 {
		return body
	}
	return rewriteBody(body, func(target string) string {
		path, frag := splitFragment(target)
		to, ok := moved[resolveFileTarget(id, path)]
		if !ok {
			return target
		}
		return "/" + EncodeTarget(to) + frag
	})
}

// splitFragment separates a link target from its "#anchor" or "?query"
// tail, which a rewrite must carry over rather than drop.
func splitFragment(target string) (path, frag string) {
	if i := strings.IndexAny(target, "#?"); i >= 0 {
		return target[:i], target[i:]
	}
	return target, ""
}

// rewriteBody applies rewriteTarget to every link target in the body's
// prose, leaving fenced code blocks and inline code spans alone — the
// same reading LinksFromBody gives them, so a rewrite never invents an
// edge an example was not.
func rewriteBody(body string, rewriteTarget func(string) string) string {
	if body == "" {
		return body
	}
	var b strings.Builder
	var fence codeFence
	for i, line := range strings.Split(body, "\n") {
		if i > 0 {
			b.WriteString("\n")
		}
		if !fence.code(line) {
			line = rewriteLine(line, rewriteTarget)
		}
		b.WriteString(line)
	}
	return b.String()
}

// rewriteLine applies rewriteTarget to every destination spelled on one
// prose line — an inline link's, or a reference definition's — leaving
// inline code spans untouched. A reference-style link spells no
// destination of its own; its definition is rewritten instead.
func rewriteLine(line string, rewriteTarget func(string) string) string {
	masked := maskCode(line)
	var spans [][2]int
	if _, span, _, ok := linkDefinition(masked); ok {
		spans = append(spans, span)
	} else {
		scanLinks(masked, 0, len(masked), nil, func(_ bodyLink, lo, hi int) {
			if lo >= 0 {
				spans = append(spans, [2]int{lo, hi})
			}
		})
	}
	// Applied right-to-left so earlier offsets stay valid.
	slices.SortFunc(spans, func(a, b [2]int) int { return a[0] - b[0] })
	for _, s := range slices.Backward(spans) {
		if t := rewriteTarget(line[s[0]:s[1]]); t != line[s[0]:s[1]] {
			line = line[:s[0]] + t + line[s[1]:]
		}
	}
	return line
}

// FilesFromBody extracts the bundle paths at which an entry's body may be
// pointing at a file: the images it embeds and every in-bundle link
// target, as a path. id is the entry's own id, which relative targets
// resolve against.
//
// A `.md` target is among them. Whether it names a concept or a file is
// a question about what sits at the path (OKF SPEC §6.1: a link to a file
// that is not a concept is valid, and refers to no concept), and since
// decision 0162 a markdown file without a type is a file at its own
// `.md` path. The body cannot say which, and the answer changes whenever
// either is put or deleted, so the target is recorded both here and by
// LinksFromBody, and the read decides: a file object at the path is
// attributed to the entry (decision 0165). The entry's own document is
// left out — nothing but the entry can sit at its path.
//
// This is one half of how a file is attributed to an entry (design doc
// 0046 §3.3) — the other half is living under the entry's own `<id>/`
// namespace, which is a question about the path and needs no parsing.
// Attribution is derived rather than recorded because a bundle carries
// no place to record it: what says a diagram belongs to a metric is that
// the metric's document shows it.
//
// LinksFromBody is the same walk over the same prose. The two are
// separate functions rather than one returning both because their
// results mean different things — an edge between concepts is
// knowledge, and a file reference is an ingredient — and they are
// indexed and asked about separately.
func FilesFromBody(id, body string) []string {
	var files []string
	seen := map[string]bool{ConceptPath(id): true}
	for _, l := range bodyLinks(body) {
		p := resolveFileTarget(id, l.target)
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		files = append(files, p)
	}
	return files
}

// resolveFileTarget turns one link target into the bundle path it names,
// or "" when it names none: an external URL, an anchor, or a path that
// climbs out of the bundle. A `.md` path is returned like any other;
// what sits there decides whether it is a file (FilesFromBody).
func resolveFileTarget(id, target string) string {
	target, _ = splitFragment(target)
	if target == "" || schemeRe.MatchString(target) {
		return ""
	}
	decoded := DecodeTarget(target)
	// A path whose last segment is empty, "." or ".." names a directory
	// (RFC 3986 §5.2.4 keeps the trailing slash those leave), which is
	// neither a file nor a concept. Resolving cleaned that slash away, so
	// a move turned [x](orders.md/) and [x](orders.md/.) into links to the
	// concept orders.
	if last := decoded[strings.LastIndexByte(decoded, '/')+1:]; last == "" || last == "." || last == ".." {
		return ""
	}
	p, ok := resolvePath(id, decoded)
	if !ok || strings.ContainsFunc(p, unicode.IsControl) {
		return ""
	}
	return Normalize(p)
}
