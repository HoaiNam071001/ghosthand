package mcpsrv

import (
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	manual "ghosthand/internal/guide"
	"ghosthand/internal/model"
	"ghosthand/internal/samples"
	"ghosthand/internal/script"
)

// tips – cách viết kịch bản bền (resource ghosthand://guide, get_step_types).
const tips = `Viết kịch bản bền:
- Ưu tiên mở thẳng URL / app (node open, URL có tham số tìm kiếm), phím tắt (key), tìm chữ trên màn hình (waitImage findBy "text" rồi clickImage imageSource "node") hơn toạ độ cứng – toạ độ hỏng khi cửa sổ dời / đổi cỡ.
- Sau khi mở app / trang: chờ thứ cần thấy (waitImage theo chữ, app waitStart) thay vì chỉ delayAfter cố định; delayAfter vài giây chỉ là dự phòng.
- Thao tác trên app desktop: mở đầu chuẩn app (kiểm tra) → open → app waitStart → window setBounds (xem flow) để cửa sổ luôn đúng chỗ.
- Mật khẩu / token / khoá API: KHÔNG ghi thẳng vào kịch bản. list_secrets cho tên bí mật người dùng đã lưu → dùng {{secret.<tên>}} trong ô chữ (gõ, Chạy lệnh qua shellEnv, header http…); app điền giá trị lúc chạy và che trong kết quả. Chưa có bí mật cần dùng → bảo người dùng thêm ở Cài đặt → Bí mật.
- Việc app chưa có node (đọc file, GitHub, Sheets…) → list_mcp_servers xem server MCP ngoài người dùng đã thêm → node mcpTool (mcpServer = id, mcpTool, mcpArgs JSON theo args; tool ghi người dùng sẽ được hỏi). Chưa có server cần → bảo người dùng thêm ở Cài đặt → MCP server; AI không thêm / sửa server.
- Giá trị người dùng muốn đổi mỗi lần chạy (từ khoá, tên bài, người nhận) → khai báo inputs [{key, label, type, default}] và dùng {{key}} trong ô chữ.
- Làm cùng một việc cho từng dòng dữ liệu (danh sách khách, đơn hàng, file CSV / xlsx, mảng JSON từ http) → forEach: cổng item → thân vòng → cạnh quay lại forEach, cổng done đi tiếp; trong thân dùng {{nX.output.item}} / {{nX.output.item.<cột>}} – không chép node cho từng dòng.
- Làm cùng một việc cho từng nút / dòng đang hiện trên màn (mọi nút "Thêm", mọi giá trong bảng) → findAll (cùng cách tìm như waitImage) → forEach value {{n1.output.items}} → click points [{"xVar":"{{n2.output.item.x}}","yVar":"{{n2.output.item.y}}"}] → cạnh quay lại forEach.
- Tính / so số đọc được (tổng tiền, so giá với ngưỡng) → calc value "{{n3.output.text}} * 2 > 100" (biến chữ tự thành chuỗi, số kiểu 1.234 đ phải lấy số trước – textNumber → {{n4.output.value}}, hoặc elementRead readNumber) → if cond value {{n4.output.value}} eq true. Không dùng setVar để tính.
- Xử lý chữ đọc được: mỗi việc một node – textMatch (regex lấy mã / số điện thoại; không khớp → fail), textSplit ("a, b, c" → items cho forEach), textClean (bỏ dấu, hoa / thường, thay, gọn khoảng trắng), textNumber (lấy số / định dạng số / ngày). Không dùng calc hay setVar để xử lý chữ.
- Selector phần tử: nhãn có phần hay đổi ("Messenger, 1 unread", "Hộp thư (3)") → chỉ ghi phần cố định, không nháy kép: aria=Messenger (dạng chứa); gặp thì validate / create / update trả hints[].fix.
- Chờ có thể hết giờ → nối cổng fail (thử lại bằng counter + cạnh quay lại, hoặc end fail kèm message rõ ràng) thay vì để kịch bản dừng không rõ lý do.
- Toạ độ (click theo điểm) theo hệ của get_screen_info; chưa biết vị trí thì hỏi người dùng hoặc tìm theo chữ. Điểm đọc từ ảnh screenshot / describe_screen là toạ độ tuyệt đối trên màn hình: đặt coordSpace "absolute" cho node đó (mặc định "region" = cộng gốc vùng của kịch bản, sẽ lệch nếu kịch bản có region).
- Không dùng loại node không có trong danh sách. Ảnh mẫu (template) chỉ chụp được bằng app – AI dùng tìm theo chữ (findBy "text").
- Dạng gọn: node chỉ cần type + trường cần (còn lại lấy mặc định), id / ref tự đặt (s1, s2… / n1, n2… theo vị trí trong steps) nếu bỏ trống, không có flow / edges thì nối các node theo thứ tự bằng cổng success. Đã ghi flow / edges thì phải ghi đủ mọi cạnh, kể cả cạnh thẳng (không còn tự nối theo thứ tự).`

