package mcphost

import (
	"bytes"
	"encoding/json"
	"errors"
	"slices"
	"strings"
)

// Chèn / xoá đúng một mục trên VĂN BẢN JSON gốc: đọc vào map rồi ghi lại thì xáo thứ tự khoá, đổi dạng số lớn của
// người dùng. Quy ước để gỡ ra đúng từng byte ban đầu:
//   - khối đã có mục → thêm sau mục cuối, khoảng trắng chép từ mục cuối;
//   - khối rỗng có sẵn `{}` → chèn sát dấu `{`, gỡ thì trả lại khối rỗng;
//   - khối do gói này tạo → luôn có khoảng trắng sau `{`, gỡ mục cuối thì bỏ cả khối.

var (
	errNotJSON   = errors.New("không phải JSON thuần (hỏng hoặc có ghi chú)")
	errNotObject = errors.New("cấu trúc file lạ")
	utf8BOM      = []byte("\xef\xbb\xbf")
)

type member struct {
	key              string
	keyAt, valAt, to int // vị trí khoá, giá trị, hết giá trị
}

type object struct {
	open    int // vị trí `{`
	members []member
}

func (o object) index(key string) int {
	return slices.IndexFunc(o.members, func(m member) bool { return m.key == key })
}

// scanObject đọc các mục của khối `{…}` bắt đầu ở at (văn bản đã biết là JSON hợp lệ).
func scanObject(b []byte, at int) (object, error) {
	o := object{open: at}
	if at >= len(b) || b[at] != '{' {
		return o, errNotObject
	}
	dec := json.NewDecoder(bytes.NewReader(b[at:]))
	if _, err := dec.Token(); err != nil {
		return o, err
	}
	pos := at + 1
	for dec.More() {
		m := member{keyAt: skip(b, pos, " \t\r\n,")}
		tok, err := dec.Token()
		if err != nil {
			return o, err
		}
		m.key, _ = tok.(string)
		m.valAt = skip(b, at+int(dec.InputOffset()), " \t\r\n:")
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return o, err
		}
		m.to = m.valAt + len(raw)
		pos = m.to
		o.members = append(o.members, m)
	}
	return o, nil
}

func skip(b []byte, i int, cut string) int {
	for i < len(b) && strings.IndexByte(cut, b[i]) >= 0 {
		i++
	}
	return i
}

// root kiểm tra cả file rồi trả vị trí khối ngoài cùng (sau BOM).
func root(b []byte) (int, error) {
	start := 0
	if bytes.HasPrefix(b, utf8BOM) {
		start = len(utf8BOM)
	}
	if !json.Valid(b[start:]) {
		return 0, errNotJSON
	}
	return skip(b, start, " \t\r\n"), nil
}

func isBlank(b []byte) bool { return len(bytes.TrimSpace(bytes.TrimPrefix(b, utf8BOM))) == 0 }

// jsonGet – văn bản của giá trị tại path; nil = không có.
func jsonGet(b []byte, path ...string) (json.RawMessage, error) {
	if isBlank(b) {
		return nil, nil
	}
	at, err := root(b)
	if err != nil {
		return nil, err
	}
	to := len(b)
	for _, k := range path {
		o, err := scanObject(b, at)
		if err != nil {
			return nil, err
		}
		i := o.index(k)
		if i < 0 {
			return nil, nil
		}
		at, to = o.members[i].valAt, o.members[i].to
	}
	return b[at:to], nil
}

// jsonSet đặt giá trị tại path, tạo các khối cha còn thiếu.
func jsonSet(b []byte, v any, path ...string) ([]byte, error) {
	if isBlank(b) {
		bom := b[:len(b)-len(bytes.TrimPrefix(b, utf8BOM))]
		return append(slices.Clone(bom), snippet(path, v)+"\n"...), nil
	}
	at, err := root(b)
	if err != nil {
		return nil, err
	}
	st := style{unit: "  ", nl: "\n"}
	for depth, k := range path {
		o, err := scanObject(b, at)
		if err != nil {
			return nil, err
		}
		st = st.of(b, o, depth+1)
		if i := o.index(k); i < 0 {
			return insertMember(b, o, st, k, nest(path[depth+1:], v)), nil
		} else if depth == len(path)-1 {
			m := o.members[i]
			return splice(b, m.valAt, m.to, layoutJSON(mustJSON(v), st.indent, st.unit, st.nl)), nil
		} else {
			at = o.members[i].valAt
		}
	}
	return nil, errNotObject
}

