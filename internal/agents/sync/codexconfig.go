package sync

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/pelletier/go-toml/v2"

	"github.com/Nivl/config/internal/dryrun"
	"github.com/Nivl/config/internal/managedblock"
)

// UpsertOpts carries the knobs CodexConfig and CodexHooks take from
// the cmd layer.
type UpsertOpts struct {
	// Reporter is told about every write, or the would-be write in
	// dry-run mode. Required. Pass dryrun.NewNullReporter() to ignore.
	Reporter dryrun.Reporter
	// Out receives the line CodexConfig prints for each key it moves
	// out of the managed block. nil discards it.
	Out io.Writer
	// DryRun suppresses every write and backup.
	DryRun bool
}

// CodexConfigNotice is the notice line inside the managed block of
// ~/.codex/config.toml. It names the command that rewrites the block.
const CodexConfigNotice = "# Do not edit this block by hand. It is rewritten by `melvin-config agents sync --agent codex`."

// warpPlugin is the plugin table that carried the three top-level keys
// by mistake.
var warpPlugin = []string{"plugins", "warp@codex-warp"}

// misplacedWarpKeys are the keys removed from warpPlugin. They belong
// at the top level, where the managed block sets them.
var misplacedWarpKeys = []string{"approval_policy", "default_permissions", "sandbox_mode"}

// pilotProfile is the permission profile the managed block now sets as
// top-level dotted keys. A [permissions.migration-pilot...] table
// outside the block would redefine it, which TOML refuses.
var pilotProfile = []string{"permissions", "migration-pilot"}

// mcpServers is the key prefix of every MCP server. Their lines can
// hold credentials, so they are never removed, changed or reported.
var mcpServers = []string{"mcp_servers"}

// tomlStmtKind tells what a statement of a TOML file is.
type tomlStmtKind int

const (
	// stmtTrivia is a blank or comment-only line.
	stmtTrivia tomlStmtKind = iota
	// stmtHeader is a [table] or [[array]] header line.
	stmtHeader
	// stmtKey is a key/value pair, possibly spanning several lines.
	stmtKey
)

// tomlStmt is one statement of a TOML file, as a span of whole lines.
type tomlStmt struct {
	// table is the table the statement sits in. For a header it is the
	// header's own path.
	table []string
	// key is the dotted key of a stmtKey, relative to table.
	key []string
	// start and end are the line span, end exclusive.
	start, end int
	// kind says what the statement is.
	kind tomlStmtKind
	// fenced is true inside the managed block, markers included.
	fenced bool
}

// fullPath returns the statement's key path from the root table.
func (s tomlStmt) fullPath() []string {
	return append(slices.Clone(s.table), s.key...)
}

// isMcp reports whether the statement is an MCP server line: a header,
// key or comment in an [mcp_servers.*] table, or a dotted key under
// mcp_servers anywhere.
func (s tomlStmt) isMcp() bool {
	return hasPrefix(s.fullPath(), mcpServers)
}

