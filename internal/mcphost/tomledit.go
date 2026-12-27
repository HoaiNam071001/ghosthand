package mcphost

import (
	"bytes"
	"encoding/json"
	"errors"
	"slices"
	"strings"
)

// Codex dùng TOML. Không cần đọc cả ngôn ngữ: chỉ quét ra tên bảng và khoá đứng đầu dòng (bỏ qua chuỗi nhiều dòng, mảng
// nhiều dòng, ghi chú) để thêm / bỏ đúng một khối [mcp_servers.ghosthand] và đọc lại `command` của nó.

const tomlTable = "mcp_servers"

var (
	errTOMLBroken = errors.New("file TOML hỏng (chuỗi hoặc mảng chưa đóng)")
	errTOMLInline = errors.New("mục viết theo dạng Ghosthand không tự sửa được")
)

// tomlItem – một dòng `[bảng]` hoặc `khoá = …`.
type tomlItem struct {
	at     int      // đầu dòng
	end    int      // hết dòng / hết giá trị nhiều dòng, chưa gồm ký tự xuống dòng
	header bool     // [bảng] / [[bảng]]
	name   []string // tên tách theo dấu chấm
	val    int      // vị trí giá trị (chỉ với khoá)
}

func scanTOML(b []byte) ([]tomlItem, error) {
	var out []tomlItem
	i := 0
	if bytes.HasPrefix(b, utf8BOM) {
		i = len(utf8BOM)
	}
	for i < len(b) {
		at := i
		i = skip(b, i, " \t\r\n")
		if i >= len(b) {
			break
		}
		if b[i] == '#' {
			i = lineEnd(b, i)
			continue
		}
		if j := bytes.LastIndexByte(b[at:i], '\n'); j >= 0 {
			at += j + 1
		}
		it := tomlItem{at: at, header: b[i] == '['}
		it.name, i = tomlName(b, skip(b, i, "["))
		if !it.header {
			if i >= len(b) || b[i] != '=' {
				return nil, errTOMLBroken
			}
			it.val = skip(b, i+1, " \t")
			i = it.val
		}
		var ok bool
		if i, ok = tomlValueEnd(b, i, it.header); !ok {
			return nil, errTOMLBroken
		}
		it.end = i
		out = append(out, it)
	}
	return out, nil
}

// tomlName đọc `a.b."c d"` tới `=`, `]` hoặc hết dòng.
func tomlName(b []byte, i int) ([]string, int) {
	var parts []string
	var cur strings.Builder
	for ; i < len(b); i++ {
		switch c := b[i]; c {
		case '=', ']', '\n':
			return append(parts, cur.String()), i
		case '.':
			parts = append(parts, cur.String())
			cur.Reset()
		case ' ', '\t', '\r':
		case '"', '\'':
			end, ok := tomlString(b, i)
			if !ok {
				return parts, len(b)
			}
			cur.WriteString(tomlText(b[i:end]))
			i = end - 1
		default:
			cur.WriteByte(c)
		}
	}
	return append(parts, cur.String()), i
}

// tomlValueEnd đi tới hết dòng, coi mảng / bảng inline nhiều dòng là một giá trị.
func tomlValueEnd(b []byte, i int, header bool) (int, bool) {
	depth := 0
	for i < len(b) {
		switch b[i] {
		case '"', '\'':
			end, ok := tomlString(b, i)
			if !ok {
				return i, false
			}
			i = end
			continue
		case '#':
			i = lineEnd(b, i)
			continue
		case '[', '{':
			depth++
		case ']', '}':
			if !header { // dấu [ mở tên bảng đã bỏ qua trước đó
				depth--
			}
		case '\n':
			if depth <= 0 {
				return trimCR(b, i), true
			}
		}
		i++
	}
	return i, depth <= 0
}

// tomlString – vị trí ngay sau chuỗi bắt đầu ở i ("…", '…', """…""", ”'…”').
func tomlString(b []byte, i int) (int, bool) {
	q := b[i]
	if triple := bytes.Repeat([]byte{q}, 3); bytes.HasPrefix(b[i:], triple) {
		for j := i + 3; j < len(b); j++ {
			if q == '"' && b[j] == '\\' {
				j++
			} else if bytes.HasPrefix(b[j:], triple) {
				for j++; j+2 < len(b) && b[j+2] == q; j++ { // chuỗi kết thúc bằng dấu nháy: """a""""
				}
				return j + 2, true
			}
		}
		return len(b), false
	}
	for j := i + 1; j < len(b) && b[j] != '\n'; j++ {
		if q == '"' && b[j] == '\\' {
			j++
		} else if b[j] == q {
			return j + 1, true
		}
	}
	return len(b), false
}

