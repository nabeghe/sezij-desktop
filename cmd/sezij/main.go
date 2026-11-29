package main

import (
	"os"
	"runtime"

	"sezij/internal/app"
	"sezij/internal/win32"
)

func main() {
	runtime.LockOSThread()

	win32.SetProcessDpiAwarenessContext(win32.DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2)

	revealOnStart := false
	for _, arg := range os.Args[1:] {
		if arg == "--after-install" {
			revealOnStart = true
		}
	}

	comResult := win32.CoInitializeEx(win32.COINIT_APARTMENTTHREADED)
	if win32.FAILED(comResult) && comResult != win32.RPC_E_CHANGED_MODE {
		os.Exit(1)
	}
	if win32.SUCCEEDED(comResult) {
		defer win32.CoUninitialize()
	}

	mutex, errno := win32.CreateMutex(app.InstanceMutexName, true)
	if mutex == 0 {
		os.Exit(1)
	}
	defer win32.CloseHandle(mutex)
	if errno == win32.ERROR_ALREADY_EXISTS {
		os.Exit(0)
	}

	instance := win32.GetModuleHandle()
	clockApp := app.NewClockApp(instance)
	if revealOnStart {
		clockApp.SetRevealOnStart()
	}
	if !clockApp.Initialize() {
		clockApp.Shutdown()
		win32.MessageBox(0, "راه‌اندازی سه‌زیج ممکن نشد.", "سه‌زیج", win32.MB_OK|win32.MB_ICONERROR)
		os.Exit(1)
	}

	exitCode := clockApp.Run()
	clockApp.Shutdown()
	os.Exit(exitCode)
}