// jsonRemove bỏ mục tại path (và khối cha do jsonSet tạo ra). Không có mục = giữ nguyên.
func jsonRemove(b []byte, path ...string) ([]byte, error) {
	if raw, err := jsonGet(b, path...); err != nil || raw == nil {
		return b, err
	}
	at, _ := root(b)
	var from, to int
	fixed := false // đã gặp khối cha phải giữ lại → chỉ mục con mới bị xoá
	type level struct {
		o object
		i int
	}
	var levels []level
	for _, k := range path {
		o, err := scanObject(b, at)
		if err != nil {
			return nil, err
		}
		i := o.index(k)
		levels = append(levels, level{o, i})
		at = o.members[i].valAt
	}
	for d := len(levels) - 1; d >= 0 && !fixed; d-- {
		o, i := levels[d].o, levels[d].i
		m := o.members[i]
		switch {
		case i > 0:
			from, to = o.members[i-1].to, m.to
		case len(o.members) > 1:
			from, to = m.keyAt, o.members[1].keyAt
		default:
			from, to = m.keyAt, m.to
		}
		fixed = len(o.members) > 1 || m.keyAt == o.open+1
	}
	return splice(b, from, to, nil), nil
}

// style – cách trình bày chép theo file: xuống dòng, thụt lề của mục ở khối đang xét, bước thụt lề; nl rỗng = viết một dòng.
type style struct{ indent, unit, nl string }

func (s style) of(b []byte, o object, depth int) style {
	if len(o.members) == 0 {
		return style{indent: s.indent + s.unit, unit: s.unit, nl: s.nl}
	}
	lead := leadOf(b, o)
	i := strings.LastIndexByte(lead, '\n')
	if i < 0 {
		return style{unit: s.unit}
	}
	out := style{indent: lead[i+1:], unit: s.unit, nl: "\n"}
	if strings.Contains(lead, "\r\n") {
		out.nl = "\r\n"
	}
	if n := len(out.indent); n > 0 && n%depth == 0 {
		out.unit = out.indent[:n/depth]
	}
	return out
}

// leadOf – khoảng trắng đứng trước khoá của mục cuối.
func leadOf(b []byte, o object) string {
	at := o.members[len(o.members)-1].keyAt
	from := at
	for from > 0 && strings.IndexByte(" \t\r\n", b[from-1]) >= 0 {
		from--
	}
	return string(b[from:at])
}

func insertMember(b []byte, o object, st style, key string, v []byte) []byte {
	body := append(mustJSON(key), ':', ' ')
	body = append(body, layoutJSON(v, st.indent, st.unit, st.nl)...)
	if len(o.members) == 0 {
		return splice(b, o.open+1, o.open+1, body)
	}
	at := o.members[len(o.members)-1].to
	return splice(b, at, at, append([]byte(","+leadOf(b, o)), body...))
}

func nest(path []string, v any) []byte {
	for i := len(path) - 1; i >= 0; i-- {
		v = map[string]any{path[i]: v}
	}
	return mustJSON(v)
}

// layoutJSON trình bày lại JSON theo style; một dòng thì vẫn để khoảng trắng sau `{` (dấu hiệu khối do gói này tạo).
func layoutJSON(b []byte, prefix, unit, nl string) []byte {
	var out bytes.Buffer
	if nl == "" {
		inStr := false
		for i, c := range b {
			out.WriteByte(c)
			if c == '"' && (i == 0 || !escaped(b, i)) {
				inStr = !inStr
			}
			if !inStr && (c == '{' || c == ',' || c == ':') {
				out.WriteByte(' ')
			}
		}
		return out.Bytes()
	}
	if err := json.Indent(&out, b, prefix, unit); err != nil {
		return b
	}
	return bytes.ReplaceAll(out.Bytes(), []byte("\n"), []byte(nl))
}

func escaped(b []byte, i int) bool {
	n := 0
	for j := i - 1; j >= 0 && b[j] == '\\'; j-- {
		n++
	}
	return n%2 == 1
}

// mustJSON – không đổi < > & thành \u003c (đường dẫn của người dùng có thể có).
func mustJSON(v any) []byte {
	if raw, ok := v.([]byte); ok {
		return raw
	}
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v) // chỉ kiểu do gói này dựng – không lỗi được
	return bytes.TrimSpace(out.Bytes())
}

func splice(b []byte, from, to int, mid []byte) []byte {
	out := make([]byte, 0, len(b)-(to-from)+len(mid))
	out = append(out, b[:from]...)
	out = append(out, mid...)
	return append(out, b[to:]...)
}
