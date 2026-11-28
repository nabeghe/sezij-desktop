package app

import "sezji/internal/win32"

const (
	AppIconResourceID   uint16 = 101
	VazirmatnResourceID uint16 = 200

	TrayCallbackMessage       uint32  = win32.WM_APP + 1
	BadgeTopMostMessage       uint32  = win32.WM_APP + 2
	PollTimerID               uintptr = 1
	BadgeTopMostTimerID       uintptr = 2
	PollIntervalMs            uint32  = 50
	BadgeTopMostBurstMs       uint32  = 10
	TrayRetryIntervalMs       uint64  = 5000
	PopoverHoverDelayMs       uint64  = 120
	TopMostReassertIntervalMs uint64  = 500
	GlobalHotkeyID            int32   = 1

	TrayStartupCommand       uint32 = 40002
	TrayExitCommand          uint32 = 40003
	TrayAboutCommand         uint32 = 40004
	TraySettingsCommand      uint32 = 40005
	TrayThemeAutoCommand     uint32 = 40009
	TrayThemeCreamCommand    uint32 = 40010
	TrayThemeDarkCommand     uint32 = 40011
	TrayThemeOceanCommand    uint32 = 40012
	TrayThemeEmeraldCommand  uint32 = 40013
	TrayThemeCustomCommand   uint32 = 40014
	TrayEditThemeFileCommand uint32 = 40015

	InstanceMutexName = `Local\Sezji.Instance`
)