// CodexConfig upserts shared_config/.codex/config.managed.toml as a managed block at the top of
// ~/.codex/config.toml. On every sync it also removes, after a .bkp backup beside the file:
// the unfenced [permissions.migration-pilot*] tables, and approval_policy, default_permissions and
// sandbox_mode inside [plugins."warp@codex-warp"]. The same keys at the top level outside the block
// are also removed. Every other line is preserved byte for byte.
//
// The removal is not gated to a first run. It runs on every sync, so
// a key put back by hand or by Codex is removed again.
//
// The warp keys go in their table form and as dotted keys, at the top
// level (plugins."warp@codex-warp".sandbox_mode) or under [plugins].
// An inline-table value for the plugin is left alone. "The same keys"
// means any unfenced top-level key that the block also sets, or that
// is a prefix of one it sets, or the reverse. A dotted key under
// permissions.migration-pilot in a [permissions] table goes too. A
// [permissions] header outside the block is an error, since TOML
// refuses it after the block's dotted keys and removing it could drop
// other profiles.
//
// A key inside the fence that the payload does not set, such as one
// Codex wrote there itself, is moved to just below the end marker with
// its bytes kept, and a line naming the key goes to opts.Out.
//
// MCP server lines are never removed or changed. If the result would
// differ from the original in any non-blank MCP line, CodexConfig
// refuses and writes nothing. The before and after text given to the
// reporter goes through maskConfig.
//
// Before any write over an existing file, the whole original is copied
// to <path>.<YYYYMMDDHHMMSS>.bkp, mode 0600, with a -N suffix when that
// name is taken. It sits beside the original, out of the repo checkout,
// because it can hold MCP credentials. The result must parse as TOML
// or nothing is written. Errors name line numbers only, never a line's
// text.
func CodexConfig(path string, managed []byte, opts UpsertOpts) error {
	payload := strings.TrimRight(string(managed), "\n")
	managedPaths, err := managedKeyPaths(payload)
	if err != nil {
		return err
	}

	existing, err := os.ReadFile(path) //nolint:gosec // the caller's ~/.codex/config.toml, read by design
	missing := errors.Is(err, os.ErrNotExist)
	if err != nil && !missing {
		return fmt.Errorf("read %s: %w", path, err)
	}

	unfenced, moved, dropped, err := moveForeignFencedKeys(string(existing), managedPaths, path)
	if err != nil {
		return err
	}
	stripped, _, err := stripMisplaced(unfenced, managedPaths, path)
	if err != nil {
		return err
	}
	next, err := managedblock.ComputeNextNotice(stripped, payload, nil, path, managedblock.PositionTop, CodexConfigNotice)
	if err != nil {
		return fmt.Errorf("compute managed block: %w", err)
	}
	if next == string(existing) {
		opts.Reporter.FileNoOp(path, "managed block in sync")
		return nil
	}
	if err := checkParses(next, path); err != nil {
		return err
	}
	if err := checkMcpUnchanged(string(existing), next, path); err != nil {
		return err
	}

	opts.Reporter.FileChange(path, []byte(maskConfig(string(existing), managedPaths)), []byte(maskConfig(next, managedPaths)), "codex managed config")
	out := opts.Out
	if out == nil {
		out = io.Discard
	}
	moveVerb, dropVerb := "moved", "removed"
	if opts.DryRun {
		moveVerb, dropVerb = "would move", "would remove"
	}
	for _, name := range moved {
		_, _ = fmt.Fprintf(out, "codex: %s %s out of the managed block in %s, since the generated config does not set it\n", moveVerb, name, path)
	}
	for _, name := range dropped {
		_, _ = fmt.Fprintf(out, "codex: %s %s from the managed block in %s, since it conflicts with the generated config\n", dropVerb, name, path)
	}
	if opts.DryRun {
		return nil
	}
	perm := os.FileMode(0o600)
	if !missing {
		if _, err := backupConfig(path, existing, time.Now()); err != nil {
			return err
		}
		info, err := os.Stat(path)
		if err != nil {
			return fmt.Errorf("stat %s: %w", path, err)
		}
		perm = info.Mode().Perm()
	} else if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("mkdir %s: %w", filepath.Dir(path), err)
	}
	if err := managedblock.WriteFileAtomic(path, next, perm); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

// managedKeyPaths returns the full key path of every key the managed
// payload sets. The payload is top-level keys only, so a header in it
// is an error.
func managedKeyPaths(payload string) ([][]string, error) {
	stmts, _, err := scanTOML(payload)
	if err != nil {
		return nil, fmt.Errorf("parse managed config: %w", err)
	}
	var out [][]string
	for _, s := range stmts {
		switch s.kind {
		case stmtHeader:
			return nil, fmt.Errorf("managed config line %d: table headers are not allowed", s.start+1)
		case stmtKey:
			out = append(out, s.fullPath())
		case stmtTrivia:
		}
	}
	return out, nil
}

