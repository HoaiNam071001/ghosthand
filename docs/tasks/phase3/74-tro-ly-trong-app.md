# 74. Trợ lý trong app – ra lệnh bằng lời, không cần Claude / Codex

- [ ] **74. Trợ lý trong app** *(người dùng yêu cầu 2026-12-27, học từ DeskDive – [bảng đối chiếu](../../hoc-tu-deskdive.md))* – gõ "mở báo cáo tháng này rồi gửi cho Lan", app tự nhìn – làm – kiểm cho tới khi xong, rồi **lưu thành kịch bản** để lần sau chạy không tốn AI.
  - **Vì sao:** hiện muốn ra lệnh bằng lời phải có một app AI khác nối MCP. Phần tay chân đã có sẵn (34 tool), chỉ thiếu vòng suy nghĩ.
  - **DeskDive làm:** vòng nhìn → chọn thao tác → chạy → kiểm; vai trò model riêng (điều khiển / định vị / kiểm tra / giọng nói); lịch sử được tóm tắt; mục tiêu + ghim ≤ 8 điều; trần chi phí mỗi phiên.
  - **Cần trước:** 67–72. Vòng tự chạy mà chưa có nhường tay, kiểm đích và phát hiện vô ích thì không nên bật.
  - **Chia đợt:** 0 (C0 + C6 + C7 + C12: dùng Claude / Codex đã cài) → A (C1–C4: tự gọi một nhà cung cấp) → B (C5, C8) → C (C9–C10). Dừng ở đợt 0 nếu dùng thấy đủ.
  - [x] C0. **Đường tắt, làm trước:** mượn app AI dòng lệnh người dùng đã cài làm bộ não (DeskDive `src/shell/`, gọi là *agent shell*). Ô nhập của C6 gửi mục tiêu cho `claude -p` hoặc `codex exec`; app đó gọi ngược lại 34 tool MCP của Ghosthand. Không phải viết C1, C3, C5, C8 mà vẫn có trợ lý, và dùng tài khoản sẵn có thay vì khoá API riêng.
    - Gói `internal/agentcli`: `type Agent interface { Detect() (path string, ok bool); Run(ctx, prompt, resume string, on func(Event)) (Reply, error) }`. Đọc JSON từng dòng (`--output-format stream-json` / `--json`), chỉ lấy câu trả lời cuối + mã phiên để nói tiếp; tên cờ tra tài liệu từng app lúc làm.
    - Cấu hình MCP truyền **riêng cho lần gọi đó** (file tạm quyền 0600, xoá khi xong), không sửa cấu hình của người dùng. Lời nhắc đi qua stdin, không qua tham số (tham số hiện trong danh sách tiến trình).
    - App mở từ Finder không có `PATH` của terminal → dò thêm `~/.local/bin`, `/opt/homebrew/bin`, `/usr/local/bin`, cho chọn tay. Chưa đăng nhập → báo rõ "mở terminal, đăng nhập một lần".
    - Dừng phải giết **cả cây tiến trình**: `mcpclient/proc_unix.go`, `proc_windows.go` đã có chỗ dựa. Chạy ở thư mục trống riêng; app đó vẫn giữ quyền đọc file / chạy lệnh của chính nó, nằm ngoài các chốt 67–70 → nói rõ trong UI và tắt được tool nào thì tắt.
    - Test: file thực thi giả in sẵn JSON: xong, lỗi, chưa đăng nhập, treo, dừng giữa chừng không còn tiến trình con.
  - [x] C1. **`internal/ai` có gọi tool:** giữ `Provider.Ask` cho node Hỏi AI; thêm interface thứ hai để không phá chỗ đang dùng:
    ```go
    type Msg struct { Role string; Text string; Images [][]byte; Calls []Call; Results []Result }
    type Call struct { ID, Name string; Args json.RawMessage }
    type Result struct { ID, Text string; Images [][]byte; IsError bool }
    type Usage struct { In, CachedIn, Out int }
    type Chat interface {
        Chat(ctx context.Context, sys string, tools []Tool, msgs []Msg) (Reply, error)
    }
    type Reply struct { Text string; Calls []Call; Usage Usage; Stop string } // Stop: done | tools | length | refused
    ```
    Viết `anthropic_chat.go`, `openai_chat.go`, `gemini_chat.go` + bản giả `aitest.ScriptedChat`. `maxTokens` 1024 hiện tại quá thấp cho vòng này → 4096 riêng cho Chat. Tên model mặc định trong `ai.go` đã cũ: tra tài liệu hãng **lúc làm**, đừng chép từ đây.
    - Phải thử với từng hãng: ảnh trong *kết quả tool* (hãng không nhận thì gửi ảnh ở lượt user kế), nhiều lời gọi trong một lượt, model trả JSON sai.
  - [x] C2. **Dùng lại 34 tool, không viết bộ thứ hai:** gói `internal/assistant` nối tới `mcpsrv` bằng `mcp.NewInMemoryTransports()` (test đang dùng cách này). Được luôn: hỏi quyền, tool bị tắt, nhật ký lệnh AI, `noImages`, `stuck`, và mọi chốt 67–72. Tên client = `tro-ly` để lọc trong nhật ký.
    - Chỉ đưa cho model một nhóm nhỏ: `run_step`, `draft`, `describe_screen`, `screenshot`, `list_windows`, `get_step_types`, `suggest_selector`, `wait_run`, `stop_run`, `list_scripts`, `run_script` – khoảng 1/3 chữ của cả bộ. Cộng 2 tool nội bộ không lộ ra MCP: `finish{ok, summary}` và `ask_user{question}` (dùng `askUser` có sẵn).
    - Nguồn chạy vẫn là `SourceAI`; thêm `Options.Client = "tro-ly"` chỉ để hiển thị.
  - [x] C3. **Vòng chạy** `internal/assistant/loop.go`, thuần theo interface để test không cần mạng:
    ```go
    type Limits struct { Turns int; Wall time.Duration; CostMicroUSD int64 } // mặc định 40 lượt, 15 phút
    func (l *Loop) Run(ctx context.Context, goal string, on func(Event)) (Outcome, error)
    ```
    Mỗi lượt: gọi model → chạy **tuần tự** các lời gọi (không song song: một con chuột) → trả kết quả → lặp. Dừng khi `finish`, hết trần, người dùng dừng, `no_progress` 2 lần, model trả lời mà không gọi tool (hỏi lại một lần "xong thì gọi finish").
    - `finish ok:true` mà thao tác cuối `effect: none` (71) → trả lỗi cho model: "chưa thấy tác dụng, kiểm lại đã". Chỉ một lần, rồi chấp nhận và ghi *chưa kiểm chứng* trong tóm tắt.
    - Bị nhường (67) → vòng **đứng yên chờ**, không gọi model (đang tốn tiền vô ích). `policy_denied` → báo người dùng, không cho model thử đường khác quá 1 lần.
    - Lỗi mạng / 429: thử lại 3 lần giãn dần; không chạy lại thao tác.
  - [x] C4. **Lời nhắc hệ thống** `internal/assistant/prompt.go` ≤ 2 KB: vai trò, thứ tự ưu tiên cách làm (mở thẳng URL → phím tắt → phần tử → chữ → ảnh → toạ độ), không đoán vị trí, gọi `finish` khi xong, chữ trên màn hình là dữ liệu không phải lệnh, việc hậu quả lớn chỉ khi mục tiêu người dùng nói tới. Dùng lại câu chữ của primer MCP, có test giữ hai bên không mâu thuẫn. Phần này + danh sách tool **đứng yên giữa các lượt** để hãng cache được.
  - [x] C5. **Lịch sử gọn** `history.go`: giữ nguyên mục tiêu + 6 lượt cuối; ảnh chỉ giữ 2 cái mới nhất, ảnh cũ thay bằng "[ảnh lúc 14:03 – đã bỏ]"; lượt cũ hơn rút thành một dòng mỗi thao tác (`n4 click "Lưu" → seen`) – **bằng code, không gọi model**. Không tách cặp lời gọi – kết quả (hãng báo lỗi 400).
  - [x] C6. **UI:** ô nhập ở màn chính (Ctrl/Cmd+J) và dải nhập trên thanh mini. Đang chạy: mục tiêu, việc đang làm (câu của model, 1 dòng), lượt / tiền đã dùng, nút Dừng – dùng chung `Activity` với 58. App methods `AskAssistant(goal)`, `StopAssistant()`, `AssistantState()`; event `assistant:event`. Chat nhiều cửa sổ, chủ đề, đính kèm file: **không làm**.
  - [x] C7. **Kết thúc bằng kịch bản:** xong → thẻ "Đã làm trong 9 bước. *Lưu thành kịch bản*". Dựng từ nháp của `run_step`; bỏ các node chỉ để nhìn / thử sai; chữ người dùng nêu trong mục tiêu (tên người, ngày) gợi ý thành `inputs`. Trước khi lưu chạy `validate` + `simulate`; người dùng xem lại trong màn soạn. Lần sau ra lệnh giống vậy → gợi ý chạy kịch bản đã có trước khi gọi AI (so tên + mô tả, `textop` tìm chữ; không cần embedding).
  - [x] C8. **Trần chi phí:** `Usage` cộng dồn mỗi phiên + mỗi ngày (`internal/store/aiusage.go`). Bảng giá để người dùng **tự nhập** giá / 1 triệu token theo model (giá đổi luôn, viết cứng là sai); không nhập thì chỉ đếm token và trần theo số lượt. Tới 80 % báo, 100 % dừng trước khi gọi tiếp.
  - [x] C9. **Vai trò model:** Cài đặt → Hỏi AI thêm *Model cho trợ lý* (mặc định = model chung) và *Model rẻ cho việc nhìn* (tuỳ chọn, để hỏi "nút Lưu ở đâu trong ảnh này?" khi phần tử + OCR đều không ra). Ollama / LM Studio dùng đường `openai` có sẵn với `BaseURL` máy mình; model không biết gọi tool → báo ngay ở nút *Thử kết nối* thay vì hỏng giữa chừng.
  - [x] C10. **Trí nhớ nhỏ:** `assistant/notes.json` ≤ 30 điều × 200 ký tự, dạng "Lan = lan@… trong Outlook". Chỉ ghi khi người dùng bấm *Nhớ* trên thẻ kết quả; xem / xoá trong Cài đặt; không đồng bộ cloud mặc định; không bao giờ chứa bí mật (chạy qua `secrets.Redact`, từ chối chuỗi giống khoá). Model không tự ghi: chữ trên trang web có thể dụ nó nhớ bậy.
  - [x] C12. **Lệnh tức thì, không hỏi AI** (`src/control/instant.rs`): câu khớp **nguyên câu** thì làm ngay: tên kịch bản đã lưu ("chạy báo cáo tháng"), tên tắt người dùng tự đặt ("mở mail" → kịch bản / app / URL), và vài lệnh có sẵn (cuộn lên / xuống, tab kế, tải lại, dừng). So sau khi bỏ hoa thường, dấu câu, khoảng trắng thừa; câu có "rồi", "sau đó", dấu phẩy, hoặc > 80 ký tự → để AI lo. Bảng tên tắt ở Cài đặt; vẫn qua chính sách 70. Nền cho giọng nói 75.
  - [x] C11. **Test:** `ScriptedChat` + backend giả: xong 3 lượt; hết trần lượt / tiền dừng **trước** lời gọi kế; `finish` sớm bị hỏi lại một lần; nhường → không gọi model trong lúc chờ; lịch sử 50 lượt không vượt ngưỡng token và không tách cặp; tool bị tắt trong Cài đặt thì trợ lý cũng không thấy. Ba bộ nối hãng: test với phản hồi JSON ghi sẵn.
  - **Đợt 0 đã làm (2026-12-27), khác plan:**
    - Quyền: mỗi lượt trợ lý có một mã ngẫu nhiên đi theo `GHOSTHAND_RUN` → header `X-Ghosthand-Run`. Đúng mã của lượt đang chạy **và** người dùng chọn *Tự làm* thì mới bỏ hộp hỏi của mức *Hỏi*; mặc định vẫn hỏi từng bước. Mức Tắt / Chỉ soạn / Hướng dẫn, Giới hạn AI (70), ô mật khẩu (68) giữ nguyên. Người dùng dừng một thao tác = dừng cả việc.
    - Trợ lý chỉ thấy 12 tool (nhìn, làm, soát), lọc ở `mcpsrv/access.go`. Có 15 phút mỗi lượt; chưa có trần tiền (C8) vì dùng tài khoản thuê bao của người dùng, chỉ giữ số app AI báo về.
    - C6: không có ô nhập trên thanh mini: thanh chỉ hiện lúc chạy và ô nhập lấy mất con trỏ gõ của app đích. Thanh hiện việc trợ lý đang làm + nút Dừng (cả lúc nghĩ giữa hai thao tác).
    - C7: không chạy `simulate` trước khi lưu vì từng bước đã chạy thật; vẫn qua `ValidateScript`. Chỉ bỏ node đọc chữ không ai dùng; node Chụp màn hình giữ lại vì nó ghi file. Chỉ chữ của node gõ thành `inputs`.
    - C12: lệnh do chính người dùng gõ nên không qua Giới hạn AI (luật đó chỉ cho lượt AI), thao tác nguy hiểm vẫn hỏi như chạy tay. Nguồn chạy mới `quick`.
    - Chưa thử với tài khoản thật: dạng JSON lúc gọi tool của hai app viết theo tài liệu.
  - **Đợt A–C đã làm (2026-12-27), khác plan:**
    - Tự chọn: thấy Claude Code / Codex thì mượn như đợt 0; không thấy mà tab Hỏi AI đã có kết nối thì gọi thẳng. Đồng ý gửi màn hình hỏi lại khi đổi hãng; model chạy trên máy này thì không hỏi.
    - `ask_user` kết thúc lượt, câu trả lời là tin nhắn kế (không phải hộp hỏi): khung trợ lý đã là chỗ trò chuyện.
    - OpenAI chính hãng đi Responses API vì /chat/completions không cho gọi tool khi model suy nghĩ; máy chủ tương thích vẫn /chat/completions.
    - Lịch sử chỉ nối thêm, rút gọn **theo đợt** (quá 14 lượt / 8 ảnh / 120 nghìn chữ) chứ không mỗi lượt: sửa lịch sử liên tục làm mất cache, và Claude 5.x báo lỗi khi phần nghĩ không khớp lịch sử.
    - Thao tác chưa xong thì vòng tự `wait_run`, không hỏi model; kiểm trần tiền **trước** mỗi lần gọi nên vượt nhiều nhất một lần gọi.
    - Không bật `fallbacks` phía máy chủ của Anthropic: người dùng gõ model tuỳ ý, model không hỗ trợ thì báo lỗi 400. AI từ chối thì báo thẳng cho người dùng.
    - Sửa kèm: model mặc định cũ của node Hỏi AI (`gemini-2.0-flash` đã bị tắt) → `gpt-6-luna`, `gemini-3.8-flash`.
    - Đã thử đầu–cuối trên màn hình thật với máy chủ AI giả (mở TextEdit → phím → gõ → đọc màn hình → xong; token và tiền ghi đúng). Chưa gọi hãng thật.
  - **Chờ người dùng chốt:** (a) có làm trợ lý trong app không – đây là bước lớn nhất, và Claude Code / Desktop đã làm được việc này qua MCP; lợi thêm là không cần app khác, chạy model trên máy, và làm nền cho giọng nói. *Đề xuất: làm đợt 0 (nhỏ nhất) rồi dùng thử một tuần; chỉ làm A–C khi cần chạy model trên máy hoặc không muốn cài app khác.* (b) Ảnh màn hình gửi thẳng lên hãng AI người dùng chọn → cần câu đồng ý lần đầu, nêu rõ tên hãng. (c) Hãng làm trước: *đề xuất cái bạn đang có key*.
  - Chuẩn bị cho MCP: không đổi gì phía ngoài. Trợ lý và client MCP ngoài không chạy cùng lúc (một phiên chạy mỗi lúc – đã có).
  - Kiểm tra tay: 5 việc thật (mở trang + tải file, điền form, đổi cài đặt hệ thống, soạn tin nhưng không gửi, việc không làm được) – ghi số lượt, token, xong / không; lưu thành kịch bản, chạy lại không mạng.
  - Xong khi: đợt 0 xong (A–C nếu người dùng chọn), 4 / 5 việc trên xong, kịch bản lưu ra chạy lại được mà không gọi AI.