// debugTips – vòng thử – sửa, đọc lỗi node (get_step_types topic=debug; bản đầy đủ).
const debugTips = `Thử – sửa (chạy thật trên máy người dùng):
- Chưa biết màn hình có gì: describe_screen (chữ + khung + cửa sổ) trước, screenshot khi cần nhìn bố cục. Chọn nút / ô trong app: describe_screen elements=true hoặc screenshot marks=true cho số #N → suggest_selector {mark: N} trả selector bền (unique trước) để ghi vào selectors / occurrence / elementApp, thay cho toạ độ. Cây lớn: thêm find: "chữ" (bỏ dấu / /regex/) chỉ lấy phần tử khớp. Biết thao tác có tác dụng chưa: screen_changes start → làm → end.
- Thử nhanh một vài thao tác / dò cách tìm: run_script với script (kịch bản tạm) – không tạo file, không ghi lịch sử; sửa thì gửi bản sửa vào resume_run. Chỉ create_script khi người dùng muốn giữ kịch bản.
- simulate_script look=true: trước việc khó quay lại – trả targets (chỗ sẽ bấm trên màn hình lúc này) và đánh số lên màn hình cho người dùng xem, chưa bấm gì.
- run_step: màn hình đã biết, các bước không phụ thuộc kết quả bất ngờ (điền form, vài phím tắt) → steps một lần gọi; vừa mở app / trang, chưa biết sẽ hiện gì → từng step. Cụm dừng giữa chừng có cut.why (target_changed = cửa sổ khác lên trước / dời, no_effect = bấm không tác dụng, user_touched, approved, time) + dòng "CHƯA chạy: …" – nhìn lại màn hình rồi chỉ gửi đúng phần đó, gửi lại cả cụm là gõ hai lần. Đặt id khi client hay quá giờ.
- Sau khi sửa engine / nhiều kịch bản: run_batch (thư mục, mau:<id>, samples) thay vì run_script từng cái – chỉ dòng lỗi có chi tiết; xem lỗi kỹ bằng wait_run runId của dòng đó.
- Kịch bản dài: run_script với stopAt chạy từng đoạn, xem output từng node rồi resume_run from node kế để chạy tiếp – không chạy lại đoạn đã đúng.
- wait_run chưa xong: current.doing = acting (đang bấm / gõ) | waiting (current.wait: kind, what, còn bao lâu) | paused. Người dùng chạm chuột / phím lúc AI đang chạy → app tự tạm dừng (current.paused.by = "touch", touchBy; có resumeInS = máy yên thì tự chạy tiếp sau ngần ấy giây) – đừng chạy lại hay tranh chuột; đang kéo dở thì node lỗi interrupted, chạy lại node đó; gọi wait_run, không có resumeInS thì chờ người dùng bấm Tiếp tục hoặc hỏi người dùng.
- Cần xem màn hình sau từng bước (vd kiểm tra click có mở đúng hộp thoại): run_script / resume_run với shots: "each" – chụp sau mỗi node thành công (sau delayAfter), mỗi node có trường shot và changes (phần tử mới / mất / đổi giá trị so với sau node trước – biết click có tác dụng không, node lỗi thì error.detail.changes cho thấy popup chặn); kết quả gửi kèm 3 ảnh mới nhất theo thứ tự chạy, mỗi ảnh có dòng chú thích (node #, ref), ảnh khác xin bằng wait_run shots: [tên]. Ảnh cùng vùng với context.shotArea. Chậm hơn – chỉ dùng khi cần.
- Node lỗi: đọc error.code + error.detail (image: best / threshold / bestBox, colorDiff / colorTol khi kiểm tra màu – best ≥ threshold mà vẫn lỗi = đúng hình sai màu; text: read = các dòng đọc được trong vùng kèm khung, closest = dòng giống nhất, approx = máy đang dùng bộ đọc dự phòng không biết dấu tiếng Việt (dấu trong read có thể sai – đừng sửa findText theo dấu đọc được); element: near = phần tử gần giống (role, name, box, score; cùng vai trò với role= + trong trang xếp trước, hidden = phải cuộn tới), dump = ≤ 30 phần tử đã đọc, fix = selector sửa khi nhãn có phần hay đổi (dùng luôn); web: perSelector = số khớp từng selector, outline = phần tử của trang tên gần giống kèm selector dùng được (sel), matched / count / hidden / covered / moving; window / app: near = cửa sổ / app tên gần giống, running = tiến trình khớp; context: cửa sổ đang trước, chuột) và ảnh lúc lỗi → update_script sửa đúng node → resume_run (chạy tiếp từ node lỗi, output / biến node trước giữ nguyên).
- Kết quả run_script có env (dò lúc bắt đầu: trình duyệt hỏi nơi lưu tệp, hộp thoại lạ đang mở, cửa sổ trình duyệt nhỏ) – node lỗi mà khớp cảnh báo thì nhờ người dùng làm theo fix, đừng sửa kịch bản. Dò trước khi chạy: check_permissions.
- protected_entry: node gõ tới ô mật khẩu, người dùng chưa tự nhập – đừng thử lại, hỏi người dùng. status needs_input kind "handoff" = app đang nhờ họ nhập: gọi wait_run (output handedOff = đã xong). Riêng {{secret.x}} đứng một mình trong kịch bản đã lưu mà người dùng đồng ý cho chạy thì gõ được.
- policy_denied: người dùng cấm app / trang / loại thao tác này, hoặc vừa bấm Không trên thẻ duyệt (detail.rule) – đừng thử cách khác, báo họ. approval_timeout: việc cần duyệt mà không ai trả lời – hỏi người dùng rồi mới chạy lại. status needs_input kind "approve" = app đang chờ họ duyệt: gọi wait_run.
- guide_only: app ở mức Hướng dẫn – node bấm / gõ / mở / ghi đều không chạy; đổi các node đó thành guide (khoanh chỗ, người dùng tự làm), chờ / đọc màn hình vẫn được. needs_input kind "guide" = đang chờ họ làm: wait_run.
- target_changed: ngay trước khi bấm / giữa lúc gõ, cửa sổ ở đó (got) không còn là cái đã nhắm (expected) – chưa bấm; xem describe_screen, đóng thứ chen ngang hoặc focus lại (node window) rồi resume_run. moved = cửa sổ dời: tìm lại chỗ bấm. elevated_target (Windows): app đích chạy quyền quản trị – nhờ người dùng mở Ghosthand bằng Run as administrator.
- Output node chuột: hitWindow / hitApp = cửa sổ cú bấm trúng khi khác app đang ở trước; warning = trúng nền / Dock / thanh menu chứ không phải app – kiểm lại toạ độ.
- failsafe_zone: điểm ở góc màn hình (vùng dừng khẩn cấp) – chưa bấm, thường do viết sai points.
- Toạ độ trên ảnh lúc lỗi → toạ độ chuột: shotArea.x + px × shotArea.w / shotWidth (y tương tự). Ưu tiên sửa sang tìm theo chữ hơn sửa toạ độ.
- effect của node chuột / phím: seen (by = window / focus / pixels / clipboard / url đổi), none (không gì đổi: trượt chỗ, trang chưa phản hồi, lớp phủ chặn), unsure (chỗ khác đang động) – chỉ là màn hình có đổi hay không, KHÔNG phải việc đã thành công. error.detail.screenUnchanged = ref node chuột ngay trước không có tác dụng – sửa node đó, không phải node đang lỗi. run_step trả no_progress / repeat_blocked = chưa chạy: xem lại màn hình, đổi cách. Kết quả có stuck: lỗi giống hệt nhiều lần liên tiếp – đổi cách, đừng chạy lại y nguyên.
- Thao tác có hậu quả (gửi tin, lưu, đặt hàng): node sau nó chờ dấu hiệu đã xong (chữ "Sent" / "Đã gửi", thông báo đã lưu) – không có thì lần chạy "thành công" mà việc chưa xảy ra. Đang thử: shots "each" + changes của node đó cho biết thao tác có tác dụng chưa.
- App / trang có cây phần tử (describe_screen elements=true ra danh sách): ưu tiên elementAction / findBy element hơn tìm chữ / ảnh – không phụ thuộc theme, zoom; nhãn hay đổi theo ngôn ngữ thì thêm selectors nhiều thứ tiếng hoặc dùng fallback của suggest_selector.
- Output dài trong kết quả bị cắt ("… bỏ N ký tự …", "… còn N mục"): node sau vẫn nhận đủ qua {{nX.output.…}} – cần xem phần bỏ thì cho node sau lọc / đọc (textMatch, setVar).
- Trang cần đăng nhập (node web gặp trang đăng nhập, captcha, "xác minh bạn là người"): đừng để node tự đăng nhập – trang dễ chặn bot, khoá tài khoản. Nhờ người dùng tự đăng nhập một lần trong Chrome của app (nút Đăng nhập ở node web, xong bấm Xong) – phiên được giữ cho các lần chạy sau; rồi chạy lại.
- Bị từ chối quyền chạy / Cài đặt chỉ cho soạn: báo người dùng, không gọi lại liên tục.`