// moveForeignFencedKeys moves every key statement inside the fence
// whose path the payload does not set to just below the end marker,
// keeping its lines' bytes. A foreign key that a strip rule would
// remove outside the fence is not moved. It stays in the fence, so the
// block rewrite drops it. It returns the new content, the moved keys'
// dotted names and the dropped keys' dotted names.
func moveForeignFencedKeys(content string, managedPaths [][]string, path string) (moved string, names, dropped []string, err error) {
	stmts, lines, err := scanTOML(content)
	if err != nil {
		return "", nil, nil, fmt.Errorf("parse %s: %w", path, err)
	}
	endLine := -1
	var foreign []tomlStmt
	for _, s := range stmts {
		if !s.fenced {
			continue
		}
		if strings.TrimSpace(lines[s.start]) == managedblock.EndMarker {
			endLine = s.start
			continue
		}
		if s.kind != stmtKey || slices.ContainsFunc(managedPaths, func(m []string) bool { return slices.Equal(m, s.fullPath()) }) {
			continue
		}
		if dropKey(s, managedPaths) && !s.isMcp() {
			dropped = append(dropped, dottedName(s.fullPath()))
			continue
		}
		foreign = append(foreign, s)
	}
	if len(foreign) == 0 || endLine < 0 {
		return content, nil, dropped, nil
	}
	skip := make([]bool, len(lines))
	names = make([]string, 0, len(foreign))
	var movedText strings.Builder
	for _, s := range foreign {
		for i := s.start; i < s.end; i++ {
			skip[i] = true
			movedText.WriteString(lines[i])
		}
		names = append(names, dottedName(s.fullPath()))
	}
	var b strings.Builder
	for i, line := range lines {
		if skip[i] {
			continue
		}
		b.WriteString(line)
		if i == endLine {
			if !strings.HasSuffix(line, "\n") {
				b.WriteString("\n")
			}
			b.WriteString(movedText.String())
		}
	}
	return b.String(), names, dropped, nil
}

// dottedName renders a key path as TOML would write it, quoting any
// segment that is not a bare key.
func dottedName(path []string) string {
	parts := make([]string, len(path))
	for i, seg := range path {
		parts[i] = seg
		if !isBareKey(seg) {
			parts[i] = strconv.Quote(seg)
		}
	}
	return strings.Join(parts, ".")
}

// stripMisplaced returns content without the statements CodexConfig
// removes, and whether it removed any. See CodexConfig for the set.
func stripMisplaced(content string, managedPaths [][]string, path string) (stripped string, removed bool, err error) {
	stmts, lines, err := scanTOML(content)
	if err != nil {
		return "", false, fmt.Errorf("parse %s: %w", path, err)
	}

	drop := make([]bool, len(lines))
	sawHeader := false
	inDroppedTable := false
	lastDroppedEnd := -1
	for _, s := range stmts {
		if s.fenced {
			if sawHeader {
				return "", false, fmt.Errorf("%s line %d: the managed block sits below a table header, so its keys would land in that table; move it to the top or delete it", path, s.start+1)
			}
			continue
		}
		if s.kind == stmtHeader {
			sawHeader = true
			if slices.Equal(s.table, pilotProfile[:1]) {
				return "", false, fmt.Errorf("%s line %d: a [permissions] table conflicts with the managed block's permissions keys; resolve manually", path, s.start+1)
			}
			// Every header starts a new span, so a dropped table never
			// reaches back over the tables before it.
			inDroppedTable = hasPrefix(s.table, pilotProfile)
			lastDroppedEnd = -1
		}
		dropIt := false
		switch s.kind {
		case stmtHeader:
			dropIt = inDroppedTable
		case stmtKey:
			dropIt = inDroppedTable || dropKey(s, managedPaths)
		case stmtTrivia:
			// Trivia inside a dropped table goes with it, up to its
			// last key. What follows that key stays.
		}
		if s.isMcp() {
			dropIt = false
		}
		if !dropIt {
			continue
		}
		removed = true
		start := s.start
		if s.kind == stmtKey && inDroppedTable && lastDroppedEnd >= 0 {
			start = lastDroppedEnd
		}
		for i := start; i < s.end; i++ {
			drop[i] = true
		}
		if inDroppedTable {
			lastDroppedEnd = s.end
		}
	}
	for _, s := range stmts {
		if s.isMcp() && slices.Contains(drop[s.start:s.end], true) {
			return "", false, fmt.Errorf("%s line %d: refusing a change that would remove an MCP server line; nothing was written", path, s.start+1)
		}
	}
	if !removed {
		return content, false, nil
	}

	var b strings.Builder
	for i, line := range lines {
		if drop[i] {
			continue
		}
		// Removing a span between two blank lines would leave two in a
		// row. Keep only the first.
		if isBlank(line) && i > 0 && drop[i-1] && lastKeptBlank(lines, drop, i) {
			continue
		}
		b.WriteString(line)
	}
	out := b.String()
	if drop[len(drop)-1] {
		// A removal at the end would leave the blank line that stood
		// before it as the file's last line.
		out = strings.TrimRight(out, "\n")
		if out != "" {
			out += "\n"
		}
	}
	return out, true, nil
}

