//go:build darwin && !ios && cgo

package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework AppKit
#include <stdint.h>
#import <AppKit/AppKit.h>
#import <objc/message.h>

// WebKit suppresses animation frames while the background fixture is covered.
static void keepRendering(uintptr_t pointer) {
	static id activity;
	if (activity == nil) {
		activity = [[[NSProcessInfo processInfo]
			beginActivityWithOptions:NSActivityUserInitiatedAllowingIdleSystemSleep
			reason:@"Tango reparent smoke test"] retain];
	}
	id view = (id)pointer;
	SEL setter = NSSelectorFromString(@"_setWindowOcclusionDetectionEnabled:");
	if ([view respondsToSelector:setter]) ((void (*)(id, SEL, BOOL))objc_msgSend)(view, setter, NO);
}

static int probeReparentedView(uintptr_t pointer) {
	NSView *view = (NSView *)pointer;
	NSWindow *window = view.window;
	NSResponder *responder = window.firstResponder;
	if (![responder isKindOfClass:NSView.class] || ![(NSView *)responder isDescendantOf:view]) return 1;
	if (![responder conformsToProtocol:@protocol(NSTextInputClient)]) return 2;

	id<NSTextInputClient> input = (id<NSTextInputClient>)responder;
	NSRange insert = NSMakeRange(NSNotFound, 0);
	[input setMarkedText:@"nihon" selectedRange:NSMakeRange(5, 0) replacementRange:insert];
	[input insertText:@"日本語" replacementRange:insert];
	window.appearance = [NSAppearance appearanceNamed:NSAppearanceNameDarkAqua];
	return 0;
}
*/
import "C"

import (
	"fmt"
	"strings"
)

func keepRenderingWhenCovered(view uintptr) { C.keepRendering(C.uintptr_t(view)) }

func probeNative(view uintptr) error {
	if result := C.probeReparentedView(C.uintptr_t(view)); result != 0 {
		return fmt.Errorf("native first responder or text input client unavailable (%d)", result)
	}
	return nil
}

func verifyNative(state pageState) error {
	if !state.Focused || !state.Dark || !strings.Contains(state.Text, "日本語") {
		return fmt.Errorf("native IME or dark appearance did not reach the page: %+v", state)
	}
	fmt.Println("PASS AppKit first responder, marked-text commit and dark appearance")
	return nil
}
