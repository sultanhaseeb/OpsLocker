package main

import (
	"runtime"
	"sync"

	"github.com/ebitengine/purego"
)

// Wails does not say when a Mac's screen locks, so ask macOS. This uses purego,
// as Wails does, because the app is also built without a C compiler.

const (
	coreFoundation = "/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation"
	coreGraphics   = "/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics"
	utf8           = 0x08000100
)

var (
	copySession  func() uintptr
	stringCreate func(alloc uintptr, text string, encoding uint32) uintptr
	dictGet      func(dict, key uintptr) uintptr
	boolValue    func(value uintptr) bool
	typeOf       func(value uintptr) uintptr
	boolType     func() uintptr
	release      func(value uintptr)
)

var loadSession = sync.OnceValue(func() error {
	cf, err := purego.Dlopen(coreFoundation, purego.RTLD_LAZY|purego.RTLD_GLOBAL)
	if err != nil {
		return err
	}
	cg, err := purego.Dlopen(coreGraphics, purego.RTLD_LAZY|purego.RTLD_GLOBAL)
	if err != nil {
		return err
	}
	for _, f := range []struct {
		lib  uintptr
		name string
		fn   any
	}{
		{cg, "CGSessionCopyCurrentDictionary", &copySession},
		{cf, "CFStringCreateWithCString", &stringCreate},
		{cf, "CFDictionaryGetValue", &dictGet},
		{cf, "CFBooleanGetValue", &boolValue},
		{cf, "CFGetTypeID", &typeOf},
		{cf, "CFBooleanGetTypeID", &boolType},
		{cf, "CFRelease", &release},
	} {
		p, err := purego.Dlsym(f.lib, f.name)
		if err != nil {
			return err
		}
		purego.RegisterFunc(f.fn, p)
	}
	return nil
})

// screenLocked reports whether the Mac's lock screen is showing.
func screenLocked() bool { return sessionFlag("CGSSessionScreenIsLocked") }

// sessionFlag reads a yes or no about the user's login session. macOS leaves out
// the ones that do not apply.
func sessionFlag(name string) bool {
	if loadSession() != nil {
		return false
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	session := copySession()
	if session == 0 {
		return false
	}
	defer release(session)
	key := stringCreate(0, name, utf8)
	if key == 0 {
		return false
	}
	defer release(key)
	value := dictGet(session, key)
	return value != 0 && typeOf(value) == boolType() && boolValue(value)
}