// guide – nội dung get_step_types / ghosthand://guide.
type guide struct {
	model.FlowGuideDoc
	Tips       string    `json:"tips"`
	Debug      string    `json:"debug"`
	StepTypes  []typeDoc `json:"stepTypes"`
	CommonOuts []string  `json:"commonOutputs"`
	WebTips    string    `json:"webTips"` // node web – chỉ khi người dùng xin (44)
}

func guideDoc() guide {
	return guide{FlowGuideDoc: model.Guide(), Tips: tips, Debug: debugTips, StepTypes: stepTypeDocs(), CommonOuts: model.CommonOutputs, WebTips: webTips}
}

// typeDoc – StepTypeDoc kèm gợi ý chọn node (nhóm + khi nào dùng).
type typeDoc struct {
	model.StepTypeDoc
	model.TypeUse
}

func withUse(d model.StepTypeDoc) typeDoc { return typeDoc{d, model.UseOf(d.Type)} }

// compactGuide – như guide nhưng mỗi loại node một dòng "type [cổng]: khi nào dùng" theo nhóm, không mẹo thử – sửa:
// đủ để chọn node + viết flow mà ~1/3 token bản đầy đủ. Chi tiết lấy bằng get_step_types type=… / topic=debug.
type compactGuide struct {
	model.FlowGuideDoc
	Tips  string `json:"tips"`
	Pick  string `json:"pick"`
	Nodes string `json:"nodes"`
	Note  string `json:"note"`
}