// dropKey reports whether an unfenced key statement is one CodexConfig
// removes: a misplaced warp key in any of its spellings, anything under
// the pilot profile, or a top-level key that collides with a key the
// managed block sets.
func dropKey(s tomlStmt, managedPaths [][]string) bool {
	full := s.fullPath()
	if len(full) == len(warpPlugin)+1 && hasPrefix(full, warpPlugin) && slices.Contains(misplacedWarpKeys, full[len(full)-1]) {
		return true
	}
	if hasPrefix(full, pilotProfile) {
		return true
	}
	if len(s.table) != 0 {
		return false
	}
	for _, m := range managedPaths {
		if hasPrefix(full, m) || hasPrefix(m, full) {
			return true
		}
	}
	return false
}

// lastKeptBlank reports whether the nearest kept line before i is
// blank. A file start counts as blank, so a removal at the top leaves
// no leading blank line.
func lastKeptBlank(lines []string, drop []bool, i int) bool {
	for j := i - 1; j >= 0; j-- {
		if !drop[j] {
			return isBlank(lines[j])
		}
	}
	return true
}

// isBlank reports whether line holds only whitespace.
func isBlank(line string) bool {
	return strings.TrimSpace(line) == ""
}

// hasPrefix reports whether path starts with prefix, segment by
// segment.
func hasPrefix(path, prefix []string) bool {
	return len(path) >= len(prefix) && slices.Equal(path[:len(prefix)], prefix)
}

// mcpLines returns the non-blank lines of every MCP statement in
// content, in order.
func mcpLines(content string) ([]string, error) {
	stmts, lines, err := scanTOML(content)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, s := range stmts {
		if !s.isMcp() {
			continue
		}
		for _, line := range lines[s.start:s.end] {
			if !isBlank(line) {
				out = append(out, strings.TrimRight(line, "\n"))
			}
		}
	}
	return out, nil
}

// checkMcpUnchanged refuses a result whose MCP lines differ from the
// original's. It is the last check before a write, whatever rule
// produced the change. Blank lines are not compared, since the blank
// collapse can move one across a table boundary.
func checkMcpUnchanged(before, after, path string) error {
	want, err := mcpLines(before)
	if err != nil {
		return fmt.Errorf("parse %s: %w", path, err)
	}
	got, err := mcpLines(after)
	if err != nil {
		return fmt.Errorf("parse the merged %s: %w", path, err)
	}
	if !slices.Equal(want, got) {
		return fmt.Errorf("%s: refusing a change that would alter an MCP server line; nothing was written", path)
	}
	return nil
}

