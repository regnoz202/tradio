package app

type Notification struct {
	Title string
	Body  string
}

type Platform interface {
	Emit(name string, data any)
	ClipboardText() (string, bool)
	ChooseFolder(title, start string) (string, error)
	OpenPath(path string) error
	RevealPath(path string) error
	Notify(n Notification)
	ShowWindow()
	WindowOpen() bool
	SetAutostart(enabled bool) error
	TakeOpenAddURL() bool
	Quit()
}

const (
	EventProgress      = "downloads:progress"
	EventAdded         = "downloads:added"
	EventStatus        = "downloads:status"
	EventCompleted     = "downloads:completed"
	EventFailed        = "downloads:failed"
	EventRemoved       = "downloads:removed"
	EventClipboardURL  = "capture:clipboard-url"
	EventSettings      = "settings:changed"
	EventFocusDownload = "downloads:focus"
	EventOpenAddURL    = "ui:open-add-url"
)
