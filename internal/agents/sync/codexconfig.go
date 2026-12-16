package sync

import (
	"errors"
	"fmt"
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
	// StateDir is the target's state dir. CodexConfig keeps its backup
	// of config.toml under <StateDir>/backup.
	StateDir string
	// DryRun suppresses every write and backup.
	DryRun bool
}

// warpPluginTable is the plugin table that carried the three
// top-level keys by mistake.
var warpPluginTable = []string{"plugins", "warp@codex-warp"}

// misplacedWarpKeys are the keys removed from warpPluginTable. They
// belong at the top level, where the managed block sets them.
var misplacedWarpKeys = []string{"approval_policy", "default_permissions", "sandbox_mode"}

// pilotProfile is the permission profile the managed block now sets as
// top-level dotted keys. A [permissions.migration-pilot...] table
// outside the block would redefine it, which TOML refuses.
var pilotProfile = []string{"permissions", "migration-pilot"}

// mcpTable is the prefix of every MCP server table. Their lines can
// hold credentials and are never removed.
var mcpTable = []string{"mcp_servers"}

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

// CodexConfig upserts shared_config/.codex/config.managed.toml as a managed block at the top of
// ~/.codex/config.toml. On the first run it also removes, after a .bkp backup in the target StateDir:
// the unfenced [permissions.migration-pilot*] tables, and approval_policy, default_permissions and
// sandbox_mode inside [plugins."warp@codex-warp"]. The same keys at the top level outside the block
// are also removed. Every other line is preserved byte for byte.
//
// "The same keys" means any unfenced top-level key that the block also
// sets, or that is a prefix of one it sets, or the reverse. A dotted
// key under permissions.migration-pilot in a [permissions] table goes
// too. A [permissions] header outside the block is an error, since
// TOML refuses it after the block's dotted keys and removing it could
// drop other profiles. No line inside an [mcp_servers.*] table is ever
// removed.
//
// The backup is taken whenever lines are removed or the block is new,
// at <StateDir>/backup/config.toml.<YYYYMMDDHHMMSS>.bkp, mode 0600 in a
// 0700 dir, because the whole file can hold MCP credentials. The
// result must parse as TOML or nothing is written. Errors name line
// numbers only, never a line's text.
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

	stripped, removed, err := stripMisplaced(string(existing), managedPaths, path)
	if err != nil {
		return err
	}
	hadBlock := strings.Contains(string(existing), managedblock.BeginMarker)
	next, err := managedblock.ComputeNextAt(stripped, payload, nil, path, managedblock.PositionTop)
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

	opts.Reporter.FileChange(path, existing, []byte(next), "codex managed config")
	if opts.DryRun {
		return nil
	}
	perm := os.FileMode(0o600)
	if !missing {
		if removed || !hadBlock {
			if err := backupConfig(path, existing, opts.StateDir, time.Now()); err != nil {
				return err
			}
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
		dropIt := false
		switch s.kind {
		case stmtHeader:
			sawHeader = true
			if slices.Equal(s.table, pilotProfile[:1]) {
				return "", false, fmt.Errorf("%s line %d: a [permissions] table conflicts with the managed block's permissions keys; resolve manually", path, s.start+1)
			}
			inDroppedTable = hasPrefix(s.table, pilotProfile)
			dropIt = inDroppedTable
		case stmtKey:
			dropIt = inDroppedTable || dropKey(s, managedPaths)
		case stmtTrivia:
			// Trivia inside a dropped table goes with it, up to its
			// last key. What follows that key stays, see below.
		}
		if hasPrefix(s.table, mcpTable) {
			// The rules above cannot reach this table. The guard keeps
			// a later rule from removing a credential line by mistake.
			dropIt = false
		}
		if !dropIt {
			continue
		}
		removed = true
		start := s.start
		if inDroppedTable && lastDroppedEnd >= 0 {
			start = lastDroppedEnd
		}
		for i := start; i < s.end; i++ {
			drop[i] = true
		}
		lastDroppedEnd = -1
		if inDroppedTable {
			lastDroppedEnd = s.end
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
// removes: a misplaced key in the warp plugin table, anything under
// the pilot profile, or a top-level key that collides with a key the
// managed block sets.
func dropKey(s tomlStmt, managedPaths [][]string) bool {
	full := s.fullPath()
	if slices.Equal(s.table, warpPluginTable) && len(s.key) == 1 && slices.Contains(misplacedWarpKeys, s.key[0]) {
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

// backupConfig writes content to a new file under <stateDir>/backup,
// mode 0600, and makes that dir 0700. The name never replaces an
// earlier backup.
func backupConfig(path string, content []byte, stateDir string, now time.Time) error {
	if stateDir == "" {
		return fmt.Errorf("back up %s: no state dir set", path)
	}
	dir := filepath.Join(stateDir, "backup")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("mkdir %s: %w", dir, err)
	}
	// MkdirAll leaves the mode of a dir that already exists, such as one
	// a linked-dir backup made at 0755.
	if err := os.Chmod(dir, 0o700); err != nil { //nolint:gosec // a dir needs its exec bit, 0700 is owner-only
		return fmt.Errorf("chmod %s: %w", dir, err)
	}
	dest, err := freeBackupPath(filepath.Join(dir, filepath.Base(path)+"."+now.Format("20060102150405")+".bkp"))
	if err != nil {
		return err
	}
	f, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) //nolint:gosec // dest is built under the target's state dir
	if err != nil {
		return fmt.Errorf("create backup %s: %w", dest, err)
	}
	if _, err := f.Write(content); err != nil {
		_ = f.Close()
		return fmt.Errorf("write backup %s: %w", dest, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close backup %s: %w", dest, err)
	}
	return nil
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
	closer := byte(']')
	body := line[1:]
	double := strings.HasPrefix(body, "[")
	if double {
		body = body[1:]
	}
	path, rest, err := parseKey(body, closer)
	if err != nil {
		return nil, err
	}
	if double {
		if !strings.HasPrefix(rest, "]") {
			return nil, errors.New("array table header is not closed")
		}
		rest = rest[1:]
	}
	rest = strings.TrimSpace(rest)
	if rest != "" && rest[0] != '#' {
		return nil, errors.New("unexpected text after table header")
	}
	return path, nil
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