func toCompact(g guide) compactGuide {
	return compactGuide{FlowGuideDoc: g.FlowGuideDoc, Tips: g.Tips, Pick: model.Pick, Nodes: nodeLines(g.StepTypes),
		Note: "Trường, ví dụ JSON, output: get_step_types type=<tên> (nhiều loại: type=a,b,c). Thử – sửa, đọc error.detail: get_step_types topic=debug."}
}

// portsLabel – cổng ra để AI ghi flow; "" = success / fail như mọi node hành động. Cổng tuỳ trường (case, appOp) ghi
// theo dạng chung vì Ports của bảng chỉ tính cho node mặc định.
func portsLabel(d typeDoc) string {
	switch d.Type {
	case model.StepSwitch:
		return "case:<key>…|default"
	case model.StepSwitchScreen:
		return "case:<key>…|none"
	case model.StepApp:
		return "appOp check: yes|no; khác: success|fail"
	case model.StepEnd:
		return "không cổng"
	}
	if slices.Equal(d.Ports, []string{model.PortSuccess, model.PortFail}) {
		return ""
	}
	return strings.Join(d.Ports, "|")
}

// nodeLines – "# nhóm" rồi mỗi loại "type: dùng khi…", cổng ghi [a|b] khi khác success / fail. Nhóm theo thứ tự gặp đầu.
func nodeLines(docs []typeDoc) string {
	byGroup := map[string][]string{}
	var groups []string
	for _, d := range docs {
		if _, ok := byGroup[d.Group]; !ok {
			groups = append(groups, d.Group)
		}
		line := d.Type
		if p := portsLabel(d); p != "" {
			line += " [" + p + "]"
		}
		byGroup[d.Group] = append(byGroup[d.Group], line+": "+d.Use)
	}
	var b strings.Builder
	for _, g := range groups {
		b.WriteString("# " + g + "\n" + strings.Join(byGroup[g], "\n") + "\n")
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func stepTypeDocs() []typeDoc {
	var out []typeDoc
	for _, d := range model.StepTypeDocs() {
		out = append(out, withUse(d))
	}
	return out
}

// exampleIDs – mẫu thử (bước 33) làm ví dụ: chạy được trên máy thật, không phụ thuộc sân thử / ảnh mẫu.
var exampleIDs = []string{"mo-spotify-phat", "google-tim-kiem", "ung-dung-mo-dong", "http-goi-api"}

// ScriptSchema – JSON Schema của file kịch bản, sinh từ struct Go (khớp model.go). Mọi trường đều tuỳ chọn khi gửi
// cho create_script (dạng gọn), nên bỏ "required".
func ScriptSchema() (*jsonschema.Schema, error) {
	opts := &jsonschema.ForOptions{TypeSchemas: map[reflect.Type]*jsonschema.Schema{
		// Cond.Conds lồng chính Cond – trỏ $defs để không vòng
		reflect.TypeFor[[]model.Cond](): {Type: "array", Items: &jsonschema.Schema{Ref: "#/$defs/cond"}},
	}}
	sc, err := jsonschema.For[model.Script](opts)
	if err != nil {
		return nil, err
	}
	cond, err := jsonschema.For[model.Cond](opts)
	if err != nil {
		return nil, err
	}
	sc.Defs = map[string]*jsonschema.Schema{"cond": cond}
	sc.Title = "Kịch bản Ghosthand"
	sc.Description = "Flow node + cạnh. Chi tiết từng loại node: get_step_types / ghosthand://guide."
	sc.Properties["version"].Description = "định dạng file – app tự ghi"
	step := sc.Properties["steps"].Items
	types := []any{}
	for _, d := range model.StepTypeDocs() {
		types = append(types, d.Type)
	}
	step.Properties["type"].Enum = types
	dropRequired(sc)
	return sc, nil
}

func dropRequired(s *jsonschema.Schema) {
	if s == nil {
		return
	}
	s.Required = nil
	s.AdditionalProperties = nil
	for _, p := range s.Properties {
		dropRequired(p)
	}
	for _, d := range s.Defs {
		dropRequired(d)
	}
	dropRequired(s.Items)
}

func (s *Server) addDocs() {
	res := func(uri, name, desc, mime string, body func() (any, error)) {
		s.mcp.AddResource(&mcp.Resource{URI: uri, Name: name, Description: desc, MIMEType: mime},
			func(context.Context, *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
				v, err := body()
				if err != nil {
					return nil, err
				}
				b, err := script.MarshalRaw(v)
				if err != nil {
					return nil, err
				}
				return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{URI: uri, MIMEType: mime, Text: string(b)}}}, nil
			})
	}
	res("ghosthand://guide", "guide", "Hướng dẫn viết kịch bản: flow, biến, từng loại node, mẹo viết bền", "application/json",
		func() (any, error) { return guideDoc(), nil })
	res("ghosthand://manual", "manual", "Sách hướng dẫn Ghosthand cho người dùng: chương chung + công nghệ / tốc độ từng node (chi tiết: get_node_guide)", "application/json",
		func() (any, error) {
			g, err := manual.Load()
			if err != nil {
				return nil, err
			}
			return g.Manual(), nil
		})
	res("ghosthand://schema", "schema", "JSON Schema của file kịch bản", "application/schema+json",
		func() (any, error) { return ScriptSchema() })
	res("ghosthand://examples", "examples", "Kịch bản mẫu dạng gọn (chạy được với create_script)", "application/json", examples)

	s.mcp.AddPrompt(&mcp.Prompt{Name: "tao_kich_ban", Title: "Tạo kịch bản Ghosthand",
		Description: "Hỏi đủ thông tin rồi tạo kịch bản tự động thao tác trên máy",
		Arguments:   []*mcp.PromptArgument{{Name: "muc_tieu", Description: "muốn tự động làm gì, vd: mở bài Tinh Hà Say 2 trên YouTube"}}},
		func(_ context.Context, req *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
			return &mcp.GetPromptResult{Messages: []*mcp.PromptMessage{{Role: "user",
				Content: &mcp.TextContent{Text: promptText(req.Params.Arguments["muc_tieu"])}}}}, nil
		})
}