// tomlText – nội dung chuỗi một dòng (chuỗi "…" của TOML đọc được như JSON với các ký tự thoát thường gặp).
func tomlText(raw []byte) string {
	var s string
	if len(raw) >= 2 && raw[0] == '\'' {
		return string(raw[1 : len(raw)-1])
	}
	_ = json.Unmarshal(raw, &s)
	return s
}

func lineEnd(b []byte, i int) int {
	if j := bytes.IndexByte(b[i:], '\n'); j >= 0 {
		return i + j
	}
	return len(b)
}

func trimCR(b []byte, i int) int {
	if i > 0 && b[i-1] == '\r' {
		return i - 1
	}
	return i
}

// tomlEntry – khối của ghosthand: from..to gồm bảng con, chưa gồm ký tự xuống dòng cuối; keys là các khoá của bảng chính.
type tomlEntry struct {
	from, to int
	keys     map[string]tomlItem
}

func findTOML(b []byte) (*tomlEntry, error) {
	items, err := scanTOML(b)
	if err != nil {
		return nil, err
	}
	var e *tomlEntry
	var table []string
	closed := false
	for _, it := range items {
		full := it.name
		if it.header {
			table = it.name
		} else {
			full = append(slices.Clone(table), it.name...)
		}
		ours := len(full) >= 2 && full[0] == tomlTable && full[1] == ServerName
		if !ours {
			if len(full) == 1 && full[0] == tomlTable && !it.header {
				return nil, errTOMLInline // mcp_servers = { … }
			}
			closed = e != nil
			continue
		}
		if closed || (e == nil && !it.header) {
			return nil, errTOMLInline // `ghosthand = {…}`, `mcp_servers.ghosthand.command = …`, hoặc khối nằm rải
		}
		if e == nil {
			if len(full) != 2 {
				return nil, errTOMLInline // chỉ có bảng con
			}
			e = &tomlEntry{from: it.at, keys: map[string]tomlItem{}}
		}
		if !it.header && len(table) == 2 && len(it.name) == 1 {
			e.keys[it.name[0]] = it
		}
		e.to = it.end
	}
	return e, nil
}

func (e *tomlEntry) text(b []byte, key string) string {
	it, ok := e.keys[key]
	if !ok || it.val >= len(b) || (b[it.val] != '"' && b[it.val] != '\'') {
		return ""
	}
	end, _ := tomlString(b, it.val)
	return tomlText(b[it.val:end])
}

func tomlBlock(exe, nl string) string {
	return "[" + tomlTable + "." + ServerName + "]" + nl + "command = " + string(mustJSON(exe)) + nl + `args = ["` + mcpArg + `"]`
}

// tomlSet thêm khối ở cuối file (cách một dòng trống), hoặc sửa command / args của khối đang có.
func tomlSet(b []byte, exe string) ([]byte, error) {
	e, err := findTOML(b)
	if err != nil {
		return nil, err
	}
	nl := "\n"
	if bytes.Contains(b, []byte("\r\n")) {
		nl = "\r\n"
	}
	if e == nil {
		block := tomlBlock(exe, nl) + nl
		if len(b) > 0 {
			block = nl + block
		}
		return append(slices.Clone(b), block...), nil
	}
	cmd, ok := e.keys["command"]
	if !ok { // mục nối bằng URL → thay cả khối
		return splice(b, e.from, e.to, []byte(tomlBlock(exe, nl))), nil
	}
	line := []byte("command = " + string(mustJSON(exe)))
	if _, ok := e.keys["args"]; !ok {
		line = append(line, nl+`args = ["`+mcpArg+`"]`...)
	}
	return splice(b, cmd.at, cmd.end, line), nil
}

func tomlRemove(b []byte) ([]byte, error) {
	e, err := findTOML(b)
	if err != nil || e == nil {
		return b, err
	}
	from, to := e.from, min(lineEnd(b, e.to)+1, len(b)) // gồm ký tự xuống dòng cuối khối
	if from > 0 && b[from-1] == '\n' {
		// bỏ luôn xuống dòng tomlSet đã thêm; giữa hai dòng liền nhau thì để, không thì chúng dính vào nhau
		if before := trimCR(b, from-1); to == len(b) || (before > 0 && b[before-1] == '\n') {
			from = before
		}
	}
	return splice(b, from, to, nil), nil
}
