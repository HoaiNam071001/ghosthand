package engine

import (
	"errors"

	"ghosthand/internal/aiview"
	"ghosthand/internal/browser"
	"ghosthand/internal/device"
	"ghosthand/internal/mcpclient"
	"ghosthand/internal/model"
	"ghosthand/internal/web"
)

// Code – mã lỗi của lần chạy hỏng, cho nhật ký app.
func Code(err error) string { return errCode(err) }

// errCode – mã lỗi (StepError.Code) theo loại lỗi node trả về.
func errCode(err error) string {
	var nf *notFoundErr
	var end *endErr
	var bad *invalidErr
	var noBrowser *web.BrowserError
	var badQuery *web.QueryError
	var status *httpStatusErr
	var network *networkErr
	var aiFail *aiErr
	var mcpFail *mcpErr
	var late *timeoutErr
	var exit *exitErr
	var mismatch *windowMismatchErr
	var dialog *dialogErr
	var corner *cornerErr
	var entry *entryErr
	var target *targetErr
	var elevated *elevatedErr
	var denied *policyErr
	var hidden *aiview.HiddenErr
	var unanswered *approvalErr
	switch {
	case errors.As(err, &nf), errors.Is(err, browser.ErrTabGone):
		return model.ErrNotFound
	case errors.As(err, &end):
		return model.ErrEnd
	case errors.As(err, &bad), errors.As(err, &badQuery):
		return model.ErrInvalidInput
	case errors.As(err, &noBrowser), errors.Is(err, browser.ErrNotRunning):
		return model.ErrBrowser
	case errors.As(err, &status):
		return model.ErrHTTPStatus
	case errors.As(err, &network):
		return model.ErrNetwork
	case errors.As(err, &aiFail):
		return model.ErrAI
	case errors.As(err, &mcpFail):
		return model.ErrMCP
	case errors.As(err, &mismatch):
		return model.ErrWindowMismatch
	case errors.Is(err, errInterrupted):
		return model.ErrInterrupted
	case errors.As(err, &corner):
		return model.ErrFailsafeZone
	case errors.As(err, &entry):
		return model.ErrProtectedEntry
	case errors.As(err, &target):
		return model.ErrTargetChanged
	case errors.As(err, &elevated):
		return model.ErrElevated
	case errors.As(err, &denied), errors.As(err, &hidden):
		return model.ErrPolicyDenied
	case errors.Is(err, device.ErrGuideOnly):
		return model.ErrGuideOnly
	case errors.As(err, &unanswered):
		return model.ErrApprovalTimeout
	case errors.As(err, &dialog):
		return model.ErrWebDialog
	case errors.As(err, &exit):
		return model.ErrExitCode
	case errors.As(err, &late), errors.Is(err, device.ErrAppHung):
		return model.ErrTimeout
	case errors.Is(err, device.ErrNoPermission), errors.Is(err, device.ErrNoAccessibility), errors.Is(err, errDangerNotAllowed), errors.Is(err, mcpclient.ErrDenied),
		errors.Is(err, browser.ErrNoAutomation), errors.Is(err, device.ErrNoFinder), errors.Is(err, device.ErrSelfInput):
		return model.ErrPermission
	}
	return model.ErrInternal
}