func examples() (any, error) {
	var out []map[string]any
	for _, id := range exampleIDs {
		raw, err := samples.Raw(id)
		if err != nil {
			return nil, err
		}
		out = append(out, map[string]any{"id": id, "script": raw})
	}
	return map[string]any{"flowExample": json.RawMessage(model.Guide().Example), "samples": out}, nil
}

func promptText(goal string) string {
	if goal == "" {
		goal = "(chưa nói – hỏi người dùng)"
	}
	return `Tôi muốn tạo kịch bản Ghosthand để: ` + goal + `

Trước khi tạo, hỏi lại tôi những gì còn thiếu (mỗi lần vài câu ngắn):
1. Mục tiêu cụ thể: kết thúc thế nào thì coi là xong?
2. Làm trên app / trang web nào? App đã mở sẵn chưa, cửa sổ nằm đâu?
3. Giá trị nào đổi mỗi lần chạy (thành input {{key}}), giá trị nào cố định?
4. Lặp bao nhiêu lần, lỗi thì thử lại hay dừng?

Sau đó: get_step_types compact=true → get_step_types type=<các loại sẽ dùng> → viết kịch bản dạng gọn (flow cho cạnh) (ưu tiên mở URL / phím tắt / tìm chữ hơn toạ độ) → validate_script tới khi ok → create_script → open_in_app, rồi tóm tắt các bước cho tôi.`
}
