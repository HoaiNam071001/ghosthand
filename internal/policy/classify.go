package policy

import "ghosthand/internal/model"

// classes – nhóm thao tác của từng loại node; "" = chỉ chờ / đọc / tính, không đụng máy. Thêm loại node phải khai ở đây (test
// bắt đủ).
var classes = map[string]Class{
	model.StepClick: Click, model.StepDouble: Click, model.StepHold: Click, model.StepClickImage: Click, model.StepWebClick: Click, model.StepElementAction: Click,
	model.StepDrag: Drag, model.StepPath: Drag,
	model.StepScroll: Scroll, model.StepWebScroll: Scroll,
	model.StepKey: Key, model.StepWebKey: Key,
	model.StepText: Text, model.StepWebType: Text,
	model.StepOpen: Open, model.StepApp: Open, model.StepBrowserTab: Open, model.StepBrowserGo: Open, model.StepBrowserNorm: Window,
	model.StepWindow:    Window,
	model.StepClipboard: Clipboard,
	model.StepFile:      File, model.StepZip: File, model.StepSavePdf: File, model.StepScreenshot: File,
	model.StepShell: Shell, model.StepOSShortcut: Shell,
	model.StepHTTP: URL, model.StepAskAI: URL,
	model.StepMCPTool: MCP,
	model.StepSystem:  System, model.StepPower: System, model.StepDisplay: System, model.StepInputSource: System, model.StepNotify: "",
	model.StepWait: "", model.StepWaitImage: "", model.StepWaitPixel: "", model.StepWaitScreen: "", model.StepFindAll: "", model.StepOcrRead: "", model.StepWaitUntil: "",
	model.StepWebWait: "", model.StepWebRead: "", model.StepPageText: "", model.StepReadDocument: "", model.StepWaitUIEvent: "", model.StepSysInfo: "",
	model.StepAskUser: "", model.StepGuide: "", model.StepProcess: "", model.StepWaitDownload: "", model.StepReadTable: "", model.StepElementRead: "",
}

// ClassOf – nhóm thao tác của loại node ("" = không cần xét).
func ClassOf(stepType string) Class { return classes[stepType] }

// OnPointer – node đưa chuột / phím thật vào app: app đích chỉ biết sát lúc bấm / gõ, engine xét ở đó chứ không ở đầu node.
func OnPointer(stepType string) bool {
	switch stepType {
	case model.StepClick, model.StepDouble, model.StepHold, model.StepClickImage, model.StepDrag, model.StepPath, model.StepScroll, model.StepKey, model.StepText:
		return true
	}
	return false
}
