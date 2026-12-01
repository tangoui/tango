package windows

import "time"

func webViewStartupBusy(hr uint32) bool {
	switch hr {
	case 0x800700aa, // HRESULT_FROM_WIN32(ERROR_BUSY)
		0x80070020, // ERROR_SHARING_VIOLATION
		0x80070021: // ERROR_LOCK_VIOLATION
		return true
	}
	return false
}

func webViewRetryDelay(hr uint32, attempt int) time.Duration {
	if !webViewStartupBusy(hr) {
		return 0
	}
	delays := [...]time.Duration{100, 200, 400, 800, 1200, 2000}
	if attempt >= len(delays) {
		return 0
	}
	return delays[attempt] * time.Millisecond
}
