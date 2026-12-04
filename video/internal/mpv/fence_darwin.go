//go:build darwin && !ios

package mpv

import "fmt"

const (
	glSyncGPUCommandsComplete = 0x9117
	glAlreadySignaled         = 0x911a
	glTimeoutExpired          = 0x911b
	glConditionSatisfied      = 0x911c
	glWaitFailed              = 0x911d
)

func pollGLFence(wait func(uintptr, uint32, uint64) uint32, fence uintptr) (bool, error) {
	switch status := wait(fence, 0, 0); status {
	case glAlreadySignaled, glConditionSatisfied:
		return true, nil
	case glTimeoutExpired:
		return false, nil
	default:
		return false, fmt.Errorf("glClientWaitSync: %#x", status)
	}
}
