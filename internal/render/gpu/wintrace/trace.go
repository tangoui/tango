// Package wintrace records individual Windows frames when TANGO_FRAME_TRACE=windows.
package wintrace

import (
	"fmt"
	"os"
)

func Log(format string, values ...any) {
	fmt.Fprintf(os.Stderr, "tango-winframe "+format+"\n", values...)
}