// maskConfig returns content for the dry-run reporter, which prints
// diff context around changes. Any line outside the managed fence can
// hold a credential, such as a provider header, and so can an MCP line
// anywhere. In those lines every value becomes *** and every comment
// "# ***". A header keeps its brackets and path, and a trailing comment
// on it becomes " # ***". Key names and blank lines are kept. A
// multi-line value becomes one line. Inside the fence the markers,
// comments and headers are shown, and so is each key the payload sets.
// A fenced key the payload does not set is masked, since Codex or the
// user wrote it there.
func maskConfig(content string, managedPaths [][]string) string {
	stmts, lines, err := scanTOML(content)
	if err != nil {
		return "# (not shown: the file does not scan as TOML)\n"
	}
	var b strings.Builder
	for _, s := range stmts {
		if !maskStmt(s, managedPaths) {
			for _, line := range lines[s.start:s.end] {
				b.WriteString(line)
			}
			continue
		}
		first := lines[s.start]
		lead := first[:len(first)-len(strings.TrimLeft(first, " \t"))]
		body := strings.TrimLeft(first, " \t")
		switch s.kind {
		case stmtTrivia:
			if isBlank(first) {
				b.WriteString(first)
			} else {
				b.WriteString(lead + "# ***\n")
			}
		case stmtKey:
			_, rest, err := parseKey(body, '=')
			if err != nil {
				b.WriteString(lead + "***\n")
				continue
			}
			b.WriteString(lead + body[:len(body)-len(rest)] + " ***\n")
		case stmtHeader:
			// The brackets and path only. A trailing comment can hold
			// anything, so it is masked like the values.
			trimmed := strings.TrimSpace(first)
			_, rest, err := splitHeader(trimmed)
			if err != nil {
				b.WriteString(lead + "[***]\n")
				continue
			}
			head := trimmed[:len(trimmed)-len(rest)]
			if strings.TrimSpace(rest) != "" {
				head += " # ***"
			}
			b.WriteString(lead + head + "\n")
		}
	}
	return b.String()
}

// maskStmt reports whether maskConfig hides the values of s.
func maskStmt(s tomlStmt, managedPaths [][]string) bool {
	if s.isMcp() || !s.fenced {
		return true
	}
	if s.kind != stmtKey {
		return false
	}
	full := s.fullPath()
	return !slices.ContainsFunc(managedPaths, func(m []string) bool { return slices.Equal(m, full) })
}

// checkParses returns an error when content is not valid TOML. The
// error carries the position only, since the decoder's message can
// quote the file.
func checkParses(content, path string) error {
	var v map[string]any
	err := toml.Unmarshal([]byte(content), &v)
	if err == nil {
		return nil
	}
	var de *toml.DecodeError
	if errors.As(err, &de) {
		row, col := de.Position()
		return fmt.Errorf("%s: the merged config does not parse as TOML at line %d, column %d; nothing was written", path, row, col)
	}
	return fmt.Errorf("%s: the merged config does not parse as TOML; nothing was written", path)
}

// backupConfig writes content to a new file beside path, named
// <path>.<YYYYMMDDHHMMSS>.bkp with a -N suffix when taken, mode 0600.
// O_EXCL claims the name, so it never replaces an earlier backup. It
// returns the backup's path.
func backupConfig(path string, content []byte, now time.Time) (string, error) {
	return writeNewPrivate(path, content, now)
}

