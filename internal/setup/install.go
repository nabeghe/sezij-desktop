package setup

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"sezij/internal/win32"
)

const (
	installDirName    = "sezij"
	programsDirName   = "Programs"
	shortcutName      = "sezij.lnk"
	runKeyPath        = `Software\Microsoft\Windows\CurrentVersion\Run`
	runValueName      = "sezij"
	uninstallKeyPath  = `Software\Microsoft\Windows\CurrentVersion\Uninstall\sezij`
	settingsKeyPath   = `Software\Herminal\sezij`
	startAtLogonValue = "StartAtLogon"
)

type ProgressCallback func(float32)

func InstallDir() string {
	localAppData := win32.KnownFolderPath(&win32.FOLDERID_LocalAppData)
	if localAppData == "" {
		return ""
	}
	return filepath.Join(localAppData, programsDirName, installDirName)
}

func quoted(path string) string {
	return `"` + path + `"`
}

func clamp01(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// ExtractPayloadFromFile reads the appended sezij.exe overlay from srcPath and
// writes it to destPath, reporting byte progress in [0, weight].
func ExtractPayloadFromFile(srcPath, destPath string, weight float32, progress ProgressCallback) bool {
	in, err := os.Open(srcPath)
	if err != nil {
		return false
	}
	defer in.Close()

	info, err := in.Stat()
	if err != nil || info.Size() < PayloadTrailerSize {
		return false
	}
	fileSize := info.Size()

	var trailer [PayloadTrailerSize]byte
	if _, err := in.Seek(-PayloadTrailerSize, io.SeekEnd); err != nil {
		return false
	}
	if _, err := io.ReadFull(in, trailer[:]); err != nil {
		return false
	}
	if !bytes.Equal(trailer[:PayloadMagicSize], []byte(PayloadMagic)) {
		return false
	}

	payloadSize := uint64(trailer[PayloadMagicSize]) |
		uint64(trailer[PayloadMagicSize+1])<<8 |
		uint64(trailer[PayloadMagicSize+2])<<16 |
		uint64(trailer[PayloadMagicSize+3])<<24 |
		uint64(trailer[PayloadMagicSize+4])<<32 |
		uint64(trailer[PayloadMagicSize+5])<<40 |
		uint64(trailer[PayloadMagicSize+6])<<48 |
		uint64(trailer[PayloadMagicSize+7])<<56
	payloadOffset := fileSize - PayloadTrailerSize - int64(payloadSize)
	if payloadSize == 0 || payloadOffset < 0 {
		return false
	}

	// Sanity check: payload must start with MZ header (0x5A4D little-endian -> 'M', 'Z').
	if _, err := in.Seek(payloadOffset, io.SeekStart); err != nil {
		return false
	}
	var mz [2]byte
	if _, err := io.ReadFull(in, mz[:]); err != nil || mz[0] != 'M' || mz[1] != 'Z' {
		return false
	}
	if _, err := in.Seek(payloadOffset, io.SeekStart); err != nil {
		return false
	}

	out, err := os.OpenFile(destPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return false
	}
	defer out.Close()

	buf := make([]byte, 64*1024)
	remaining := payloadSize
	for remaining > 0 {
		chunk := uint64(len(buf))
		if remaining < chunk {
			chunk = remaining
		}
		n, rerr := in.Read(buf[:chunk])
		if n == 0 || (rerr != nil && rerr != io.EOF) {
			return false
		}
		if _, werr := out.Write(buf[:n]); werr != nil {
			return false
		}
		remaining -= uint64(n)
		if progress != nil {
			progress(weight * (1.0 - float32(remaining)/float32(payloadSize)))
		}
	}
	return true
}

func copySelf(dest string) bool {
	source := win32.GetModuleFileName()
	if source == "" {
		return false
	}
	if strings.EqualFold(source, dest) {
		return true
	}
	return win32.CopyFile(source, dest, false)
}

func Install(progress ProgressCallback) bool {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	comInit := win32.CoInitializeEx(win32.COINIT_APARTMENTTHREADED)
	if win32.SUCCEEDED(comInit) {
		defer win32.CoUninitialize()
	}

	report := func(v float32) {
		if progress != nil {
			progress(clamp01(v))
		}
	}

	dir := InstallDir()
	if dir == "" || os.MkdirAll(dir, 0o755) != nil {
		return false
	}

	appExe := filepath.Join(dir, AppExeName)
	uninstallerExe := filepath.Join(dir, UninstallExeName)

	selfPath := win32.GetModuleFileName()
	if selfPath == "" || !ExtractPayloadFromFile(selfPath, appExe, 0.80, report) {
		return false
	}

	const tailSteps = 4
	tailDone := 0
	tail := func() {
		tailDone++
		report(0.80 + 0.20*(float32(tailDone)/float32(tailSteps)))
	}

	copySelf(uninstallerExe)
	tail()

	startMenuDir := win32.KnownFolderPath(&win32.FOLDERID_StartMenu)
	shortcutsOk := true
	if startMenuDir != "" {
		lnkPath := filepath.Join(startMenuDir, "Programs", shortcutName)
		if !win32.CreateShellShortcut(lnkPath, appExe, dir, "Sezij - Windows 11 taskbar date popover") {
			shortcutsOk = false
		}
	}
	tail()

	win32.RegSetHKCUString(runKeyPath, runValueName, quoted(appExe))
	win32.RegSetHKCUDword(settingsKeyPath, startAtLogonValue, 1)
	tail()

	win32.RegSetHKCUString(uninstallKeyPath, "DisplayName", ProductName)
	win32.RegSetHKCUString(uninstallKeyPath, "DisplayVersion", Version)
	win32.RegSetHKCUString(uninstallKeyPath, "Publisher", Publisher)
	win32.RegSetHKCUString(uninstallKeyPath, "InstallLocation", quoted(dir))
	win32.RegSetHKCUString(uninstallKeyPath, "DisplayIcon", appExe)
	win32.RegSetHKCUString(uninstallKeyPath, "UninstallString", quoted(uninstallerExe)+" /uninstall")
	win32.RegSetHKCUDword(uninstallKeyPath, "NoModify", 1)
	win32.RegSetHKCUDword(uninstallKeyPath, "NoRepair", 1)
	tail()

	report(1.0)
	return shortcutsOk
}

func Uninstall(progress ProgressCallback) {
	win32.FreeConsole()
	report := func(v float32) {
		if progress != nil {
			progress(clamp01(v))
		}
	}

	win32.RunHiddenProcess("taskkill /f /im sezij.exe", 5000)
	report(0.15)

	dir := InstallDir()
	appExe := filepath.Join(dir, AppExeName)

	desktopDir := win32.KnownFolderPath(&win32.FOLDERID_Desktop)
	startMenuDir := win32.KnownFolderPath(&win32.FOLDERID_StartMenu)
	if desktopDir != "" {
		_ = os.Remove(filepath.Join(desktopDir, shortcutName))
	}
	if startMenuDir != "" {
		_ = os.Remove(filepath.Join(startMenuDir, "Programs", shortcutName))
	}
	report(0.35)

	win32.RegDeleteHKCUValue(runKeyPath, runValueName)
	win32.RegDeleteHKCUKey(settingsKeyPath)
	win32.RegDeleteHKCUKey(uninstallKeyPath)
	report(0.55)

	self := win32.GetModuleFileName()
	cmd := `cmd.exe /c ping 127.0.0.1 -n 5 >nul & del /f /q "` + self + `"`
	if dir != "" {
		cmd += ` & rd /s /q "` + dir + `"`
	}
	win32.RunHiddenProcess(cmd, 0)
	report(0.75)

	_ = os.Remove(appExe)
	report(0.90)
	if dir != "" {
		_ = os.Remove(dir)
	}
	report(1.0)
}
