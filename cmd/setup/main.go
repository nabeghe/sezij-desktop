package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"sezji/internal/setup"
	"sezji/internal/win32"
)

const minimumVisibleMs = 1400

func hasFlag(flag string) bool {
	for _, arg := range os.Args[1:] {
		if strings.EqualFold(arg, flag) || strings.Contains(strings.ToLower(arg), strings.ToLower(flag)) {
			return true
		}
	}
	return false
}

func isUninstallImage() bool {
	exe := win32.GetModuleFileName()
	if exe == "" {
		return false
	}
	return strings.EqualFold(filepath.Base(exe), setup.UninstallExeName)
}

func main() {
	runtime.LockOSThread()
	win32.SetProcessDpiAwarenessContext(win32.DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2)

	uninstall := hasFlag("/uninstall") || isUninstallImage()
	instance := win32.GetModuleHandle()

	splash := setup.NewSplashWindow()
	if !splash.Create(instance) {
		if uninstall {
			setup.Uninstall(nil)
			os.Exit(0)
		}
		os.Exit(1)
	}

	started := win32.GetTickCount64()
	go func() {
		if uninstall {
			setup.Uninstall(func(p float32) { splash.SetTargetProgress(p) })
		} else {
			setup.Install(func(p float32) { splash.SetTargetProgress(p) })
		}
		elapsed := win32.GetTickCount64() - started
		if elapsed < minimumVisibleMs {
			time.Sleep(time.Duration(minimumVisibleMs-elapsed) * time.Millisecond)
		}
		splash.Finish()
	}()

	var msg win32.MSG
	for win32.GetMessage(&msg) > 0 {
		win32.TranslateMessage(&msg)
		win32.DispatchMessage(&msg)
	}
	splash.Destroy()

	if !uninstall {
		dir := setup.InstallDir()
		if dir != "" {
			exePath := filepath.Join(dir, setup.AppExeName)
			win32.ShellExecuteOpen(exePath, "--after-install", win32.SW_SHOWNOACTIVATE)
		}
	}
}