// writeNewPrivate writes content to a new file named
// <stem>.<YYYYMMDDHHMMSS>.bkp, with a -N suffix before .bkp when that
// name is taken, mode 0600. O_EXCL claims the name, so it never
// replaces an earlier backup. It returns the file's path.
func writeNewPrivate(stem string, content []byte, now time.Time) (string, error) {
	path := stem
	stem += "." + now.Format("20060102150405")
	for n := range maxBackupSuffix {
		dest := withSuffix(stem, n) + ".bkp"
		f, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) //nolint:gosec // dest is built from the caller's path
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return "", fmt.Errorf("create backup %s: %w", dest, err)
		}
		if _, err := f.Write(content); err != nil {
			_ = f.Close()
			return "", fmt.Errorf("write backup %s: %w", dest, err)
		}
		if err := f.Close(); err != nil {
			return "", fmt.Errorf("close backup %s: %w", dest, err)
		}
		return dest, nil
	}
	return "", fmt.Errorf("back up %s: %d names are taken", path, maxBackupSuffix)
}

// scanTOML splits content into lines, each keeping its "\n", and into
// statements over those lines. It understands enough TOML to find
// where each statement starts and ends: strings of all four kinds,
// arrays and inline tables across lines, and comments. It does not
// check values. Errors give a line number and never a line's text.
func scanTOML(content string) ([]tomlStmt, []string, error) {
	lines := strings.SplitAfter(content, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	var (
		stmts   []tomlStmt
		table   []string
		fenced  bool
		lx      tomlLexer
		current = -1
	)
	for i, line := range lines {
		if lx.inValue() {
			if err := lx.scan(line); err != nil {
				return nil, nil, fmt.Errorf("line %d: %w", i+1, err)
			}
			stmts[current].end = i + 1
			continue
		}
		trimmed := strings.TrimSpace(line)
		s := tomlStmt{table: table, key: nil, start: i, end: i + 1, kind: stmtTrivia, fenced: fenced}
		switch {
		case trimmed == managedblock.BeginMarker:
			fenced = true
			s.fenced = true
		case trimmed == managedblock.EndMarker:
			s.fenced = true
			fenced = false
		case trimmed == "" || trimmed[0] == '#':
		case trimmed[0] == '[':
			path, err := parseHeader(trimmed)
			if err != nil {
				return nil, nil, fmt.Errorf("line %d: %w", i+1, err)
			}
			s.kind = stmtHeader
			s.table = path
			table = path
		default:
			key, rest, err := parseKey(trimmed, '=')
			if err != nil {
				return nil, nil, fmt.Errorf("line %d: %w", i+1, err)
			}
			s.kind = stmtKey
			s.key = key
			if err := lx.scan(rest); err != nil {
				return nil, nil, fmt.Errorf("line %d: %w", i+1, err)
			}
		}
		stmts = append(stmts, s)
		current = len(stmts) - 1
	}
	if lx.inValue() {
		return nil, nil, errors.New("a value is not closed at end of file")
	}
	return stmts, lines, nil
}

// parseHeader returns the path of a [table] or [[array]] header line,
// trimmed of surrounding space.
func parseHeader(line string) ([]string, error) {
	path, _, err := splitHeader(line)
	return path, err
}

// splitHeader parses a header line trimmed of surrounding space. rest
// is the text after the closing bracket, which is empty or a comment
// once leading space is trimmed.
func splitHeader(line string) (path []string, rest string, err error) {
	body := line[1:]
	double := strings.HasPrefix(body, "[")
	if double {
		body = body[1:]
	}
	path, rest, err = parseKey(body, ']')
	if err != nil {
		return nil, "", err
	}
	if double {
		if !strings.HasPrefix(rest, "]") {
			return nil, "", errors.New("array table header is not closed")
		}
		rest = rest[1:]
	}
	if trimmed := strings.TrimSpace(rest); trimmed != "" && trimmed[0] != '#' {
		return nil, "", errors.New("unexpected text after table header")
	}
	return path, rest, nil
}

// parseKey reads a dotted key from s up to the terminator byte, which
// is '=' for a key/value line and ']' for a header. It returns the key
// segments and the text after the terminator.
func parseKey(s string, term byte) (segs []string, rest string, err error) {
	i := 0
	for {
		for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
			i++
		}
		if i >= len(s) {
			return nil, "", errors.New("key is not terminated")
		}
		var seg string
		switch s[i] {
		case '"':
			end := closingQuote(s, i+1)
			if end < 0 {
				return nil, "", errors.New("quoted key is not closed")
			}
			raw := s[i : end+1]
			if unq, err := strconv.Unquote(raw); err == nil {
				seg = unq
			} else {
				seg = raw[1 : len(raw)-1]
			}
			i = end + 1
		case '\'':
			end := strings.IndexByte(s[i+1:], '\'')
			if end < 0 {
				return nil, "", errors.New("literal key is not closed")
			}
			seg = s[i+1 : i+1+end]
			i += end + 2
		default:
			start := i
			for i < len(s) && isBareKeyByte(s[i]) {
				i++
			}
			if start == i {
				return nil, "", errors.New("empty key segment")
			}
			seg = s[start:i]
		}
		segs = append(segs, seg)
		for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
			i++
		}
		if i >= len(s) {
			return nil, "", errors.New("key is not terminated")
		}
		switch s[i] {
		case '.':
			i++
		case term:
			return segs, s[i+1:], nil
		default:
			return nil, "", errors.New("unexpected character in key")
		}
	}
}

// closingQuote returns the index of the '"' that closes a basic string
// whose body starts at from, honoring backslash escapes, or -1.
func closingQuote(s string, from int) int {
	for i := from; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '"':
			return i
		}
	}
	return -1
}

// isBareKeyByte reports whether c may appear in a bare TOML key.
func isBareKeyByte(c byte) bool {
	return c == '_' || c == '-' || ('a' <= c && c <= 'z') || ('A' <= c && c <= 'Z') || ('0' <= c && c <= '9')
}

// tomlLexer tracks whether a value is still open at the end of a line:
// inside a multi-line string, or inside brackets or braces.
type tomlLexer struct {
	// depth counts open '[' and '{' in the value.
	depth int
	// mlBasic is true inside a """ string.
	mlBasic bool
	// mlLiteral is true inside a ''' string.
	mlLiteral bool
}

// inValue reports whether the next line continues the current value.
func (l *tomlLexer) inValue() bool {
	return l.depth > 0 || l.mlBasic || l.mlLiteral
}

// scan advances the lexer over one chunk of value text.
func (l *tomlLexer) scan(s string) error {
	for i := 0; i < len(s); i++ {
		switch {
		case l.mlBasic:
			if s[i] == '\\' {
				i++
			} else if strings.HasPrefix(s[i:], `"""`) {
				l.mlBasic = false
				i += 2
				// A closing """ may be followed by up to two more quotes
				// that belong to the string.
				for i+1 < len(s) && s[i+1] == '"' {
					i++
				}
			}
		case l.mlLiteral:
			if strings.HasPrefix(s[i:], "'''") {
				l.mlLiteral = false
				i += 2
				for i+1 < len(s) && s[i+1] == '\'' {
					i++
				}
			}
		case s[i] == '#':
			return nil
		case strings.HasPrefix(s[i:], `"""`):
			l.mlBasic = true
			i += 2
		case strings.HasPrefix(s[i:], "'''"):
			l.mlLiteral = true
			i += 2
		case s[i] == '"':
			end := closingQuote(s, i+1)
			if end < 0 {
				return errors.New("string is not closed")
			}
			i = end
		case s[i] == '\'':
			end := strings.IndexByte(s[i+1:], '\'')
			if end < 0 {
				return errors.New("literal string is not closed")
			}
			i += end + 1
		case s[i] == '[' || s[i] == '{':
			l.depth++
		case s[i] == ']' || s[i] == '}':
			l.depth--
			if l.depth < 0 {
				return errors.New("unbalanced bracket")
			}
		}
	}
	return nil
}

// isBareKey reports whether seg can be written as a bare TOML key.
func isBareKey(seg string) bool {
	if seg == "" {
		return false
	}
	for i := range len(seg) {
		if !isBareKeyByte(seg[i]) {
			return false
		}
	}
	return true
}
